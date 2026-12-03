package libvirt

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
)

const (
	libvirt9_0   uint32 = 9000000  // Debian 12 (bookworm)
	libvirt10_9  uint32 = 10009000 // last release without templateFormat
	libvirt10_10 uint32 = 10010000 // first release with templateFormat
	libvirt11_0  uint32 = 11000000
)

var (
	codeFd      = "/usr/share/OVMF/OVMF_CODE_4M.fd"
	varsFd      = "/usr/share/OVMF/OVMF_VARS_4M.fd"
	varsQcow2   = "/usr/share/OVMF/OVMF_VARS_4M.qcow2"
	codeMsFd    = "/usr/share/OVMF/OVMF_CODE_4M.ms.fd"
	varsMsFd    = "/usr/share/OVMF/OVMF_VARS_4M.ms.fd"
	varsMsQcow2 = "/usr/share/OVMF/OVMF_VARS_4M.ms.qcow2"
)

// probeMap is a fileProbe over path -> format.
type probeMap map[string]string

func (m probeMap) probe(p string) (bool, string) {
	f, ok := m[p]
	return ok, f
}

// existsIn is a probe in which the listed files exist, with the format their
// name suggests.
func existsIn(files ...string) fileProbe {
	m := probeMap{}
	for _, f := range files {
		if strings.HasSuffix(f, ".qcow2") {
			m[f] = NvramTemplateQcow2
		} else {
			m[f] = NvramTemplateRaw
		}
	}
	return m.probe
}

func requireUEFIUnavailable(t *testing.T, err error) *common.VMError {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var vmErr *common.VMError
	if !errors.As(err, &vmErr) {
		t.Fatalf("expected *common.VMError, got %T: %v", err, err)
	}
	if vmErr.Code != common.ErrCodeUEFIFirmwareUnavailable {
		t.Fatalf("expected code %s, got %s", common.ErrCodeUEFIFirmwareUnavailable, vmErr.Code)
	}
	return vmErr
}

