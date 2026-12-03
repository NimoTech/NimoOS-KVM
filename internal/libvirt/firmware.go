package libvirt

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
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
	// formatInvalidQcow2 is what probeFile reports for a file that starts
	// like a qcow2 image but is not a complete one (for example a conversion
	// that was interrupted). It is never usable.
	formatInvalidQcow2 = "invalid-qcow2"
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

// UEFIStatus describes whether UEFI can be offered for new VMs on this host.
// It is returned as-is by GET /v1/kvm/settings under "uefi".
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
	// Remote is true when the daemon's firmware files are not visible to this
	// service (remote libvirt, or firmware_files=remote): availability is
	// then assumed, not checked.
	Remote bool `json:"remote,omitempty"`
}

// fileProbe reports whether path is a usable (regular, non-empty, readable)
// file and, if so, its image format: NvramTemplateQcow2, NvramTemplateRaw or
// formatInvalidQcow2. It is used for firmware images and templates. Tests
// replace it with a map.
type fileProbe func(path string) (exists bool, format string)

// inactiveXMLFlags reads the persistent definition including secrets (VNC
// and SPICE passwords, ...). Any XML this service redefines a domain from,
// or keeps for a rollback, must be read this way, or redefining it would
// silently drop them. Never log XML read with these flags.
const inactiveXMLFlags = libvirt.DOMAIN_XML_INACTIVE | libvirt.DOMAIN_XML_SECURE

// presence is what we know about a file the libvirt daemon will open.
type presence int

const (
	absent  presence = iota // confirmed not there: libvirt will create it
	present                 // there (possibly unreadable by us): libvirt reuses it
	unknown                 // cannot tell: change nothing
)

// pathPresence tells whether a file exists, the way libvirt checks it
// (existence only: the daemon may be able to open what this service cannot,
// and it reuses even an empty NVRAM file).
type pathPresence func(path string) presence

func statPresence(path string) presence {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return present
	case errors.Is(err, os.ErrNotExist):
		return absent
	default:
		return unknown
	}
}

var qcow2Magic = []byte{'Q', 'F', 'I', 0xfb}

