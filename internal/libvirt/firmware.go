package libvirt

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
// shipped by Debian 12, drop the attribute and copy the template byte for
// byte into a file QEMU then opens as raw, so only a raw template works there.
//
// From 10.10.0 libvirt refuses to create the NVRAM file when the template
// format differs from the NVRAM format ("conversion of the nvram template to
// another target format is not supported"), and an NVRAM that already has a
// path but no format inherits the loader's (raw). So on those versions we
// always write templateFormat and format explicitly, and equal.
const libvirtTemplateFormatVersion uint32 = 10010000

// Image formats, as written into templateFormat and format.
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
	// MissingFiles lists the files whose absence makes UEFI (Linux guests)
	// unavailable.
	MissingFiles   []string `json:"missingFiles,omitempty"`
	LibvirtVersion string   `json:"libvirtVersion,omitempty"`
	// NvramTemplateFormat is the template format new Linux UEFI VMs would get.
	NvramTemplateFormat string `json:"nvramTemplateFormat,omitempty"`
}

// fileProbe reports whether path is a usable (regular, non-empty) file and,
// if so, its image format: NvramTemplateQcow2 or NvramTemplateRaw. Tests
// replace it with a map.
type fileProbe func(path string) (exists bool, format string)

var qcow2Magic = []byte{'Q', 'F', 'I', 0xfb}

// probeFile is the real fileProbe. It goes by content, not file name: libvirt
// does not infer a template's format from its extension either.
func probeFile(path string) (bool, string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false, ""
	}
	f, err := os.Open(path)
	if err != nil {
		return false, ""
	}
	defer f.Close()
	head := make([]byte, len(qcow2Magic))
	if _, err := io.ReadFull(f, head); err == nil && bytes.Equal(head, qcow2Magic) {
		return true, NvramTemplateQcow2
	}
	return true, NvramTemplateRaw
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

// LibvirtSupportsTemplateFormat reports whether a libvirt version, encoded as
// major*1,000,000 + minor*1,000 + release (what virConnectGetLibVersion
// returns), understands <nvram templateFormat>. An unknown version (0) is
// treated as not supporting it, which takes the raw-template path.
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

func versionOrUnknown(version uint32) string {
	if v := FormatLibvirtVersion(version); v != "" {
		return v
	}
	return "(unknown version)"
}

func uefiUnavailable(reason string, missing []string) *common.VMError {
	msg := reason
	if len(missing) > 0 {
		msg = fmt.Sprintf("%s (missing: %s)", reason, strings.Join(missing, ", "))
	}
	return common.NewVMError(UEFIFirmwareUnavailableCode, msg, nil)
}

const uefiNotInstalledReason = "UEFI firmware (ovmf) is not installed on this host; choose BIOS, or install the ovmf package and try again"

// templateUsable reports whether a template of the given format can seed an
// NVRAM file on this libvirt: raw always, qcow2 only from 10.10.0.
func templateUsable(format string, libvirtVersion uint32) bool {
	return format == NvramTemplateRaw || (format == NvramTemplateQcow2 && LibvirtSupportsTemplateFormat(libvirtVersion))
}

// resolveUEFIFirmware picks the loader and NVRAM template for a new UEFI
// domain from the files that exist, given the libvirt version. It touches
// nothing; probe decides which files are present and what they contain.
//
//   - no OVMF_CODE image: UEFI is unavailable.
//   - libvirt >= 10.10 and a qcow2 VARS template: use it (qcow2 NVRAM keeps
//     internal snapshots possible).
//   - otherwise a raw VARS template: use it; every libvirt version can.
//   - otherwise: unavailable.
//
// On failure it also returns the files whose absence is the reason.
func resolveUEFIFirmware(secureBoot bool, libvirtVersion uint32, probe fileProbe) (*UEFIFirmware, []string, error) {
	files := ovmfFileSet(secureBoot)

	codeOK, _ := probe(files.code)
	qcow2Exists, qcow2Format := probe(files.varsQcow2)
	rawExists, rawFormat := probe(files.varsRaw)
	qcow2OK := qcow2Exists && qcow2Format == NvramTemplateQcow2 && templateUsable(NvramTemplateQcow2, libvirtVersion)
	rawOK := rawExists && rawFormat == NvramTemplateRaw

	var missing []string
	if !codeOK {
		missing = append(missing, files.code)
	}
	if !qcow2OK && !rawOK {
		missing = append(missing, files.varsRaw)
	}
	if len(missing) > 0 {
		reason := uefiNotInstalledReason
		if codeOK && qcow2Exists && !qcow2OK {
			reason = fmt.Sprintf("UEFI NVRAM template %s is qcow2, which libvirt %s cannot use (needs 10.10.0 or later); choose BIOS, or reinstall the ovmf package to restore %s",
				files.varsQcow2, versionOrUnknown(libvirtVersion), files.varsRaw)
		}
		return nil, missing, uefiUnavailable(reason, missing)
	}

	fw := &UEFIFirmware{Loader: files.code}
	if qcow2OK {
		fw.NvramTemplate, fw.TemplateFormat = files.varsQcow2, NvramTemplateQcow2
	} else {
		fw.NvramTemplate, fw.TemplateFormat = files.varsRaw, NvramTemplateRaw
	}
	return fw, nil, nil
}

