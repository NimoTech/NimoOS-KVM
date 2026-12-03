package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
)

func TestMain(m *testing.M) {
	logger.LogInitConsoleOnly()
	os.Exit(m.Run())
}

var errNoUEFI = common.NewVMError(common.ErrCodeUEFIFirmwareUnavailable, "no ovmf", nil)

func noRollback() (string, error) { return "", nil }

// installHooks replaces every libvirt operation for one test; operations h
// leaves nil fail the test if called.
func installHooks(t *testing.T, h TestHooks) {
	t.Helper()
	fail := func(name string) func(string) error {
		return func(string) error { t.Errorf("%s should not be called", name); return nil }
	}
	if h.CheckUEFIFirmware == nil {
		h.CheckUEFIFirmware = fail("CheckUEFIFirmware")
	}
	if h.PrepareDomainForStart == nil {
		h.PrepareDomainForStart = fail("PrepareDomainForStart")
	}
	if h.StartDomainByUUID == nil {
		h.StartDomainByUUID = fail("StartDomainByUUID")
	}
	if h.EjectCDROM == nil {
		h.EjectCDROM = fail("EjectCDROM")
	}
	if h.ReconfigureDomain == nil {
		h.ReconfigureDomain = func(*model.VM) (func() (string, error), error) {
			t.Error("ReconfigureDomain should not be called")
			return noRollback, nil
		}
	}
	t.Cleanup(SetTestHooks(h))
}

func useTempStorage(t *testing.T) string {
	t.Helper()
	old := config.StoragePath
	dir := t.TempDir()
	config.StoragePath = dir
	t.Cleanup(func() { config.StoragePath = old })
	storage.EnsureStorageDir()
	return dir
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var vmErr *common.VMError
	if !errors.As(err, &vmErr) || vmErr.Code != code {
		t.Fatalf("expected error code %s, got %v", code, err)
	}
}

var stoppedBIOS = model.VM{ID: "vm1", UUID: "uuid-1", Name: "old", VCPU: 2, Memory: 2048, OSType: "Linux", Firmware: "bios", State: "stopped"}
var stoppedUEFI = model.VM{ID: "vm1", UUID: "uuid-1", Name: "old", VCPU: 2, Memory: 2048, OSType: "Linux", Firmware: "uefi", State: "stopped"}

func savedVMs(t *testing.T) []model.VM {
	t.Helper()
	vms, err := storage.LoadVMs()
	if err != nil {
		t.Fatal(err)
	}
	return vms
}

func TestCreateVMRefusesUEFIBeforeCreatingAnything(t *testing.T) {
	dir := useTempStorage(t)
	iso := filepath.Join(dir, "x.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	var checkedOS string
	installHooks(t, TestHooks{CheckUEFIFirmware: func(osType string) error { checkedOS = osType; return errNoUEFI }})

	s := NewVMServiceForTest()
	_, err := s.CreateVM(&model.VM{Name: "n", VCPU: 1, Memory: 512, Disk: 8, ISO: iso, Firmware: "uefi"})
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if checkedOS != "Linux" {
		t.Fatalf("checked OS %q, want the defaulted Linux", checkedOS)
	}
	if len(s.vms) != 0 {
		t.Fatal("no VM should be recorded")
	}
	if _, err := os.Stat(filepath.Join(dir, ".vms")); !os.IsNotExist(err) {
		t.Fatal("no disk directory should be created")
	}
}

func TestUpdateVMRefusedSwitchToUEFILeavesVMUnchanged(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{CheckUEFIFirmware: func(string) error { return errNoUEFI }})
	s := NewVMServiceForTest(stoppedBIOS)

	_, err := s.UpdateVM("vm1", &model.VM{Name: "new", Firmware: "uefi", VCPU: 4})
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if got := *s.vms["vm1"]; got != stoppedBIOS {
		t.Fatalf("VM changed after a refused update: %+v", got)
	}
}

func TestUpdateVMRejectsSlashInNameBeforeTouchingLibvirt(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{})
	s := NewVMServiceForTest(stoppedBIOS)

	_, err := s.UpdateVM("vm1", &model.VM{Name: "a/b", Firmware: "uefi"})
	requireCode(t, err, "INVALID_VM_NAME")
	if got := *s.vms["vm1"]; got != stoppedBIOS {
		t.Fatalf("VM changed: %+v", got)
	}
}

