package libvirt

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/libvirt/libvirt-go"
	"go.uber.org/zap"
)

// ovmfDir is where Debian/Ubuntu's ovmf package installs the UEFI firmware.
// It is a variable only so tests can point it at a temporary directory.
var ovmfDir = "/usr/share/OVMF"

// libvirtTemplateFormatVersion is the first libvirt release whose <nvram>
// element accepts templateFormat ("Since 10.10.0 (QEMU only)" in
// https://libvirt.org/formatdomain.html). Older releases, such as the 9.0.0
// shipped by Debian 12, silently drop the attribute and copy the template
// byte for byte into a file they then hand to QEMU as raw, so a qcow2
// template cannot be used there.
const libvirtTemplateFormatVersion uint32 = 10010000

// Template formats as written into <nvram templateFormat='...'>.
const (
	NvramTemplateRaw   = "raw"
	NvramTemplateQcow2 = "qcow2"
)

// UEFIFirmwareUnavailableCode is the stable error code returned when a VM asks
// for UEFI but the host cannot provide it. The UI can match on it.
const UEFIFirmwareUnavailableCode = common.ErrCodeUEFIFirmwareUnavailable

// UEFIFirmware is the firmware a UEFI domain should be defined with.
type UEFIFirmware struct {
	Loader         string // read-only OVMF_CODE image
	NvramTemplate  string // VARS image libvirt copies on first boot
	TemplateFormat string // NvramTemplateRaw or NvramTemplateQcow2
}

// UEFIStatus describes whether UEFI can be offered on this host. It is
// returned as-is by GET /v1/kvm/settings under "uefi".
type UEFIStatus struct {
	Available bool `json:"available"`
	// WindowsAvailable reports the Secure Boot (.ms) variant used for
	// Windows guests, which needs its own pair of files.
	WindowsAvailable bool   `json:"windowsAvailable"`
	Code             string `json:"code,omitempty"`
	Reason           string `json:"reason,omitempty"`
	// MissingFiles lists the files that would make UEFI (Linux guests)
	// available if they were present.
	MissingFiles   []string `json:"missingFiles,omitempty"`
	LibvirtVersion string   `json:"libvirtVersion,omitempty"`
	// NvramTemplateFormat is the template format new Linux UEFI VMs would get.
	NvramTemplateFormat string `json:"nvramTemplateFormat,omitempty"`
}

type ovmfFiles struct {
	code, varsRaw, varsQcow2 string
}

