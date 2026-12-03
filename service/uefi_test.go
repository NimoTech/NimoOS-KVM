package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
)

func TestMain(m *testing.M) {
	logger.LogInitConsoleOnly()
	os.Exit(m.Run())
}

var errNoUEFI = common.NewVMError(common.ErrCodeUEFIFirmwareUnavailable, "no ovmf", nil)

// stubs replaces the libvirt seams for one test. Unset hooks fail the test
// if called.
type stubs struct {
	check      func(osType string) error
	startable  func(uuid string) error
	prepare    func(uuid string) error
	reconfig   func(vm *model.VM) error
	start      func(uuid string) error
	reconfigVM *model.VM
}

func installStubs(t *testing.T, s *stubs) {
	t.Helper()
	saved := []interface{}{checkUEFIFirmware, checkUEFIDomainStartable, prepareUEFIDomainForStart, reconfigureDomain, startDomainByUUID}
	t.Cleanup(func() {
		checkUEFIFirmware = saved[0].(func(string) error)
		checkUEFIDomainStartable = saved[1].(func(string) error)
		prepareUEFIDomainForStart = saved[2].(func(string) error)
		reconfigureDomain = saved[3].(func(*model.VM) error)
		startDomainByUUID = saved[4].(func(string) error)
	})
	unexpected := func(name string) func(string) error {
		return func(string) error { t.Errorf("%s should not be called", name); return nil }
	}
	checkUEFIFirmware, checkUEFIDomainStartable, prepareUEFIDomainForStart, startDomainByUUID =
		unexpected("checkUEFIFirmware"), unexpected("checkUEFIDomainStartable"),
		unexpected("prepareUEFIDomainForStart"), unexpected("startDomainByUUID")
	reconfigureDomain = func(*model.VM) error { t.Error("reconfigureDomain should not be called"); return nil }
	if s.check != nil {
		checkUEFIFirmware = s.check
	}
	if s.startable != nil {
		checkUEFIDomainStartable = s.startable
	}
	if s.prepare != nil {
		prepareUEFIDomainForStart = s.prepare
	}
	if s.start != nil {
		startDomainByUUID = s.start
	}
	if s.reconfig != nil {
		reconfigureDomain = func(vm *model.VM) error {
			copied := *vm
			s.reconfigVM = &copied
			return s.reconfig(vm)
		}
	}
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

func newTestService(vms ...model.VM) *VMService {
	s := &VMService{vms: make(map[string]*model.VM)}
	for i := range vms {
		vm := vms[i]
		s.vms[vm.ID] = &vm
	}
	return s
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

func TestCreateVMRefusesUEFIBeforeCreatingAnything(t *testing.T) {
	dir := useTempStorage(t)
	iso := filepath.Join(dir, "x.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	var checkedOS string
	installStubs(t, &stubs{check: func(osType string) error { checkedOS = osType; return errNoUEFI }})

	s := newTestService()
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
	installStubs(t, &stubs{check: func(string) error { return errNoUEFI }})
	s := newTestService(stoppedBIOS)

	_, err := s.UpdateVM("vm1", &model.VM{Name: "new", Firmware: "uefi", VCPU: 4})
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if got := *s.vms["vm1"]; got != stoppedBIOS {
		t.Fatalf("VM changed after a refused update: %+v", got)
	}
}

func TestUpdateVMOfUEFIVMDoesNotRecheckHostFirmware(t *testing.T) {
	useTempStorage(t)
	st := &stubs{reconfig: func(*model.VM) error { return nil }}
	installStubs(t, st) // checkUEFIFirmware fails the test if called
	s := newTestService(stoppedUEFI)

	got, err := s.UpdateVM("vm1", &model.VM{Name: "new", VCPU: 4})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new" || got.VCPU != 4 || got.Firmware != "uefi" {
		t.Fatalf("unexpected result %+v", got)
	}
	if st.reconfigVM == nil || st.reconfigVM.Name != "new" {
		t.Fatalf("domain was not reconfigured with the new settings: %+v", st.reconfigVM)
	}
	if s.vms["vm1"].Name != "new" {
		t.Fatal("update not committed")
	}
	saved, err := storage.LoadVMs()
	if err != nil || len(saved) != 1 || saved[0].Name != "new" {
		t.Fatalf("update not persisted: %+v, %v", saved, err)
	}
}

func TestUpdateVMSwitchToUEFIChecksThenCommits(t *testing.T) {
	useTempStorage(t)
	installStubs(t, &stubs{check: func(string) error { return nil }, reconfig: func(*model.VM) error { return nil }})
	s := newTestService(stoppedBIOS)

	if _, err := s.UpdateVM("vm1", &model.VM{Firmware: "uefi"}); err != nil {
		t.Fatal(err)
	}
	if s.vms["vm1"].Firmware != "uefi" {
		t.Fatal("switch to UEFI not committed")
	}
}

func TestUpdateVMReconfigureFailureLeavesVMUnchanged(t *testing.T) {
	useTempStorage(t)

	t.Run("UEFI error keeps its code", func(t *testing.T) {
		installStubs(t, &stubs{check: func(string) error { return nil }, reconfig: func(*model.VM) error { return errNoUEFI }})
		s := newTestService(stoppedBIOS)
		_, err := s.UpdateVM("vm1", &model.VM{Name: "new", Firmware: "uefi"})
		requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
		if got := *s.vms["vm1"]; got != stoppedBIOS {
			t.Fatalf("VM changed after a failed update: %+v", got)
		}
	})

	t.Run("other errors stay generic", func(t *testing.T) {
		installStubs(t, &stubs{reconfig: func(*model.VM) error { return errors.New("libvirt down") }})
		s := newTestService(stoppedBIOS)
		_, err := s.UpdateVM("vm1", &model.VM{Name: "new"})
		if err == nil || err.Error() != "Failed to update domain configuration" {
			t.Fatalf("unexpected error %v", err)
		}
		if got := *s.vms["vm1"]; got != stoppedBIOS {
			t.Fatalf("VM changed after a failed update: %+v", got)
		}
	})
}

func TestStartVMRefusesUEFIWithoutFirmware(t *testing.T) {
	useTempStorage(t)
	var preparedUUID string
	installStubs(t, &stubs{prepare: func(uuid string) error { preparedUUID = uuid; return errNoUEFI }})
	s := newTestService(stoppedUEFI)

	err := s.StartVM("vm1")
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if preparedUUID != "uuid-1" {
		t.Fatalf("prepared %q", preparedUUID)
	}
	if s.vms["vm1"].State != "stopped" {
		t.Fatal("state should stay stopped")
	}
}

func TestStartVMBIOSSkipsUEFIPreparation(t *testing.T) {
	useTempStorage(t)
	installStubs(t, &stubs{start: func(string) error { return errors.New("boom") }}) // prepare fails the test if called
	s := newTestService(stoppedBIOS)
	if err := s.StartVM("vm1"); err == nil || err.Error() != "boom" {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestRestartVMChecksUEFIBeforeStopping(t *testing.T) {
	useTempStorage(t)
	running := stoppedUEFI
	running.State = "running"
	installStubs(t, &stubs{startable: func(string) error { return errNoUEFI }})
	s := newTestService(running)

	err := s.RestartVM("vm1")
	requireCode(t, err, common.ErrCodeUEFIFirmwareUnavailable)
	if s.vms["vm1"].State != "running" {
		t.Fatal("VM must not be stopped when it could not start again")
	}
}