func TestUpdateVMOfUEFIVMDoesNotRecheckHostFirmware(t *testing.T) {
	useTempStorage(t)
	var reconfigured model.VM
	installHooks(t, TestHooks{ReconfigureDomain: func(vm *model.VM) (func() (string, error), error) {
		reconfigured = *vm
		return noRollback, nil
	}}) // CheckUEFIFirmware fails the test if called
	s := NewVMServiceForTest(stoppedUEFI)

	got, err := s.UpdateVM("vm1", &model.VM{Name: "new", VCPU: 4})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new" || got.VCPU != 4 || got.Firmware != "uefi" {
		t.Fatalf("unexpected result %+v", got)
	}
	if reconfigured.Name != "new" || reconfigured.VCPU != 4 {
		t.Fatalf("domain was not reconfigured with the new settings: %+v", reconfigured)
	}
	if s.vms["vm1"].Name != "new" {
		t.Fatal("update not committed")
	}
	if saved := savedVMs(t); len(saved) != 1 || saved[0].Name != "new" {
		t.Fatalf("update not persisted: %+v", saved)
	}
}

func TestUpdateVMSwitchToUEFIChecksThenCommits(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{
		CheckUEFIFirmware: func(string) error { return nil },
		ReconfigureDomain: func(*model.VM) (func() (string, error), error) { return noRollback, nil },
	})
	s := NewVMServiceForTest(stoppedBIOS)

	if _, err := s.UpdateVM("vm1", &model.VM{Firmware: "uefi"}); err != nil {
		t.Fatal(err)
	}
	if s.vms["vm1"].Firmware != "uefi" || savedVMs(t)[0].Firmware != "uefi" {
		t.Fatal("switch to UEFI not committed")
	}
}

func TestUpdateVMReconfigureFailureLeavesVMUnchanged(t *testing.T) {
	t.Run("UEFI error keeps its code", func(t *testing.T) {
		useTempStorage(t)
		installHooks(t, TestHooks{
			CheckUEFIFirmware: func(string) error { return nil },
			ReconfigureDomain: func(*model.VM) (func() (string, error), error) { return nil, errNoUEFI },
		})
		s := NewVMServiceForTest(stoppedBIOS)
		_, err := s.UpdateVM("vm1", &model.VM{Name: "new", Firmware: "uefi"})
		requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
		if got := *s.vms["vm1"]; got != stoppedBIOS {
			t.Fatalf("VM changed after a failed update: %+v", got)
		}
	})

	t.Run("other errors stay generic", func(t *testing.T) {
		useTempStorage(t)
		installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) { return nil, errors.New("libvirt down") }})
		s := NewVMServiceForTest(stoppedBIOS)
		_, err := s.UpdateVM("vm1", &model.VM{Name: "new"})
		if err == nil || err.Error() != "Failed to update domain configuration" {
			t.Fatalf("unexpected error %v", err)
		}
		if got := *s.vms["vm1"]; got != stoppedBIOS {
			t.Fatalf("VM changed after a failed update: %+v", got)
		}
	})
}

// The domain got the new settings but kept its old name, and could not be
// restored: the model follows the domain.
func TestUpdateVMPartialReconfigureFollowsTheDomain(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{
		CheckUEFIFirmware: func(string) error { return nil },
		ReconfigureDomain: func(*model.VM) (func() (string, error), error) {
			return nil, &libvirt.PartialReconfigureError{Name: "old", Err: errors.New("rename failed")}
		},
	})
	s := NewVMServiceForTest(stoppedBIOS)

	_, err := s.UpdateVM("vm1", &model.VM{Name: "new", Firmware: "uefi", VCPU: 4})
	if err == nil || !strings.Contains(err.Error(), "rename failed") {
		t.Fatalf("unexpected error %v", err)
	}
	got := *s.vms["vm1"]
	if got.Name != "old" || got.Firmware != "uefi" || got.VCPU != 4 {
		t.Fatalf("model should match the domain (new settings, old name), got %+v", got)
	}
	if saved := savedVMs(t); len(saved) != 1 || saved[0].Firmware != "uefi" || saved[0].Name != "old" {
		t.Fatalf("not persisted: %+v", saved)
	}
}