func ovmfFileSet(secureBoot bool) ovmfFiles {
	suffix := ""
	if secureBoot {
		suffix = ".ms"
	}
	return ovmfFiles{
		code:      filepath.Join(ovmfDir, "OVMF_CODE_4M"+suffix+".fd"),
		varsRaw:   filepath.Join(ovmfDir, "OVMF_VARS_4M"+suffix+".fd"),
		varsQcow2: filepath.Join(ovmfDir, "OVMF_VARS_4M"+suffix+".qcow2"),
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// LibvirtSupportsTemplateFormat reports whether a libvirt version, encoded as
// major*1,000,000 + minor*1,000 + release (what virConnectGetLibVersion
// returns), understands <nvram templateFormat>. An unknown version (0) is
// treated as not supporting it, which is the choice that works everywhere.
func LibvirtSupportsTemplateFormat(version uint32) bool {
	return version >= libvirtTemplateFormatVersion
}

// FormatLibvirtVersion renders an encoded libvirt version as "major.minor.release".
func FormatLibvirtVersion(version uint32) string {
	if version == 0 {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", version/1000000, (version/1000)%1000, version%1000)
}

func uefiUnavailable(reason string, missing []string) *common.VMError {
	msg := reason
	if len(missing) > 0 {
		msg = fmt.Sprintf("%s (missing: %s)", reason, strings.Join(missing, ", "))
	}
	return common.NewVMError(UEFIFirmwareUnavailableCode, msg, nil)
}

const uefiNotInstalledReason = "UEFI firmware (ovmf) is not installed on this host; choose BIOS, or install the ovmf package and try again"

// resolveUEFIFirmware picks the loader and NVRAM template for a UEFI domain
// from the files that exist, given the libvirt version. It touches nothing:
// exists decides which files are present.
//
//   - no OVMF_CODE image: UEFI is unavailable.
//   - libvirt >= 10.10 and a qcow2 VARS template: use it with
//     templateFormat='qcow2' (qcow2 NVRAM keeps internal snapshots possible).
//   - otherwise a raw .fd VARS template: use it without templateFormat, which
//     every libvirt version understands.
//   - otherwise (no raw template, and qcow2 unusable or absent): unavailable.
func resolveUEFIFirmware(secureBoot bool, libvirtVersion uint32, exists func(string) bool) (*UEFIFirmware, error) {
	files := ovmfFileSet(secureBoot)

	var missing []string
	if !exists(files.code) {
		missing = append(missing, files.code)
	}

	hasQcow2 := exists(files.varsQcow2)
	hasRaw := exists(files.varsRaw)
	qcow2Usable := hasQcow2 && LibvirtSupportsTemplateFormat(libvirtVersion)
	if !qcow2Usable && !hasRaw {
		missing = append(missing, files.varsRaw)
	}

	if len(missing) > 0 {
		reason := uefiNotInstalledReason
		if hasQcow2 && !qcow2Usable && exists(files.code) {
			reason = fmt.Sprintf("UEFI NVRAM template %s is qcow2, which libvirt %s cannot use (needs 10.10.0 or later); choose BIOS, or reinstall the ovmf package to restore %s",
				files.varsQcow2, versionOrUnknown(libvirtVersion), files.varsRaw)
		}
		return nil, uefiUnavailable(reason, missing)
	}

	fw := &UEFIFirmware{Loader: files.code}
	if qcow2Usable {
		fw.NvramTemplate = files.varsQcow2
		fw.TemplateFormat = NvramTemplateQcow2
	} else {
		fw.NvramTemplate = files.varsRaw
		fw.TemplateFormat = NvramTemplateRaw
	}
	return fw, nil
}

func versionOrUnknown(version uint32) string {
	if v := FormatLibvirtVersion(version); v != "" {
		return v
	}
	return "(unknown version)"
}

func isWindowsOS(osType string) bool {
	return strings.Contains(strings.ToLower(osType), "windows")
}

// hostLibvirtVersion returns the libvirt library version, or 0 if libvirt
// cannot be reached (callers then take the raw-template path, which works on
// every version).
func hostLibvirtVersion() uint32 {
	conn, err := GetConnection()
	if err != nil {
		return 0
	}
	version, err := conn.GetLibVersion()
	if err != nil {
		logger.Error("Failed to read libvirt version", zap.Error(err))
		return 0
	}
	return version
}

// ResolveUEFIFirmware returns the UEFI firmware a VM of the given OS type
// should use on this host, or a *common.VMError with code
// UEFI_FIRMWARE_UNAVAILABLE explaining why UEFI cannot be used.
func ResolveUEFIFirmware(osType string) (*UEFIFirmware, error) {
	return resolveUEFIFirmware(isWindowsOS(osType), hostLibvirtVersion(), fileExists)
}

// CheckUEFIFirmware is ResolveUEFIFirmware for callers that only need to
// know whether UEFI is usable.
func CheckUEFIFirmware(osType string) error {
	_, err := ResolveUEFIFirmware(osType)
	return err
}

func uefiStatus(libvirtVersion uint32, exists func(string) bool) UEFIStatus {
	status := UEFIStatus{LibvirtVersion: FormatLibvirtVersion(libvirtVersion)}

	_, winErr := resolveUEFIFirmware(true, libvirtVersion, exists)
	status.WindowsAvailable = winErr == nil

	fw, err := resolveUEFIFirmware(false, libvirtVersion, exists)
	if err != nil {
		status.Code = UEFIFirmwareUnavailableCode
		status.Reason = err.(*common.VMError).Message
		files := ovmfFileSet(false)
		for _, f := range []string{files.code, files.varsRaw} {
			if !exists(f) {
				status.MissingFiles = append(status.MissingFiles, f)
			}
		}
		return status
	}
	status.Available = true
	status.NvramTemplateFormat = fw.TemplateFormat
	return status
}

// GetUEFIStatus reports whether UEFI can be offered on this host.
func GetUEFIStatus() UEFIStatus {
	return uefiStatus(hostLibvirtVersion(), fileExists)
}

// EnsureQcow2NvramTemplates prepares qcow2 copies of the raw OVMF VARS
// templates, which only libvirt 10.10.0+ can use. It logs what it found and
// what new UEFI VMs will get; it never fails startup.
func EnsureQcow2NvramTemplates() {
	version := hostLibvirtVersion()

	if LibvirtSupportsTemplateFormat(version) {
		for _, secureBoot := range []bool{false, true} {
			files := ovmfFileSet(secureBoot)
			if !fileExists(files.varsRaw) || fileExists(files.varsQcow2) {
				continue
			}
			if err := convertToQcow2(files.varsRaw, files.varsQcow2); err != nil {
				logger.Error("Failed to prepare qcow2 NVRAM template; UEFI VMs will use the raw template instead",
					zap.String("source", files.varsRaw), zap.String("target", files.varsQcow2), zap.Error(err))
			}
		}
	}

	status := GetUEFIStatus()
	if status.Available {
		logger.Info("UEFI firmware available",
			zap.String("libvirtVersion", status.LibvirtVersion),
			zap.String("nvramTemplateFormat", status.NvramTemplateFormat),
			zap.Bool("windowsSecureBootAvailable", status.WindowsAvailable))
		return
	}
	logger.Error("UEFI firmware unavailable; creating or starting UEFI VMs will be refused until it is installed (BIOS VMs are unaffected)",
		zap.String("code", status.Code),
		zap.String("reason", status.Reason),
		zap.Strings("missingFiles", status.MissingFiles),
		zap.String("libvirtVersion", status.LibvirtVersion))
}

func convertToQcow2(src, dst string) error {
	cmd := exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", src, dst)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert %s failed: %s: %w", src, strings.TrimSpace(string(output)), err)
	}
	return nil
}

// buildUEFIOSSection renders the <os> element of a UEFI domain.
func buildUEFIOSSection(machineType string, fw *UEFIFirmware, bootOrder string) string {
	return fmt.Sprintf(`<os>
    <type arch='x86_64' machine='%s'>hvm</type>
    <loader readonly='yes' type='pflash'>%s</loader>
    %s
    %s
  </os>`, machineType, fw.Loader, buildUEFINvramXML(fw), bootOrder)
}

// buildUEFINvramXML renders the <nvram> element for the chosen firmware. The
// templateFormat attribute is only written for qcow2, which is only chosen
// when libvirt understands it.
func buildUEFINvramXML(fw *UEFIFirmware) string {
	if fw.TemplateFormat == NvramTemplateQcow2 {
		return fmt.Sprintf("<nvram template='%s' templateFormat='qcow2'/>", fw.NvramTemplate)
	}
	return fmt.Sprintf("<nvram template='%s'/>", fw.NvramTemplate)
}

var (
	nvramStartTagRe     = regexp.MustCompile(`<nvram\b[^>]*>`)
	nvramElementRe      = regexp.MustCompile(`<nvram\b[^>]*>([^<]*)</nvram>`)
	nvramTemplateAttrRe = regexp.MustCompile(`\stemplate=(?:'([^']*)'|"([^"]*)")`)
	nvramTmplFormatRe   = regexp.MustCompile(`\stemplateFormat=(?:'([^']*)'|"([^"]*)")`)
	nvramFormatAttrRe   = regexp.MustCompile(`\sformat=(?:'[^']*'|"[^"]*")`)
)

func attrValue(re *regexp.Regexp, tag string) (string, bool) {
	m := re.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	if m[1] != "" {
		return m[1], true
	}
	return m[2], true
}

// rewriteNvramTemplate points an existing domain XML's <nvram> at fw's
// template when the template it has now cannot work, so a VM defined before
// this fix (for example with a qcow2 template on libvirt 9.0, or a template
// file that does not exist) starts with a usable one.
//
// It leaves the XML alone when the template it has is usable, or when the
// VM's NVRAM file already exists (libvirt only reads the template to create
// that file). It changes only the <nvram> start tag's template,
// templateFormat and format attributes; the NVRAM file path is kept.
func rewriteNvramTemplate(domainXML string, fw *UEFIFirmware, libvirtVersion uint32, exists func(string) bool) (string, bool) {
	loc := nvramStartTagRe.FindStringIndex(domainXML)
	if loc == nil {
		return domainXML, false
	}
	tag := domainXML[loc[0]:loc[1]]
	current, ok := attrValue(nvramTemplateAttrRe, tag)
	if !ok {
		return domainXML, false
	}

	if m := nvramElementRe.FindStringSubmatch(domainXML); m != nil {
		if nvramPath := strings.TrimSpace(m[1]); nvramPath != "" && exists(nvramPath) {
			return domainXML, false
		}
	}

	currentFormat, _ := attrValue(nvramTmplFormatRe, tag)
	isQcow2 := currentFormat == NvramTemplateQcow2 || strings.HasSuffix(current, ".qcow2")
	if exists(current) && (!isQcow2 || LibvirtSupportsTemplateFormat(libvirtVersion)) {
		return domainXML, false
	}

	newTag := nvramTmplFormatRe.ReplaceAllString(tag, "")
	newTag = nvramFormatAttrRe.ReplaceAllString(newTag, "")
	attrs := fmt.Sprintf(" template='%s'", fw.NvramTemplate)
	if fw.TemplateFormat == NvramTemplateQcow2 {
		attrs += " templateFormat='qcow2'"
	}
	newTag = nvramTemplateAttrRe.ReplaceAllLiteralString(newTag, attrs)
	if newTag == tag {
		return domainXML, false
	}
	return domainXML[:loc[0]] + newTag + domainXML[loc[1]:], true
}

// PrepareUEFIDomainForStart checks that this host can boot a UEFI VM of the
// given OS type and, if the defined domain's NVRAM template cannot work here,
// points it at one that can. It returns a *common.VMError with code
// UEFI_FIRMWARE_UNAVAILABLE when UEFI cannot be used at all.
func PrepareUEFIDomainForStart(uuid, osType string) error {
	version := hostLibvirtVersion()
	fw, err := resolveUEFIFirmware(isWindowsOS(osType), version, fileExists)
	if err != nil {
		return err
	}

	conn, err := GetConnection()
	if err != nil {
		return err
	}
	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return fmt.Errorf("failed to find domain: %w", err)
	}
	defer domain.Free()

	xml, err := domain.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE)
	if err != nil {
		return fmt.Errorf("failed to get domain XML: %w", err)
	}
	newXML, changed := rewriteNvramTemplate(xml, fw, version, fileExists)
	if !changed {
		return nil
	}
	if _, err := conn.DomainDefineXML(newXML); err != nil {
		return fmt.Errorf("failed to update NVRAM template: %w", err)
	}
	logger.Info("Pointed the domain's NVRAM template at one this host's libvirt can use",
		zap.String("uuid", uuid), zap.String("template", fw.NvramTemplate),
		zap.String("templateFormat", fw.TemplateFormat), zap.String("libvirtVersion", FormatLibvirtVersion(version)))
	return nil
}