// probeFile is the real fileProbe. It goes by content, not file name: libvirt
// does not infer a template's format from its extension either. A qcow2 file
// must have a sane header and at least the clusters every qcow2 image has.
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

	header := make([]byte, 24)
	n, _ := io.ReadFull(f, header)
	if n < len(qcow2Magic) || !bytes.Equal(header[:len(qcow2Magic)], qcow2Magic) {
		return true, NvramTemplateRaw
	}
	if n < len(header) {
		return true, formatInvalidQcow2
	}
	version := binary.BigEndian.Uint32(header[4:8])
	clusterBits := binary.BigEndian.Uint32(header[20:24])
	if (version != 2 && version != 3) || clusterBits < 9 || clusterBits > 21 ||
		info.Size() < 2*(int64(1)<<clusterBits) {
		return true, formatInvalidQcow2
	}
	return true, NvramTemplateQcow2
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
//   - libvirt >= 10.10 and a valid qcow2 VARS template: use it (qcow2 NVRAM
//     keeps internal snapshots possible).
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
		switch {
		case !codeOK || !qcow2Exists:
		case qcow2Format == NvramTemplateQcow2:
			reason = fmt.Sprintf("UEFI NVRAM template %s is qcow2, which libvirt %s cannot use (needs 10.10.0 or later); choose BIOS, or reinstall the ovmf package to restore %s",
				files.varsQcow2, versionOrUnknown(libvirtVersion), files.varsRaw)
		default:
			reason = fmt.Sprintf("UEFI NVRAM template %s is not a valid qcow2 image; choose BIOS, or reinstall the ovmf package to restore %s",
				files.varsQcow2, files.varsRaw)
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

// isLocalLibvirt reports whether the firmware files the libvirt daemon uses
// are visible to this service, so that checking them here says something
// about what libvirt will see. The kvm.firmware_files setting can say so
// outright ("local" or "remote"); by default ("auto") it goes by the
// connection's effective URI (an empty configured URI may resolve to
// anything through LIBVIRT_DEFAULT_URI or uri_default), falling back to the
// configured one if libvirt is down.
func isLocalLibvirt() bool {
	switch config.FirmwareFiles {
	case "local":
		return true
	case "remote":
		return false
	}
	uri := config.LibvirtURI
	if conn, err := GetConnection(); err == nil {
		if effective, err := conn.GetURI(); err == nil {
			uri = effective
		}
	}
	return isLocalURI(uri)
}

// isLocalURI: no host (qemu:///system, qemu+unix:///system?socket=...) or a
// loopback host (qemu+ssh://localhost/system) means the daemon is on this
// machine; any other host is remote.
func isLocalURI(uri string) bool {
	if uri == "" {
		return true
	}
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	transport := ""
	if i := strings.Index(u.Scheme, "+"); i >= 0 {
		transport = u.Scheme[i+1:]
	}
	switch u.Hostname() {
	case "":
		return transport == "" || transport == "unix"
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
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
//
// With a remote libvirt, files on this machine say nothing about the daemon's
// host, so nothing is checked here: the ovmf paths are assumed (raw template,
// or qcow2 from libvirt 10.10) and the daemon reports any problem when the VM
// starts.
func ResolveUEFIFirmware(osType string) (*UEFIFirmware, error) {
	return resolveUEFIFirmwareFor(osType, hostLibvirtVersion())
}

func resolveUEFIFirmwareFor(osType string, version uint32) (*UEFIFirmware, error) {
	if !isLocalLibvirt() {
		return remoteUEFIFirmware(isWindowsOS(osType), version), nil
	}
	fw, _, err := resolveUEFIFirmware(isWindowsOS(osType), version, probeFile)
	return fw, err
}

func remoteUEFIFirmware(secureBoot bool, libvirtVersion uint32) *UEFIFirmware {
	files := ovmfFileSet(secureBoot)
	if LibvirtSupportsTemplateFormat(libvirtVersion) {
		return &UEFIFirmware{Loader: files.code, NvramTemplate: files.varsQcow2, TemplateFormat: NvramTemplateQcow2}
	}
	return &UEFIFirmware{Loader: files.code, NvramTemplate: files.varsRaw, TemplateFormat: NvramTemplateRaw}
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

// GetUEFIStatus reports whether UEFI can be offered for new VMs on this host.
func GetUEFIStatus() UEFIStatus {
	version := hostLibvirtVersion()
	if !isLocalLibvirt() {
		return UEFIStatus{
			Available:           true,
			WindowsAvailable:    true,
			Remote:              true,
			Reason:              "the libvirt daemon's firmware files are not visible to this service (remote libvirt, or firmware_files=remote); UEFI firmware is not checked until a VM starts",
			LibvirtVersion:      FormatLibvirtVersion(version),
			NvramTemplateFormat: remoteUEFIFirmware(false, version).TemplateFormat,
		}
	}
	return uefiStatus(version, probeFile)
}

// EnsureQcow2NvramTemplates prepares qcow2 copies of the raw OVMF VARS
// templates, which only libvirt 10.10.0+ can use, then logs whether UEFI is
// usable and why not. It never fails startup: BIOS VMs do not need UEFI.
func EnsureQcow2NvramTemplates() {
	if !isLocalLibvirt() {
		logger.Info("libvirt is remote; UEFI firmware is not checked or prepared on this machine", zap.String("uri", config.LibvirtURI))
		return
	}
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

// convertToQcow2 writes dst through a uniquely named temporary file in the
// same directory and renames it into place only after qemu-img succeeded and
// the result checks out, so a failed, interrupted or concurrent conversion
// never publishes a half-written template.
func convertToQcow2(src, dst string) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmp) // no-op once renamed

	cmd := exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", src, tmp)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert %s failed: %s: %w", src, strings.TrimSpace(string(output)), err)
	}
	if ok, format := probeFile(tmp); !ok || format != NvramTemplateQcow2 {
		return fmt.Errorf("qemu-img convert %s produced no valid qcow2 image", src)
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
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

// buildOSSectionWithFirmware renders the <os> element of a new UEFI domain
// around the given <loader> and <nvram> XML.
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
	// One version for both choosing the template and writing its formats.
	version := hostLibvirtVersion()
	fw, err := resolveUEFIFirmwareFor(osType, version)
	if err != nil {
		return "", err
	}
	return buildUEFIFirmwareXML(fw, version), nil
}

type span struct{ start, end int }

// domainFirmware is what parseDomainFirmware finds under /domain/os. Offsets
// are byte offsets into the parsed XML.
type domainFirmware struct {
	os         span   // the whole <os> element
	osFirmware string // <os firmware='...'> (libvirt firmware autoselection)
	boots      []span // each /domain/os/boot element
	osCloseTag int    // offset of </os>

	hasLoader       bool
	loaderPath      string
	loaderStateless bool
	loader          span // the whole <loader> element

	hasNvram         bool
	nvram            span // the whole <nvram> element
	nvramTag         span // its start tag
	nvramSelfClosing bool
	nvramAttrs       []xml.Attr
	nvramType        string // "", "file", "network", ...
	nvramPath        string // text content, or <source file=...>
}

func attr(attrs []xml.Attr, name string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// isUEFI reports whether the domain is defined with UEFI firmware, either
// explicitly (a loader) or through libvirt's firmware autoselection.
func (fw *domainFirmware) isUEFI() bool {
	return fw.hasLoader || fw.osFirmware == "efi"
}

// parseDomainFirmware locates /domain/os and its loader, nvram and boot
// children with an XML tokenizer, so same-named elements elsewhere (for
// example under <metadata>) are never mistaken for them, and values come back
// unescaped.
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
			case "domain/os":
				fw.os.start = start
				fw.osFirmware, _ = attr(t.Attr, "firmware")
			case "domain/os/boot":
				fw.boots = append(fw.boots, span{start: start})
			case "domain/os/loader":
				fw.hasLoader = true
				fw.loader.start = start
				stateless, _ := attr(t.Attr, "stateless")
				fw.loaderStateless = stateless == "yes"
				text.Reset()
			case "domain/os/nvram":
				fw.hasNvram = true
				fw.nvram.start = start
				fw.nvramTag = span{start, end}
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
			case "domain/os":
				fw.os.end = end
				fw.osCloseTag = start
			case "domain/os/boot":
				fw.boots[len(fw.boots)-1].end = end
			case "domain/os/loader":
				fw.loader.end = end
				fw.loaderPath = strings.TrimSpace(text.String())
			case "domain/os/nvram":
				fw.nvram.end = end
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
// ovmf package installs, or returns ok=false for any other loader: we cannot
// know which VARS image matches it.
//
// It only looks at the VARS templates: the loader's existence was already
// established the lenient way (presence), and the daemon may be able to
// read it when this service cannot. fw is nil when the ovmf templates are
// not usable either.
func templateForLoader(loader string, libvirtVersion uint32, probe fileProbe) (fw *UEFIFirmware, ok bool) {
	for _, secureBoot := range []bool{false, true} {
		files := ovmfFileSet(secureBoot)
		if loader != files.code {
			continue
		}
		if exists, format := probe(files.varsQcow2); exists && format == NvramTemplateQcow2 && templateUsable(format, libvirtVersion) {
			return &UEFIFirmware{Loader: loader, NvramTemplate: files.varsQcow2, TemplateFormat: NvramTemplateQcow2}, true
		}
		if exists, format := probe(files.varsRaw); exists && format == NvramTemplateRaw {
			return &UEFIFirmware{Loader: loader, NvramTemplate: files.varsRaw, TemplateFormat: NvramTemplateRaw}, true
		}
		return nil, true
	}
	return nil, false
}

// planUEFIStart decides whether a defined domain can start on this host and,
// if its NVRAM template cannot work here, returns the XML pointing at one
// that can. It goes by the domain's own XML, not by the VM model or by what a
// new VM would get, so a VM keeps working as long as its own files are there:
//
//   - BIOS domains, firmware autoselection (<os firmware='efi'>, even after
//     libvirt wrote the selected loader back), stateless loaders and
//     network-backed NVRAM are libvirt's business and pass unchanged, before
//     any file is looked at;
//   - the loader must not be confirmed missing;
//   - if the VM's NVRAM file exists, or we cannot tell, libvirt reuses it
//     and never reads the template, so nothing is changed;
//   - otherwise the template must exist and be in a format this libvirt can
//     seed from (if it exists but we cannot read it, nothing is changed). If
//     it is not, or there is no template, an ovmf loader gets the matching
//     ovmf template; a custom loader with an unusable template is refused,
//     and a custom loader without a template is left to the daemon's
//     qemu.conf.
//
// probe reads templates (it needs their format); presenceOf only tells
// whether a file exists. On libvirt >= 10.10 templateFormat and format are
// made explicit and equal to the template's real format; before 10.10 both
// are removed. Only the <nvram> start tag changes.
func planUEFIStart(domainXML string, libvirtVersion uint32, probe fileProbe, presenceOf pathPresence) (string, bool, error) {
	fw, err := parseDomainFirmware(domainXML)
	if err != nil {
		return domainXML, false, err
	}
	if !fw.hasLoader || fw.osFirmware == "efi" || fw.loaderStateless || fw.loaderPath == "" {
		return domainXML, false, nil
	}
	if presenceOf(fw.loaderPath) == absent {
		return domainXML, false, missingLoader(fw.loaderPath)
	}
	if !fw.hasNvram || (fw.nvramType != "" && fw.nvramType != "file") {
		return domainXML, false, nil
	}
	if fw.nvramPath != "" && presenceOf(fw.nvramPath) != absent {
		return domainXML, false, nil
	}
	for _, a := range fw.nvramAttrs {
		if a.Name.Space != "" {
			// Not something this service writes; leave it to libvirt.
			return domainXML, false, nil
		}
	}

	var chosen *UEFIFirmware
	template, hasTemplate := attr(fw.nvramAttrs, "template")
	hasTemplate = hasTemplate && template != ""
	exists, format := false, ""
	if hasTemplate {
		exists, format = probe(template)
		if !exists && presenceOf(template) != absent {
			// There, but we cannot read it to learn its format: the
			// daemon may well be able to. Leave it alone.
			return domainXML, false, nil
		}
	}
	if exists && templateUsable(format, libvirtVersion) {
		chosen = &UEFIFirmware{Loader: fw.loaderPath, NvramTemplate: template, TemplateFormat: format}
	} else {
		replacement, known := templateForLoader(fw.loaderPath, libvirtVersion, probe)
		switch {
		case replacement != nil:
			chosen = replacement
		case !hasTemplate:
			// No template of its own and none of ours to give: the
			// daemon picks one from qemu.conf, as it always did.
			return domainXML, false, nil
		case known:
			return domainXML, false, uefiUnavailable(fmt.Sprintf(
				"the VM's UEFI NVRAM template %s cannot be used by libvirt %s and the ovmf templates are missing; choose BIOS, or install the ovmf package and try again",
				template, versionOrUnknown(libvirtVersion)), []string{ovmfFileSet(fw.loaderPath == ovmfFileSet(true).code).varsRaw})
		default:
			return domainXML, false, uefiUnavailable(fmt.Sprintf(
				"the VM's UEFI NVRAM template %s cannot be used by libvirt %s, and there is no known replacement for its custom loader %s; choose BIOS or fix the template",
				template, versionOrUnknown(libvirtVersion), fw.loaderPath), nil)
		}
	}

	attrs := make([]xml.Attr, 0, len(fw.nvramAttrs)+3)
	templateSet := false
	for _, a := range fw.nvramAttrs {
		switch a.Name.Local {
		case "templateFormat", "format":
			continue
		case "template":
			a.Value = chosen.NvramTemplate
			templateSet = true
		}
		attrs = append(attrs, a)
	}
	if !templateSet {
		attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "template"}, Value: chosen.NvramTemplate})
	}
	attrs = append(attrs, nvramFormatAttrs(chosen.TemplateFormat, libvirtVersion)...)

	if sameAttrs(attrs, fw.nvramAttrs) {
		return domainXML, false, nil
	}
	newTag := renderStartTag("nvram", attrs, fw.nvramSelfClosing)
	return domainXML[:fw.nvramTag.start] + newTag + domainXML[fw.nvramTag.end:], true, nil
}