func TestUpdateVMSaveFailureRollsBackTheDomain(t *testing.T) {
	dir := useTempStorage(t)
	rolledBack := false
	installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) {
		// Make the save fail: replace the storage directory with a file.
		storageDir := filepath.Join(dir, ".storage")
		if err := os.RemoveAll(storageDir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(storageDir, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return func() (string, error) { rolledBack = true; return "old", nil }, nil
	}})
	s := NewVMServiceForTest(stoppedBIOS)

	_, err := s.UpdateVM("vm1", &model.VM{Name: "new"})
	if err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("unexpected error %v", err)
	}
	if !rolledBack {
		t.Fatal("domain not rolled back")
	}
	if got := *s.vms["vm1"]; got != stoppedBIOS {
		t.Fatalf("model not restored: %+v", got)
	}
}

func TestStartVMRefusesUEFIWithoutFirmware(t *testing.T) {
	useTempStorage(t)
	var preparedUUID string
	installHooks(t, TestHooks{PrepareDomainForStart: func(uuid string) error { preparedUUID = uuid; return errNoUEFI }})
	s := NewVMServiceForTest(stoppedUEFI)

	err := s.StartVM("vm1")
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if preparedUUID != "uuid-1" {
		t.Fatalf("prepared %q", preparedUUID)
	}
	if s.vms["vm1"].State != "stopped" {
		t.Fatal("state should stay stopped")
	}
}

// The check goes by the domain, so a model that says BIOS is no reason to
// skip it.
func TestStartVMChecksTheDomainWhateverTheModelSays(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{PrepareDomainForStart: func(string) error { return errNoUEFI }})
	s := NewVMServiceForTest(stoppedBIOS)
	requireCode(t, s.StartVM("vm1"), common.ErrCodeUEFIFirmwareUnavailable)
}

func TestRestartVMChecksBeforeStopping(t *testing.T) {
	running := stoppedUEFI
	running.State = "running"

	t.Run("UEFI unavailable keeps its code", func(t *testing.T) {
		useTempStorage(t)
		installHooks(t, TestHooks{PrepareDomainForStart: func(string) error { return errNoUEFI }})
		s := NewVMServiceForTest(running)
		requireCode(t, s.RestartVM("vm1"), common.ErrCodeUEFIFirmwareUnavailable)
		if s.vms["vm1"].State != "running" {
			t.Fatal("VM must not be stopped")
		}
	})

	t.Run("any other check failure also stops the restart", func(t *testing.T) {
		useTempStorage(t)
		installHooks(t, TestHooks{PrepareDomainForStart: func(string) error { return errors.New("access denied reading domain XML") }})
		s := NewVMServiceForTest(running)
		if err := s.RestartVM("vm1"); err == nil || !strings.Contains(err.Error(), "access denied") {
			t.Fatalf("unexpected error %v", err)
		}
		if s.vms["vm1"].State != "running" {
			t.Fatal("VM must not be stopped")
		}
	})
}

func TestUpdateVMSaveFailureWithFailedRollbackFollowsTheDomain(t *testing.T) {
	dir := useTempStorage(t)
	installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) {
		storageDir := filepath.Join(dir, ".storage")
		if err := os.RemoveAll(storageDir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(storageDir, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		// Renamed back to "old", but the old definition could not be restored.
		return func() (string, error) { return "old", errors.New("define failed") }, nil
	}})
	s := NewVMServiceForTest(stoppedBIOS)

	if _, err := s.UpdateVM("vm1", &model.VM{Name: "new", VCPU: 4}); err == nil {
		t.Fatal("expected an error")
	}
	got := *s.vms["vm1"]
	if got.Name != "old" || got.VCPU != 4 {
		t.Fatalf("model should be old name + new settings, like the domain; got %+v", got)
	}
}

var installedFromCD = model.VM{ID: "vm1", UUID: "uuid-1", Name: "vm", OSType: "Linux", Firmware: "uefi",
	State: "stopped", ISO: "/isos/x.iso", BootFromDisk: false}

