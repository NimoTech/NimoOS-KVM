package libvirt

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NimoTech/NimoOS-KVM/common"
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

func existsIn(files ...string) func(string) bool {
	set := make(map[string]bool, len(files))
	for _, f := range files {
		set[f] = true
	}
	return func(p string) bool { return set[p] }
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
		files        []string
		wantErr      bool
		wantLoader   string
		wantTemplate string
		wantFormat   string
	}{
		{
			name:    "firmware missing (ovmf not installed, as on 118)",
			version: libvirt9_0,
			wantErr: true,
		},
		{
			name:    "firmware missing on new libvirt",
			version: libvirt11_0,
			wantErr: true,
		},
		{
			name:    "VARS template present but CODE missing",
			version: libvirt9_0,
			files:   []string{varsFd, varsQcow2},
			wantErr: true,
		},
		{
			name:         "only .fd, libvirt 9.0",
			version:      libvirt9_0,
			files:        []string{codeFd, varsFd},
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "only .fd, libvirt 10.10",
			version:      libvirt10_10,
			files:        []string{codeFd, varsFd},
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 9.0 falls back to .fd",
			version:      libvirt9_0,
			files:        []string{codeFd, varsFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 10.9 falls back to .fd",
			version:      libvirt10_9,
			files:        []string{codeFd, varsFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "qcow2 template present, libvirt 10.10 uses qcow2",
			version:      libvirt10_10,
			files:        []string{codeFd, varsFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:         "qcow2 template present, libvirt 11.0 uses qcow2",
			version:      libvirt11_0,
			files:        []string{codeFd, varsFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:         "only qcow2 template, libvirt 10.10 uses it",
			version:      libvirt10_10,
			files:        []string{codeFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:    "only qcow2 template, libvirt 9.0 cannot use it",
			version: libvirt9_0,
			files:   []string{codeFd, varsQcow2},
			wantErr: true,
		},
		{
			name:         "unknown libvirt version takes the raw path",
			version:      0,
			files:        []string{codeFd, varsFd, varsQcow2},
			wantLoader:   codeFd,
			wantTemplate: varsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "Windows uses the Secure Boot (.ms) pair",
			secureBoot:   true,
			version:      libvirt9_0,
			files:        []string{codeFd, varsFd, codeMsFd, varsMsFd, varsMsQcow2},
			wantLoader:   codeMsFd,
			wantTemplate: varsMsFd,
			wantFormat:   NvramTemplateRaw,
		},
		{
			name:         "Windows on libvirt 10.10 uses the .ms qcow2 template",
			secureBoot:   true,
			version:      libvirt10_10,
			files:        []string{codeMsFd, varsMsFd, varsMsQcow2},
			wantLoader:   codeMsFd,
			wantTemplate: varsMsQcow2,
			wantFormat:   NvramTemplateQcow2,
		},
		{
			name:       "Windows without the .ms files is unavailable even if the plain pair exists",
			secureBoot: true,
			version:    libvirt9_0,
			files:      []string{codeFd, varsFd},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fw, err := resolveUEFIFirmware(tt.secureBoot, tt.version, existsIn(tt.files...))
			if tt.wantErr {
				requireUEFIUnavailable(t, err)
				if fw != nil {
					t.Fatalf("expected no firmware, got %+v", fw)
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
	_, err := resolveUEFIFirmware(false, libvirt9_0, existsIn())
	vmErr := requireUEFIUnavailable(t, err)
	for _, want := range []string{"ovmf", "BIOS", codeFd, varsFd} {
		if !strings.Contains(vmErr.Message, want) {
			t.Errorf("message %q should mention %q", vmErr.Message, want)
		}
	}

	_, err = resolveUEFIFirmware(false, libvirt9_0, existsIn(codeFd, varsQcow2))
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
		if len(s.MissingFiles) != 2 || s.MissingFiles[0] != codeFd || s.MissingFiles[1] != varsFd {
			t.Fatalf("unexpected missing files %v", s.MissingFiles)
		}
		if s.LibvirtVersion != "9.0.0" {
			t.Fatalf("unexpected libvirt version %q", s.LibvirtVersion)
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

func TestBuildUEFIOSSection(t *testing.T) {
	bootOrder := "<boot dev='cdrom'/>"

	raw := buildUEFIOSSection("q35", &UEFIFirmware{Loader: codeFd, NvramTemplate: varsFd, TemplateFormat: NvramTemplateRaw}, bootOrder)
	for _, want := range []string{
		"<loader readonly='yes' type='pflash'>" + codeFd + "</loader>",
		"<nvram template='" + varsFd + "'/>",
		bootOrder,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("raw os section missing %q:\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "templateFormat") {
		t.Errorf("raw os section must not use templateFormat (libvirt < 10.10 drops it):\n%s", raw)
	}

	qcow2 := buildUEFIOSSection("q35", &UEFIFirmware{Loader: codeFd, NvramTemplate: varsQcow2, TemplateFormat: NvramTemplateQcow2}, bootOrder)
	if !strings.Contains(qcow2, "<nvram template='"+varsQcow2+"' templateFormat='qcow2'/>") {
		t.Errorf("qcow2 os section missing templateFormat:\n%s", qcow2)
	}
}

// The <os> block of omarchy-450-test as libvirt 9.0 stored it on 118
// (virsh dumpxml --inactive): templateFormat was dropped on define.
const storedDomainLibvirt9 = `<domain type='kvm'>
  <name>omarchy-450-test</name>
  <os>
    <type arch='x86_64' machine='pc-q35-7.2'>hvm</type>
    <loader readonly='yes' type='pflash'>/usr/share/OVMF/OVMF_CODE_4M.fd</loader>
    <nvram template='/usr/share/OVMF/OVMF_VARS_4M.qcow2'>/var/lib/libvirt/qemu/nvram/omarchy-450-test_VARS.fd</nvram>
    <boot dev='cdrom'/>
  </os>
</domain>`

const nvramFile = "/var/lib/libvirt/qemu/nvram/omarchy-450-test_VARS.fd"

func TestRewriteNvramTemplate(t *testing.T) {
	rawFw := &UEFIFirmware{Loader: codeFd, NvramTemplate: varsFd, TemplateFormat: NvramTemplateRaw}
	qcow2Fw := &UEFIFirmware{Loader: codeFd, NvramTemplate: varsQcow2, TemplateFormat: NvramTemplateQcow2}

	t.Run("qcow2 template on libvirt 9.0 is pointed at the .fd", func(t *testing.T) {
		got, changed := rewriteNvramTemplate(storedDomainLibvirt9, rawFw, libvirt9_0, existsIn(codeFd, varsFd, varsQcow2))
		if !changed {
			t.Fatal("expected the template to be rewritten")
		}
		want := "<nvram template='" + varsFd + "'>" + nvramFile + "</nvram>"
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in:\n%s", want, got)
		}
		if strings.Count(got, "<nvram") != 1 || strings.Contains(got, ".qcow2") {
			t.Fatalf("unexpected result:\n%s", got)
		}
	})

	t.Run("missing template file is replaced", func(t *testing.T) {
		got, changed := rewriteNvramTemplate(storedDomainLibvirt9, rawFw, libvirt10_10, existsIn(codeFd, varsFd))
		if !changed || !strings.Contains(got, "template='"+varsFd+"'") {
			t.Fatalf("expected rewrite to .fd, changed=%v:\n%s", changed, got)
		}
	})

	t.Run("existing NVRAM file is left alone", func(t *testing.T) {
		got, changed := rewriteNvramTemplate(storedDomainLibvirt9, rawFw, libvirt9_0, existsIn(codeFd, varsFd, varsQcow2, nvramFile))
		if changed || got != storedDomainLibvirt9 {
			t.Fatalf("expected no change, got:\n%s", got)
		}
	})

	t.Run("usable qcow2 template on libvirt 10.10 is left alone", func(t *testing.T) {
		in := strings.Replace(storedDomainLibvirt9, "OVMF_VARS_4M.qcow2'", "OVMF_VARS_4M.qcow2' templateFormat='qcow2' format='qcow2'", 1)
		got, changed := rewriteNvramTemplate(in, qcow2Fw, libvirt10_10, existsIn(codeFd, varsFd, varsQcow2))
		if changed || got != in {
			t.Fatalf("expected no change, got:\n%s", got)
		}
	})

	t.Run("usable raw template is left alone", func(t *testing.T) {
		in := strings.Replace(storedDomainLibvirt9, varsQcow2, varsFd, 1)
		got, changed := rewriteNvramTemplate(in, rawFw, libvirt9_0, existsIn(codeFd, varsFd))
		if changed || got != in {
			t.Fatalf("expected no change, got:\n%s", got)
		}
	})

	t.Run("templateFormat and format are dropped when falling back to raw", func(t *testing.T) {
		in := `<os><nvram template="/usr/share/OVMF/OVMF_VARS_4M.qcow2" templateFormat="qcow2" format="qcow2"/></os>`
		got, changed := rewriteNvramTemplate(in, rawFw, libvirt10_10, existsIn(codeFd, varsFd))
		want := `<os><nvram template='` + varsFd + `'/></os>`
		if !changed || got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("missing raw template is replaced by a usable qcow2 one", func(t *testing.T) {
		in := `<os><nvram template='/usr/share/OVMF/OVMF_VARS_4M.fd'/></os>`
		got, changed := rewriteNvramTemplate(in, qcow2Fw, libvirt10_10, existsIn(codeFd, varsQcow2))
		want := `<os><nvram template='` + varsQcow2 + `' templateFormat='qcow2'/></os>`
		if !changed || got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("BIOS domain without nvram is untouched", func(t *testing.T) {
		in := "<domain><os><type>hvm</type><boot dev='hd'/></os></domain>"
		got, changed := rewriteNvramTemplate(in, rawFw, libvirt9_0, existsIn())
		if changed || got != in {
			t.Fatalf("expected no change, got %q", got)
		}
	})

	t.Run("nvram without template is untouched", func(t *testing.T) {
		in := "<os><nvram>/var/lib/libvirt/qemu/nvram/x_VARS.fd</nvram></os>"
		got, changed := rewriteNvramTemplate(in, rawFw, libvirt9_0, existsIn())
		if changed || got != in {
			t.Fatalf("expected no change, got %q", got)
		}
	})
}

// TestResolveUEFIFirmwareOnDisk exercises the real file checks against a
// temporary OVMF directory.
func TestResolveUEFIFirmwareOnDisk(t *testing.T) {
	dir := t.TempDir()
	old := ovmfDir
	ovmfDir = dir
	t.Cleanup(func() { ovmfDir = old })

	touch := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := resolveUEFIFirmware(false, libvirt9_0, fileExists); err == nil {
		t.Fatal("expected an error with an empty OVMF directory")
	}

	touch("OVMF_CODE_4M.fd")
	touch("OVMF_VARS_4M.fd")
	fw, err := resolveUEFIFirmware(false, libvirt9_0, fileExists)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fw.NvramTemplate != filepath.Join(dir, "OVMF_VARS_4M.fd") || fw.TemplateFormat != NvramTemplateRaw {
		t.Fatalf("unexpected firmware %+v", fw)
	}

	// A directory with the template's name is not a usable template.
	if err := os.Mkdir(filepath.Join(dir, "OVMF_VARS_4M.qcow2"), 0o755); err != nil {
		t.Fatal(err)
	}
	fw, err = resolveUEFIFirmware(false, libvirt10_10, fileExists)
	if err != nil || fw.TemplateFormat != NvramTemplateRaw {
		t.Fatalf("expected raw fallback, got %+v, %v", fw, err)
	}
}