func isWindowsOS(osType string) bool {
	return strings.Contains(strings.ToLower(osType), "windows")
}

// hostLibvirtVersion returns the libvirt version, or 0 if libvirt cannot be
// reached (callers then take the raw-template path).
func hostLibvirtVersion() uint32 {
	conn, err := GetConnection()
	if err != nil {
		return 0
	}
	return connLibvirtVersion(conn)
}

func connLibvirtVersion(conn *libvirt.Connect) uint32 {
	version, err := conn.GetLibVersion()
	if err != nil {
		logger.Error("Failed to read libvirt version", zap.Error(err))
		return 0
	}
	return version
}

// ResolveUEFIFirmware returns the UEFI firmware a new VM of the given OS type
// should use on this host, or a *common.VMError with code
// UEFI_FIRMWARE_UNAVAILABLE explaining why UEFI cannot be used.
func ResolveUEFIFirmware(osType string) (*UEFIFirmware, error) {
	fw, _, err := resolveUEFIFirmware(isWindowsOS(osType), hostLibvirtVersion(), probeFile)
	return fw, err
}

// CheckUEFIFirmware reports whether a new UEFI VM of the given OS type, or a
// VM switching to UEFI, can be set up on this host.
func CheckUEFIFirmware(osType string) error {
	_, err := ResolveUEFIFirmware(osType)
	return err
}

func uefiStatus(libvirtVersion uint32, probe fileProbe) UEFIStatus {
	status := UEFIStatus{LibvirtVersion: FormatLibvirtVersion(libvirtVersion)}

	_, _, winErr := resolveUEFIFirmware(true, libvirtVersion, probe)
	status.WindowsAvailable = winErr == nil

	fw, missing, err := resolveUEFIFirmware(false, libvirtVersion, probe)
	if err != nil {
		status.Code = UEFIFirmwareUnavailableCode
		status.Reason = err.Error()
		var vmErr *common.VMError
		if errors.As(err, &vmErr) {
			status.Code, status.Reason = vmErr.Code, vmErr.Message
		}
		status.MissingFiles = missing
		return status
	}
	status.Available = true
	status.NvramTemplateFormat = fw.TemplateFormat
	return status
}

// GetUEFIStatus reports whether UEFI can be offered on this host.
func GetUEFIStatus() UEFIStatus {
	return uefiStatus(hostLibvirtVersion(), probeFile)
}

// EnsureQcow2NvramTemplates prepares qcow2 copies of the raw OVMF VARS
// templates, which only libvirt 10.10.0+ can use, then logs whether UEFI is
// usable and why not. It never fails startup: BIOS VMs do not need UEFI.
func EnsureQcow2NvramTemplates() {
	version := hostLibvirtVersion()

	if LibvirtSupportsTemplateFormat(version) {
		for _, secureBoot := range []bool{false, true} {
			files := ovmfFileSet(secureBoot)
			if ok, format := probeFile(files.varsRaw); !ok || format != NvramTemplateRaw {
				continue
			}
			if ok, format := probeFile(files.varsQcow2); ok && format == NvramTemplateQcow2 {
				continue
			}
			if err := convertToQcow2(files.varsRaw, files.varsQcow2); err != nil {
				logger.Error("Failed to prepare qcow2 NVRAM template; new UEFI VMs will use the raw template instead",
					zap.String("source", files.varsRaw), zap.String("target", files.varsQcow2), zap.Error(err))
			}
		}
	}

	status := uefiStatus(version, probeFile)
	if status.Available {
		logger.Info("UEFI firmware available",
			zap.String("libvirtVersion", status.LibvirtVersion),
			zap.String("nvramTemplateFormat", status.NvramTemplateFormat),
			zap.Bool("windowsSecureBootAvailable", status.WindowsAvailable))
		return
	}
	logger.Error("UEFI firmware unavailable; creating UEFI VMs or switching VMs to UEFI will be refused until it is installed (BIOS VMs are unaffected)",
		zap.String("code", status.Code),
		zap.String("reason", status.Reason),
		zap.Strings("missingFiles", status.MissingFiles),
		zap.String("libvirtVersion", status.LibvirtVersion))
}