func TestSwitchToDiskBoot(t *testing.T) {
	t.Run("commits only after libvirt accepted it", func(t *testing.T) {
		var reconfigured model.VM
		installHooks(t, TestHooks{ReconfigureDomain: func(vm *model.VM) (func() (string, error), error) {
			reconfigured = *vm
			return noRollback, nil
		}})
		s := NewVMServiceForTest(installedFromCD)
		switched, err := s.switchToDiskBoot("vm1", "/isos/x.iso", 0)
		if err != nil || !switched {
			t.Fatalf("switched=%v err=%v", switched, err)
		}
		if !reconfigured.BootFromDisk || reconfigured.ISO != "" {
			t.Fatalf("domain not reconfigured for disk boot: %+v", reconfigured)
		}
		if got := s.vms["vm1"]; !got.BootFromDisk || got.ISO != "" {
			t.Fatalf("model not switched: %+v", got)
		}
	})

	t.Run("failure keeps the ISO so the next shutdown retries", func(t *testing.T) {
		installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) {
			return nil, errors.New("define failed")
		}})
		s := NewVMServiceForTest(installedFromCD)
		if _, err := s.switchToDiskBoot("vm1", "/isos/x.iso", 0); err == nil {
			t.Fatal("expected an error")
		}
		if got := *s.vms["vm1"]; got != installedFromCD {
			t.Fatalf("model changed: %+v", got)
		}
	})

	t.Run("an ISO changed meanwhile is not ejected by the stale event", func(t *testing.T) {
		installHooks(t, TestHooks{}) // ReconfigureDomain fails the test if called
		changed := installedFromCD
		changed.ISO = "/isos/other.iso"
		s := NewVMServiceForTest(changed)
		switched, err := s.switchToDiskBoot("vm1", "/isos/x.iso", 0)
		if err != nil || switched {
			t.Fatalf("switched=%v err=%v", switched, err)
		}
		if got := *s.vms["vm1"]; got != changed {
			t.Fatalf("model changed: %+v", got)
		}
	})

	t.Run("the same ISO put back in meanwhile is not ejected", func(t *testing.T) {
		installHooks(t, TestHooks{}) // ReconfigureDomain fails the test if called
		s := NewVMServiceForTest(installedFromCD)
		observedRev := s.mediaRev["vm1"]
		// PUT boot-from-disk, then PUT the same ISO again: two media changes.
		s.bumpMediaRev("vm1")
		s.bumpMediaRev("vm1")
		switched, err := s.switchToDiskBoot("vm1", "/isos/x.iso", observedRev)
		if err != nil || switched {
			t.Fatalf("switched=%v err=%v", switched, err)
		}
		if got := *s.vms["vm1"]; got != installedFromCD {
			t.Fatalf("model changed: %+v", got)
		}
	})

	t.Run("a VM started meanwhile is left for its next shutdown", func(t *testing.T) {
		installHooks(t, TestHooks{}) // ReconfigureDomain fails the test if called
		running := installedFromCD
		running.State = "running"
		s := NewVMServiceForTest(running)
		switched, err := s.switchToDiskBoot("vm1", "/isos/x.iso", 0)
		if err != nil || switched {
			t.Fatalf("switched=%v err=%v", switched, err)
		}
		if got := *s.vms["vm1"]; got.ISO == "" || got.BootFromDisk {
			t.Fatalf("model changed: %+v", got)
		}
	})
}

// The restart pre-fix redefines the domain; it must run under s.mu like
// UpdateVM and switchToDiskBoot, so it cannot overwrite what they just did.
func TestRestartPrepareRunsUnderTheServiceLock(t *testing.T) {
	useTempStorage(t)
	running := stoppedUEFI
	running.State = "running"
	var s *VMService
	installHooks(t, TestHooks{PrepareDomainForStart: func(string) error {
		if s.mu.TryLock() {
			s.mu.Unlock()
			t.Error("PrepareDomainForStart ran without s.mu")
		}
		return errNoUEFI
	}})
	s = NewVMServiceForTest(running)
	requireCode(t, s.RestartVM("vm1"), common.ErrCodeUEFIFirmwareUnavailable)
}

func TestUpdateVMCountsMediaChanges(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) { return noRollback, nil }})
	s := NewVMServiceForTest(installedFromCD)

	if _, err := s.UpdateVM("vm1", &model.VM{VCPU: 4}); err != nil {
		t.Fatal(err)
	}
	if s.mediaRev["vm1"] != 0 {
		t.Fatal("a vCPU change is not a media change")
	}
	if _, err := s.UpdateVM("vm1", &model.VM{ISO: "/isos/x.iso"}); err != nil {
		t.Fatal(err)
	}
	if s.mediaRev["vm1"] != 0 {
		t.Fatal("setting the same ISO changes nothing")
	}
	if _, err := s.UpdateVM("vm1", &model.VM{BootFromDisk: true}); err != nil {
		t.Fatal(err)
	}
	if s.mediaRev["vm1"] != 1 {
		t.Fatalf("media change not counted: %d", s.mediaRev["vm1"])
	}
}