func TestResolveUEFIFirmware(t *testing.T) {
	tests := []struct {
		name         string
		secureBoot   bool
		version      uint32
		probe        fileProbe
		wantMissing  []string
		wantLoader   string
		wantTemplate string
		wantFormat   string
	}{
		{
			name:        "firmware missing (ovmf not installed, as on 118)",
			version:     libvirt9_0,
			probe:       existsIn(),
			wantMissing: []string{codeFd, varsFd},
		},
		{
			name:        "firmware missing on new libvirt",
			version:     libvirt11_0,
			probe:       existsIn(),
			wantMissing: []string{codeFd, varsFd},
		},
		{
			name:        "VARS templates present but CODE missing",
			version:     libvirt9_0,
			probe:       existsIn(varsFd, varsQcow2),
			wantMissing: []string{codeFd},
		},
		{
			name:        "CODE missing on 10.10 with only a qcow2 template lists only CODE",
			version:     libvirt10_10,
			probe:       existsIn(varsQcow2),
			wantMissing: []string{codeFd},
		},
		{
			name:         "only .fd, libvirt 9.0",
			version:      libvirt9_0,
			probe:        existsIn(codeFd, varsFd),
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "only .fd, libvirt 10.10",
			version:      libvirt10_10,
			probe:        existsIn(codeFd, varsFd),
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 9.0 falls back to .fd",
			version:      libvirt9_0,
			probe:        existsIn(codeFd, varsFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 10.9 falls back to .fd",
			version:      libvirt10_9,
			probe:        existsIn(codeFd, varsFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 10.10 uses qcow2",
			version:      libvirt10_10,
			probe:        existsIn(codeFd, varsFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:         "qcow2 template present, libvirt 11.0 uses qcow2",
			version:      libvirt11_0,
			probe:        existsIn(codeFd, varsFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:         "a .qcow2 file that is not qcow2 inside is not used",
			version:      libvirt10_10,
			probe:        probeMap{codeFd: "raw", varsFd: "raw", varsQcow2: "raw"}.probe,
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "only qcow2 template, libvirt 10.10 uses it",
			version:      libvirt10_10,
			probe:        existsIn(codeFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:        "only qcow2 template, libvirt 9.0 cannot use it",
			version:     libvirt9_0,
			probe:       existsIn(codeFd, varsQcow2),
			wantMissing: []string{varsFd},
		},
		{
			name:         "unknown libvirt version takes the raw path",
			version:      0,
			probe:        existsIn(codeFd, varsFd, varsQcow2),
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "Windows uses the Secure Boot (.ms) pair",
			secureBoot:   true,
			version:      libvirt9_0,
			probe:        existsIn(codeFd, varsFd, codeMsFd, varsMsFd, varsMsQcow2),
			wantLoader:   codeMsFd,
			wantTemplate: varsMsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "Windows on libvirt 10.10 uses the .ms qcow2 template",
			secureBoot:   true,
			version:      libvirt10_10,
			probe:        existsIn(codeMsFd, varsMsFd, varsMsQcow2),
			wantLoader:   codeMsFd,
			wantTemplate: varsMsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:        "Windows without the .ms files is unavailable even if the plain pair exists",
			secureBoot:  true,
			version:     libvirt9_0,
			probe:       existsIn(codeFd, varsFd),
			wantMissing: []string{codeMsFd, varsMsFd},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fw, missing, err := resolveUEFIFirmware(tt.secureBoot, tt.version, tt.probe)
			if tt.wantMissing != nil {
				requireUEFIUnavailable(t, err)
				if fw != nil {
					t.Fatalf("expected no firmware, got %+v", fw)
				}
				if strings.Join(missing, ",") != strings.Join(tt.wantMissing, ",") {
					t.Fatalf("missing = %v, want %v", missing, tt.wantMissing)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if fw.Loader != tt.wantLoader || fw.NvramTemplate != tt.wantTemplate || fw.TemplateFormat != tt.wantFormat {
				t.Fatalf("got loader=%s template=%s format=%s, want loader=%s template=%s format=%s",
					fw.Loader, fw.NvramTemplate, fw.TemplateFormat, tt.wantLoader, tt.wantTemplate, tt.wantFormat)
			}
		})
	}
}

func TestResolveUEFIFirmwareErrorMessages(t *testing.T) {
	_, _, err := resolveUEFIFirmware(false, libvirt9_0, existsIn())
	vmErr := requireUEFIUnavailable(t, err)
	for _, want := range []string{"ovmf", "BIOS", codeFd, varsFd} {
		if !strings.Contains(vmErr.Message, want) {
			t.Errorf("message %q should mention %q", vmErr.Message, want)
		}
	}

	_, _, err = resolveUEFIFirmware(false, libvirt9_0, existsIn(codeFd, varsQcow2))
	vmErr = requireUEFIUnavailable(t, err)
	for _, want := range []string{"qcow2", "9.0.0", "10.10.0", varsFd} {
		if !strings.Contains(vmErr.Message, want) {
			t.Errorf("message %q should mention %q", vmErr.Message, want)
		}
	}
}

func TestLibvirtSupportsTemplateFormat(t *testing.T) {
	cases := map[uint32]bool{
		0:            false,
		libvirt9_0:   false,
		9002000:      false, // 9.2.0 added <nvram format>, not templateFormat
		libvirt10_9:  false,
		libvirt10_10: true,
		10010001:     true,
		libvirt11_0:  true,
	}
	for version, want := range cases {
		if got := LibvirtSupportsTemplateFormat(version); got != want {
			t.Errorf("LibvirtSupportsTemplateFormat(%d) = %v, want %v", version, got, want)
		}
	}
}

func TestFormatLibvirtVersion(t *testing.T) {
	cases := map[uint32]string{
		0:            "",
		libvirt9_0:   "9.0.0",
		libvirt10_10: "10.10.0",
		11002003:     "11.2.3",
	}
	for version, want := range cases {
		if got := FormatLibvirtVersion(version); got != want {
			t.Errorf("FormatLibvirtVersion(%d) = %q, want %q", version, got, want)
		}
	}
}

func TestUEFIStatus(t *testing.T) {
	t.Run("firmware missing", func(t *testing.T) {
		s := uefiStatus(libvirt9_0, existsIn())
		if s.Available || s.WindowsAvailable {
			t.Fatalf("expected UEFI unavailable, got %+v", s)
		}
		if s.Code != common.ErrCodeUEFIFirmwareUnavailable || s.Reason == "" {
			t.Fatalf("expected code and reason, got %+v", s)
		}
		if strings.Join(s.MissingFiles, ",") != codeFd+","+varsFd {
			t.Fatalf("unexpected missing files %v", s.MissingFiles)
		}
		if s.LibvirtVersion != "9.0.0" {
			t.Fatalf("unexpected libvirt version %q", s.LibvirtVersion)
		}
	})

	t.Run("missing files match the decision", func(t *testing.T) {
		s := uefiStatus(libvirt10_10, existsIn(varsQcow2))
		if s.Available || strings.Join(s.MissingFiles, ",") != codeFd {
			t.Fatalf("only CODE should be missing, got %+v", s)
		}
	})

	t.Run("only .fd on libvirt 9.0", func(t *testing.T) {
		s := uefiStatus(libvirt9_0, existsIn(codeFd, varsFd))
		if !s.Available || s.Code != "" || s.Reason != "" || len(s.MissingFiles) != 0 {
			t.Fatalf("expected UEFI available, got %+v", s)
		}
		if s.WindowsAvailable {
			t.Fatalf("Windows needs the .ms files, got %+v", s)
		}
		if s.NvramTemplateFormat != NvramTemplateRaw {
			t.Fatalf("expected raw template, got %q", s.NvramTemplateFormat)
		}
	})

	t.Run("full ovmf on libvirt 10.10", func(t *testing.T) {
		s := uefiStatus(libvirt10_10, existsIn(codeFd, varsFd, varsQcow2, codeMsFd, varsMsFd, varsMsQcow2))
		if !s.Available || !s.WindowsAvailable || s.NvramTemplateFormat != NvramTemplateQcow2 {
			t.Fatalf("unexpected status %+v", s)
		}
	})
}

func TestBuildUEFIFirmwareXML(t *testing.T) {
	raw := &UEFIFirmware{Loader: codeFd, NvramTemplate: varsFd, TemplateFormat: NvramTemplateRaw}
	qcow2 := &UEFIFirmware{Loader: codeFd, NvramTemplate: varsQcow2, TemplateFormat: NvramTemplateQcow2}

	cases := []struct {
		name    string
		fw      *UEFIFirmware
		version uint32
		want    string
	}{
		{"raw on 9.0 has no format attributes", raw, libvirt9_0, "<nvram template='" + varsFd + "'/>"},
		{"raw on 10.9 has no format attributes", raw, libvirt10_9, "<nvram template='" + varsFd + "'/>"},
		{"raw on 10.10 is explicit", raw, libvirt10_10, "<nvram template='" + varsFd + "' templateFormat='raw' format='raw'/>"},
		{"qcow2 on 10.10 sets both formats", qcow2, libvirt10_10, "<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='qcow2'/>"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := buildUEFIFirmwareXML(c.fw, c.version)
			if !strings.Contains(got, "<loader readonly='yes' type='pflash'>"+codeFd+"</loader>") || !strings.Contains(got, c.want) {
				t.Fatalf("got %q, want it to contain %q", got, c.want)
			}
		})
	}
}

// The <os> block of omarchy-450-test as libvirt 9.0 stored it on 118
// (virsh dumpxml --inactive): templateFormat was dropped on define. A
// <metadata> element with an unrelated <nvram> comes first, to make sure only
// /domain/os/nvram is touched.
const storedDomainLibvirt9 = `<domain type='kvm'>
  <name>omarchy-450-test</name>
  <metadata>
    <app:info xmlns:app="http://example.com/app"><app:os><nvram template='/elsewhere.qcow2'/></app:os></app:info>
  </metadata>
  <os>
    <type arch='x86_64' machine='pc-q35-7.2'>hvm</type>
    <loader readonly='yes' type='pflash'>/usr/share/OVMF/OVMF_CODE_4M.fd</loader>
    <nvram template='/usr/share/OVMF/OVMF_VARS_4M.qcow2'>/var/lib/libvirt/qemu/nvram/omarchy-450-test_VARS.fd</nvram>
    <boot dev='cdrom'/>
  </os>
</domain>`

const nvramFile = "/var/lib/libvirt/qemu/nvram/omarchy-450-test_VARS.fd"

func withNvram(newTag string) string {
	return strings.Replace(storedDomainLibvirt9, "<nvram template='/usr/share/OVMF/OVMF_VARS_4M.qcow2'>", newTag, 1)
}

func TestPlanUEFIStart(t *testing.T) {
	tests := []struct {
		name        string
		in          string
		version     uint32
		probe       fileProbe
		wantErr     string // substring; "" means no error
		wantMissing string
		want        string // expected XML; "" means unchanged
	}{
		{
			name:    "9.0: qcow2 template is pointed at the .fd, path kept",
			in:      storedDomainLibvirt9,
			version: libvirt9_0,
			probe:   existsIn(codeFd, varsFd, varsQcow2),
			want:    withNvram("<nvram template='" + varsFd + "'>"),
		},
		{
			name:    "existing NVRAM file is reused even when ovmf's VARS templates are gone",
			in:      storedDomainLibvirt9,
			version: libvirt9_0,
			probe:   existsIn(codeFd, nvramFile),
		},
		{
			name:        "missing loader is refused",
			in:          storedDomainLibvirt9,
			version:     libvirt9_0,
			probe:       existsIn(varsFd, nvramFile),
			wantErr:     "missing",
			wantMissing: codeFd,
		},
		{
			name:    "no usable template and no NVRAM file is refused",
			in:      storedDomainLibvirt9,
			version: libvirt9_0,
			probe:   existsIn(codeFd, varsQcow2),
			wantErr: "10.10.0",
		},
		{
			name:    "usable raw template on 9.0 is left alone",
			in:      withNvram("<nvram template='" + varsFd + "'>"),
			version: libvirt9_0,
			probe:   existsIn(codeFd, varsFd),
		},
		{
			name:    "10.10: raw template with a path gets explicit raw formats",
			in:      withNvram("<nvram template='" + varsFd + "'>"),
			version: libvirt10_10,
			probe:   existsIn(codeFd, varsFd),
			want:    withNvram("<nvram template='" + varsFd + "' templateFormat='raw' format='raw'>"),
		},
		{
			name:    "10.10: raw template gone, qcow2 one used with matching NVRAM format",
			in:      withNvram("<nvram template='" + varsFd + "'>"),
			version: libvirt10_10,
			probe:   existsIn(codeFd, varsQcow2),
			want:    withNvram("<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='qcow2'>"),
		},
		{
			name:    "10.10: upgraded from 9.0, qcow2 template without templateFormat gets it",
			in:      storedDomainLibvirt9,
			version: libvirt10_10,
			probe:   existsIn(codeFd, varsFd, varsQcow2),
			want:    withNvram("<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='qcow2'>"),
		},
		{
			name:    "10.10: already explicit and usable is left alone",
			in:      withNvram("<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='qcow2'>"),
			version: libvirt10_10,
			probe:   existsIn(codeFd, varsQcow2),
		},
		{
			name:    "10.10: a format that disagrees with the file is corrected",
			in:      withNvram("<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='raw'>"),
			version: libvirt10_10,
			probe:   existsIn(codeFd, varsQcow2),
			want:    withNvram("<nvram template='" + varsQcow2 + "' templateFormat='qcow2' format='qcow2'>"),
		},
		{
			name:    "9.x: stale format attributes are removed with the rewrite",
			in:      withNvram("<nvram template='" + varsQcow2 + "' format='qcow2'>"),
			version: 9005000,
			probe:   existsIn(codeFd, varsFd, varsQcow2),
			want:    withNvram("<nvram template='" + varsFd + "'>"),
		},
		{
			name:    "custom loader with an unusable template is refused",
			in:      strings.Replace(storedDomainLibvirt9, "/usr/share/OVMF/OVMF_CODE_4M.fd", "/opt/fw/CODE.fd", 1),
			version: libvirt9_0,
			probe:   existsIn("/opt/fw/CODE.fd", codeFd, varsFd, varsQcow2),
			wantErr: "custom loader",
		},
		{
			name:    "custom loader with a usable template is left alone",
			in:      strings.Replace(withNvram("<nvram template='/opt/fw/VARS.fd'>"), "/usr/share/OVMF/OVMF_CODE_4M.fd", "/opt/fw/CODE.fd", 1),
			version: libvirt9_0,
			probe:   existsIn("/opt/fw/CODE.fd", "/opt/fw/VARS.fd"),
		},
		{
			name:    "Secure Boot loader gets the .ms template",
			in:      strings.Replace(withNvram("<nvram template='"+varsMsQcow2+"'>"), codeFd, codeMsFd, 1),
			version: libvirt9_0,
			probe:   existsIn(codeMsFd, varsMsFd, varsMsQcow2),
			want:    strings.Replace(withNvram("<nvram template='"+varsMsFd+"'>"), codeFd, codeMsFd, 1),
		},
		{
			name: "self-closing nvram without a path stays self-closing",
			in: `<domain><os><loader readonly='yes' type='pflash'>` + codeFd + `</loader>` +
				`<nvram template="` + varsQcow2 + `" templateFormat="qcow2"/></os></domain>`,
			version: libvirt9_0,
			probe:   existsIn(codeFd, varsFd, varsQcow2),
			want: `<domain><os><loader readonly='yes' type='pflash'>` + codeFd + `</loader>` +
				`<nvram template='` + varsFd + `'/></os></domain>`,
		},
		{
			name: "NVRAM path given as <source file=...> is honoured",
			in: `<domain><os><loader readonly='yes' type='pflash'>` + codeFd + `</loader>` +
				`<nvram type='file' template='` + varsQcow2 + `'><source file='` + nvramFile + `'/></nvram></os></domain>`,
			version: libvirt9_0,
			probe:   existsIn(codeFd, nvramFile),
		},
		{
			name: "escaped paths are decoded before checking them",
			in: `<domain><os><loader readonly='yes' type='pflash'>/fw/a&amp;b/CODE.fd</loader>` +
				`<nvram template='/fw/a&amp;b/VARS.fd'>/nv/x&amp;y_VARS.fd</nvram></os></domain>`,
			version: libvirt9_0,
			probe:   existsIn("/fw/a&b/CODE.fd", "/fw/a&b/VARS.fd"),
		},
		{
			name: "network-backed NVRAM is left to libvirt",
			in: `<domain><os><loader readonly='yes' type='pflash'>` + codeFd + `</loader>` +
				`<nvram type='network' template='` + varsQcow2 + `'><source protocol='iscsi' name='x'/></nvram></os></domain>`,
			version: libvirt9_0,
			probe:   existsIn(codeFd, varsFd, varsQcow2),
		},
		{
			name:    "BIOS domain is untouched",
			in:      "<domain><os><type>hvm</type><boot dev='hd'/></os></domain>",
			version: libvirt9_0,
			probe:   existsIn(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed, err := planUEFIStart(tt.in, tt.version, tt.probe)
			if tt.wantErr != "" {
				vmErr := requireUEFIUnavailable(t, err)
				if !strings.Contains(vmErr.Message, tt.wantErr) || !strings.Contains(vmErr.Message, tt.wantMissing) {
					t.Fatalf("message %q should mention %q and %q", vmErr.Message, tt.wantErr, tt.wantMissing)
				}
				if changed || got != tt.in {
					t.Fatal("a refused start must not change the XML")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := tt.want
			if want == "" {
				want = tt.in
			}
			if changed != (tt.want != "") || got != want {
				t.Fatalf("changed=%v\ngot:\n%s\nwant:\n%s", changed, got, want)
			}
			if err := xml.Unmarshal([]byte(got), new(struct{})); err != nil {
				t.Fatalf("result is not well-formed XML: %v", err)
			}
		})
	}
}

func TestExistingUEFIFirmwareXML(t *testing.T) {
	got, err := existingUEFIFirmwareXML(storedDomainLibvirt9)
	if err != nil {
		t.Fatal(err)
	}
	want := "<loader readonly='yes' type='pflash'>/usr/share/OVMF/OVMF_CODE_4M.fd</loader>\n    " +
		"<nvram template='/usr/share/OVMF/OVMF_VARS_4M.qcow2'>" + nvramFile + "</nvram>"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	bios, err := existingUEFIFirmwareXML("<domain><os><type>hvm</type></os></domain>")
	if err != nil || bios != "" {
		t.Fatalf("BIOS domain: got %q, %v", bios, err)
	}
}

// Regenerating an existing UEFI VM (a settings change, or the automatic
// switch to disk boot after install) keeps its own loader and NVRAM.
func TestGenerateDomainXMLKeepsExistingFirmware(t *testing.T) {
	existing, err := existingUEFIFirmwareXML(storedDomainLibvirt9)
	if err != nil {
		t.Fatal(err)
	}
	vm := &model.VM{
		Name: "omarchy-450-test", UUID: "36fac1c9-0000-0000-0000-000000000000",
		VCPU: 4, Memory: 8192, Disk: 64, DiskPath: "/tmp/disk.qcow2",
		OSType: "Linux", Firmware: "uefi", NetworkMode: model.NetworkModeNAT, BootFromDisk: true,
	}
	got, err := generateDomainXML(vm, existing)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, existing) {
		t.Fatalf("regenerated XML lost the existing firmware:\n%s", got)
	}
	fw, err := parseDomainFirmware(got)
	if err != nil {
		t.Fatal(err)
	}
	if fw.loaderPath != codeFd || fw.nvramPath != nvramFile {
		t.Fatalf("parsed loader=%q nvram=%q", fw.loaderPath, fw.nvramPath)
	}
}

// TestProbeFileOnDisk exercises the real file checks.
func TestProbeFileOnDisk(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	if ok, _ := probeFile(filepath.Join(dir, "absent")); ok {
		t.Error("absent file reported as present")
	}
	if ok, _ := probeFile(write("empty.fd", nil)); ok {
		t.Error("empty file reported as usable")
	}
	if ok, format := probeFile(write("vars.fd", []byte("\x00\x00\x00\x00raw"))); !ok || format != NvramTemplateRaw {
		t.Errorf("raw file: got %v %q", ok, format)
	}
	if ok, format := probeFile(write("vars.qcow2", []byte("QFI\xfb\x00\x00\x00\x03"))); !ok || format != NvramTemplateQcow2 {
		t.Errorf("qcow2 file: got %v %q", ok, format)
	}
	if ok, format := probeFile(write("named.qcow2", []byte("not qcow2"))); !ok || format != NvramTemplateRaw {
		t.Errorf("a .qcow2 name with raw content: got %v %q", ok, format)
	}
	sub := filepath.Join(dir, "dir.fd")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if ok, _ := probeFile(sub); ok {
		t.Error("directory reported as a file")
	}

	old := ovmfDir
	ovmfDir = dir
	t.Cleanup(func() { ovmfDir = old })
	write("OVMF_CODE_4M.fd", []byte("code"))
	write("OVMF_VARS_4M.fd", []byte("vars"))
	fw, _, err := resolveUEFIFirmware(false, libvirt9_0, probeFile)
	if err != nil || fw.NvramTemplate != filepath.Join(dir, "OVMF_VARS_4M.fd") {
		t.Fatalf("got %+v, %v", fw, err)
	}
}