// convertToQcow2 writes dst through a temporary file in the same directory
// and renames it into place only after qemu-img succeeded, so a failed or
// interrupted conversion never leaves a half-written template behind.
func convertToQcow2(src, dst string) error {
	tmp := dst + ".tmp"
	_ = os.Remove(tmp)
	cmd := exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", src, tmp)
	if output, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("qemu-img convert %s failed: %s: %w", src, strings.TrimSpace(string(output)), err)
	}
	if ok, format := probeFile(tmp); !ok || format != NvramTemplateQcow2 {
		_ = os.Remove(tmp)
		return fmt.Errorf("qemu-img convert %s produced no qcow2 image", src)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// nvramFormatAttrs returns the format attributes to write for a template:
// templateFormat and format, equal, on libvirt >= 10.10; none before that,
// where templateFormat is unknown and the NVRAM file is always raw.
func nvramFormatAttrs(templateFormat string, libvirtVersion uint32) []xml.Attr {
	if !LibvirtSupportsTemplateFormat(libvirtVersion) {
		return nil
	}
	return []xml.Attr{
		{Name: xml.Name{Local: "templateFormat"}, Value: templateFormat},
		{Name: xml.Name{Local: "format"}, Value: templateFormat},
	}
}

func escapeXML(v string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(v))
	return b.String()
}

func renderStartTag(name string, attrs []xml.Attr, selfClosing bool) string {
	var b strings.Builder
	b.WriteString("<" + name)
	for _, a := range attrs {
		b.WriteString(" " + a.Name.Local + "='" + escapeXML(a.Value) + "'")
	}
	if selfClosing {
		b.WriteString("/>")
	} else {
		b.WriteString(">")
	}
	return b.String()
}

// buildOSSectionWithFirmware renders the <os> element of a UEFI domain around
// the given <loader> and <nvram> XML.
func buildOSSectionWithFirmware(machineType, firmwareXML, bootOrder string) string {
	return fmt.Sprintf(`<os>
    <type arch='x86_64' machine='%s'>hvm</type>
    %s
    %s
  </os>`, machineType, firmwareXML, bootOrder)
}

// buildUEFIFirmwareXML renders <loader> and <nvram> for a new UEFI domain.
func buildUEFIFirmwareXML(fw *UEFIFirmware, libvirtVersion uint32) string {
	attrs := append([]xml.Attr{{Name: xml.Name{Local: "template"}, Value: fw.NvramTemplate}},
		nvramFormatAttrs(fw.TemplateFormat, libvirtVersion)...)
	return fmt.Sprintf("<loader readonly='yes' type='pflash'>%s</loader>\n    %s",
		escapeXML(fw.Loader), renderStartTag("nvram", attrs, true))
}

// NewUEFIFirmwareXML resolves the firmware for a new UEFI VM of the given OS
// type and renders its <loader> and <nvram> elements.
func NewUEFIFirmwareXML(osType string) (string, error) {
	version := hostLibvirtVersion()
	fw, _, err := resolveUEFIFirmware(isWindowsOS(osType), version, probeFile)
	if err != nil {
		return "", err
	}
	return buildUEFIFirmwareXML(fw, version), nil
}

// domainFirmware is what parseDomainFirmware finds under /domain/os. Offsets
// are byte offsets into the parsed XML.
type domainFirmware struct {
	hasLoader              bool
	loaderPath             string
	loaderStart, loaderEnd int // the whole <loader> element

	hasNvram                   bool
	nvramStart, nvramEnd       int // the whole <nvram> element
	nvramTagStart, nvramTagEnd int // its start tag
	nvramSelfClosing           bool
	nvramAttrs                 []xml.Attr
	nvramType                  string // "", "file", "network", ...
	nvramPath                  string // text content, or <source file=...>
}