func TestSetBootFromDisk(t *testing.T) {
	t.Run("commits under the lock after libvirt accepted it", func(t *testing.T) {
		useTempStorage(t)
		var s *VMService
		installHooks(t, TestHooks{UpdateDomainBootOrder: func(uuid string, disk bool) error {
			if s.mu.TryLock() {
				s.mu.Unlock()
				t.Error("UpdateDomainBootOrder ran without s.mu")
			}
			if s.vms["vm1"].BootFromDisk {
				t.Error("model changed before libvirt accepted the new order")
			}
			return nil
		}})
		s = NewVMServiceForTest(stoppedUEFI)
		if err := s.SetBootFromDisk("vm1", false); err != nil {
			t.Fatal(err)
		}
		if s.mediaRev["vm1"] != 0 {
			t.Fatal("unchanged boot order counted as a change")
		}
	})

	t.Run("failure leaves the model alone", func(t *testing.T) {
		useTempStorage(t)
		installHooks(t, TestHooks{UpdateDomainBootOrder: func(string, bool) error { return errors.New("define failed") }})
		s := NewVMServiceForTest(installedFromCD)
		if err := s.SetBootFromDisk("vm1", true); err == nil {
			t.Fatal("expected an error")
		}
		if got := *s.vms["vm1"]; got != installedFromCD || s.mediaRev["vm1"] != 0 {
			t.Fatalf("model changed: %+v rev=%d", got, s.mediaRev["vm1"])
		}
	})
}

func TestRestartOfStoppedVMChangesNothing(t *testing.T) {
	useTempStorage(t)
	installHooks(t, TestHooks{}) // PrepareDomainForStart fails the test if called
	s := NewVMServiceForTest(stoppedUEFI)
	if err := s.RestartVM("vm1"); err == nil {
		t.Fatal("expected an error")
	}
}

// The real request sequence behind a stale shutdown event: PUT boot from
// disk (clears the ISO), then PUT the same ISO back.
func TestStaleShutdownAfterSameISORemountedThroughUpdates(t *testing.T) {
	useTempStorage(t)
	reconfigures := 0
	installHooks(t, TestHooks{ReconfigureDomain: func(*model.VM) (func() (string, error), error) {
		reconfigures++
		return noRollback, nil
	}})
	s := NewVMServiceForTest(installedFromCD)
	observedRev := s.mediaRev["vm1"] // what the STOPPED handler saw

	if _, err := s.UpdateVM("vm1", &model.VM{BootFromDisk: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateVM("vm1", &model.VM{ISO: "/isos/x.iso"}); err != nil {
		t.Fatal(err)
	}
	if got := s.vms["vm1"]; got.ISO != "/isos/x.iso" || got.BootFromDisk {
		t.Fatalf("setup: %+v", got)
	}
	switched, err := s.switchToDiskBoot("vm1", "/isos/x.iso", observedRev)
	if err != nil || switched || reconfigures != 2 {
		t.Fatalf("switched=%v err=%v reconfigures=%d", switched, err, reconfigures)
	}
	if s.vms["vm1"].ISO != "/isos/x.iso" {
		t.Fatal("re-mounted ISO was ejected")
	}
}

func TestSetBootFromDiskCountsAChange(t *testing.T) {
	useTempStorage(t)
	ejected := make(chan string, 1)
	installHooks(t, TestHooks{
		UpdateDomainBootOrder: func(string, bool) error { return nil },
		EjectCDROM:            func(uuid string) error { ejected <- uuid; return nil },
	})
	s := NewVMServiceForTest(installedFromCD)
	if err := s.SetBootFromDisk("vm1", true); err != nil {
		t.Fatal(err)
	}
	if !s.vms["vm1"].BootFromDisk || s.mediaRev["vm1"] != 1 {
		t.Fatalf("model %+v rev %d", s.vms["vm1"], s.mediaRev["vm1"])
	}
	if uuid := <-ejected; uuid != "uuid-1" {
		t.Fatalf("ejected %q", uuid)
	}
}