// isAccessDenied reports whether err is libvirt refusing the operation on
// permission grounds (ACL or read-only connection).
func isAccessDenied(err error) bool {
	var lerr libvirt.Error
	if !errors.As(err, &lerr) {
		return false
	}
	return lerr.Code == libvirt.ERR_ACCESS_DENIED || lerr.Code == libvirt.ERR_OPERATION_DENIED
}

func missingLoader(path string) error {
	return uefiUnavailable(
		"the VM's UEFI firmware is missing from this host; choose BIOS, or install the ovmf package and try again",
		[]string{path})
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

// existingUEFIOSSection returns the <os> element of an already-defined UEFI
// domain with only its boot order replaced, so that regenerating its XML
// (a settings change, or the switch to disk boot after install) keeps
// everything firmware-related as it is: loader, NVRAM file, template and
// formats, firmware autoselection and its features. It returns "" when the
// domain is not UEFI.
func existingUEFIOSSection(domainXML, bootOrder string) (string, error) {
	fw, err := parseDomainFirmware(domainXML)
	if err != nil {
		return "", err
	}
	if !fw.isUEFI() || fw.os.end == 0 {
		return "", nil
	}

	var b strings.Builder
	pos := fw.os.start
	for _, boot := range fw.boots {
		b.WriteString(domainXML[pos:boot.start])
		pos = boot.end
	}
	b.WriteString(domainXML[pos:fw.osCloseTag])
	// Drop the blank lines the removed <boot> elements leave behind.
	lines := strings.Split(strings.TrimRight(b.String(), " \t\n"), "\n")
	kept := lines[:0]
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n") + "\n    " + bootOrder + "\n  " + domainXML[fw.osCloseTag:fw.os.end], nil
}

// PrepareDomainForStart checks that a defined domain's UEFI firmware (if
// any) is usable on this host and, if its NVRAM template cannot work here,
// points it at one that can (see planUEFIStart). It only touches the
// persistent definition, so it can also run while the VM is running (before
// a restart). It returns a *common.VMError with code
// UEFI_FIRMWARE_UNAVAILABLE when the VM's firmware is missing. BIOS domains
// pass unchanged. With a remote libvirt it does nothing: local files say
// nothing about the remote host.
//
// The decision is made on the plain inactive XML, which starting a VM always
// allowed reading; the definition with secrets (needed so redefining keeps
// VNC/SPICE passwords) is only read when something has to change.
func PrepareDomainForStart(uuid string) error {
	if !isLocalLibvirt() {
		return nil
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

	plainXML, err := domain.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE)
	if isAccessDenied(err) {
		// Starting never needed to read the definition; let the daemon
		// decide, as before this check existed.
		logger.Info("Not allowed to read the domain definition; leaving the firmware check to libvirt", zap.String("uuid", uuid))
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to get domain XML: %w", err)
	}
	version := connLibvirtVersion(conn)
	if _, changed, err := planUEFIStart(plainXML, version, probeFile, statPresence); err != nil || !changed {
		return err
	}

	secureXML, err := domain.GetXMLDesc(inactiveXMLFlags)
	if err != nil {
		return fmt.Errorf("failed to get domain XML to update its NVRAM template: %w", err)
	}
	newXML, changed, err := planUEFIStart(secureXML, version, probeFile, statPresence)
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