func attr(attrs []xml.Attr, name string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// parseDomainFirmware locates /domain/os/loader and /domain/os/nvram with an
// XML tokenizer, so same-named elements elsewhere (for example under
// <metadata>) are never mistaken for them, and values come back unescaped.
func parseDomainFirmware(domainXML string) (*domainFirmware, error) {
	d := xml.NewDecoder(strings.NewReader(domainXML))
	fw := &domainFirmware{}
	var stack []string
	var text strings.Builder

	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to parse domain XML: %w", err)
		}
		end := int(d.InputOffset())

		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			switch strings.Join(stack, "/") {
			case "domain/os/loader":
				fw.hasLoader = true
				fw.loaderStart = start
				text.Reset()
			case "domain/os/nvram":
				fw.hasNvram = true
				fw.nvramStart, fw.nvramTagStart, fw.nvramTagEnd = start, start, end
				fw.nvramSelfClosing = strings.HasSuffix(domainXML[start:end], "/>")
				fw.nvramAttrs = t.Copy().Attr
				fw.nvramType, _ = attr(t.Attr, "type")
				text.Reset()
			case "domain/os/nvram/source":
				if file, ok := attr(t.Attr, "file"); ok {
					fw.nvramPath = file
				}
			}
		case xml.CharData:
			if p := strings.Join(stack, "/"); p == "domain/os/loader" || p == "domain/os/nvram" {
				text.Write(t)
			}
		case xml.EndElement:
			switch strings.Join(stack, "/") {
			case "domain/os/loader":
				fw.loaderEnd = end
				fw.loaderPath = strings.TrimSpace(text.String())
			case "domain/os/nvram":
				fw.nvramEnd = end
				if p := strings.TrimSpace(text.String()); p != "" && fw.nvramPath == "" {
					fw.nvramPath = p
				}
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return fw, nil
}

// templateForLoader picks the ovmf template that belongs to a loader the
// ovmf package installs. A custom loader gets an error: we cannot know which
// VARS image matches it.
func templateForLoader(loader string, libvirtVersion uint32, probe fileProbe) (*UEFIFirmware, error) {
	for _, secureBoot := range []bool{false, true} {
		if loader == ovmfFileSet(secureBoot).code {
			fw, _, err := resolveUEFIFirmware(secureBoot, libvirtVersion, probe)
			return fw, err
		}
	}
	return nil, uefiUnavailable(fmt.Sprintf("the VM's UEFI NVRAM template cannot be used by libvirt %s, and there is no known replacement for its custom loader %s; choose BIOS or fix the template",
		versionOrUnknown(libvirtVersion), loader), nil)
}

// planUEFIStart decides whether a defined UEFI domain can start on this host
// and, if its NVRAM template cannot work here, returns the XML pointing at
// one that can. It goes by the domain's own XML, not by what a new VM would
// get, so a VM keeps working as long as its own files are there:
//
//   - its loader must exist;
//   - if its NVRAM file already exists, libvirt reuses it and never reads
//     the template, so nothing else matters;
//   - otherwise its template must exist and be in a format this libvirt can
//     seed from; if not, it is replaced by the ovmf template that matches
//     the loader.
//
// On libvirt >= 10.10 templateFormat and format are made explicit and equal
// to the template's real format; before 10.10 both are removed. Only the
// <nvram> start tag changes; the NVRAM path and the rest stay as they are.
func planUEFIStart(domainXML string, libvirtVersion uint32, probe fileProbe) (string, bool, error) {
	fw, err := parseDomainFirmware(domainXML)
	if err != nil {
		return domainXML, false, err
	}
	if !fw.hasLoader || fw.loaderPath == "" {
		return domainXML, false, nil
	}
	if ok, _ := probe(fw.loaderPath); !ok {
		return domainXML, false, uefiUnavailable(
			"the VM's UEFI firmware is missing from this host; choose BIOS, or install the ovmf package and try again",
			[]string{fw.loaderPath})
	}
	if !fw.hasNvram || (fw.nvramType != "" && fw.nvramType != "file") {
		return domainXML, false, nil
	}
	if fw.nvramPath != "" {
		if ok, _ := probe(fw.nvramPath); ok {
			return domainXML, false, nil
		}
	}
	template, ok := attr(fw.nvramAttrs, "template")
	if !ok || template == "" {
		return domainXML, false, nil
	}
	for _, a := range fw.nvramAttrs {
		if a.Name.Space != "" {
			// Not something this service writes; leave it to libvirt.
			return domainXML, false, nil
		}
	}

	var chosen *UEFIFirmware
	if exists, format := probe(template); exists && templateUsable(format, libvirtVersion) {
		chosen = &UEFIFirmware{Loader: fw.loaderPath, NvramTemplate: template, TemplateFormat: format}
	} else if chosen, err = templateForLoader(fw.loaderPath, libvirtVersion, probe); err != nil {
		return domainXML, false, err
	}

	attrs := make([]xml.Attr, 0, len(fw.nvramAttrs)+2)
	for _, a := range fw.nvramAttrs {
		switch a.Name.Local {
		case "templateFormat", "format":
			continue
		case "template":
			a.Value = chosen.NvramTemplate
		}
		attrs = append(attrs, a)
	}
	attrs = append(attrs, nvramFormatAttrs(chosen.TemplateFormat, libvirtVersion)...)

	if sameAttrs(attrs, fw.nvramAttrs) {
		return domainXML, false, nil
	}
	newTag := renderStartTag("nvram", attrs, fw.nvramSelfClosing)
	return domainXML[:fw.nvramTagStart] + newTag + domainXML[fw.nvramTagEnd:], true, nil
}

func sameAttrs(a, b []xml.Attr) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if v, ok := attr(b, x.Name.Local); !ok || v != x.Value {
			return false
		}
	}
	return true
}

// existingUEFIFirmwareXML returns the <loader> and <nvram> elements of a
// defined domain, verbatim, so that regenerating its XML (for a settings
// change or the switch to disk boot) keeps the VM's own loader, NVRAM file,
// template and formats instead of re-picking them. It returns "" when the
// domain has no loader (a BIOS domain).
func existingUEFIFirmwareXML(domainXML string) (string, error) {
	fw, err := parseDomainFirmware(domainXML)
	if err != nil {
		return "", err
	}
	if !fw.hasLoader {
		return "", nil
	}
	out := domainXML[fw.loaderStart:fw.loaderEnd]
	if fw.hasNvram {
		out += "\n    " + domainXML[fw.nvramStart:fw.nvramEnd]
	}
	return out, nil
}

func inactiveDomainXML(uuid string) (*libvirt.Connect, *libvirt.Domain, string, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, nil, "", err
	}
	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return nil, nil, "", fmt.Errorf("failed to find domain: %w", err)
	}
	xmlDesc, err := domain.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE)
	if err != nil {
		domain.Free()
		return nil, nil, "", fmt.Errorf("failed to get domain XML: %w", err)
	}
	return conn, domain, xmlDesc, nil
}

// CheckUEFIDomainStartable is the read-only half of PrepareUEFIDomainForStart:
// it reports whether a defined UEFI domain could start here (possibly after
// its template is fixed) without changing anything.
func CheckUEFIDomainStartable(uuid string) error {
	conn, domain, xmlDesc, err := inactiveDomainXML(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()
	_, _, err = planUEFIStart(xmlDesc, connLibvirtVersion(conn), probeFile)
	return err
}

// PrepareUEFIDomainForStart checks that a defined UEFI domain can start on
// this host and, if its NVRAM template cannot work here, points it at one
// that can (see planUEFIStart). It returns a *common.VMError with code
// UEFI_FIRMWARE_UNAVAILABLE when the VM's firmware is missing.
func PrepareUEFIDomainForStart(uuid string) error {
	conn, domain, xmlDesc, err := inactiveDomainXML(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()

	version := connLibvirtVersion(conn)
	newXML, changed, err := planUEFIStart(xmlDesc, version, probeFile)
	if err != nil || !changed {
		return err
	}
	redefined, err := conn.DomainDefineXML(newXML)
	if err != nil {
		return fmt.Errorf("failed to update NVRAM template: %w", err)
	}
	redefined.Free()
	logger.Info("Pointed the domain's NVRAM template at one this host's libvirt can use",
		zap.String("uuid", uuid), zap.String("libvirtVersion", FormatLibvirtVersion(version)))
	return nil
}
