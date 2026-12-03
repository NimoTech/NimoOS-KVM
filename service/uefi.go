package service

import (
	"errors"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
)

// libvirt operations the VM service uses around firmware and domain
// changes, as variables so tests can run the service without libvirt or OVMF.
var (
	checkUEFIFirmware     = libvirt.CheckUEFIFirmware
	prepareDomainForStart = libvirt.PrepareDomainForStart
	reconfigureDomain     = libvirt.ReconfigureDomain
	startDomainByUUID     = libvirt.StartDomainByUUID
	updateDomainBootOrder = libvirt.UpdateDomainBootOrder
	ejectCDROM            = libvirt.EjectCDROM
)

// isUEFIUnavailable reports whether err is (or wraps) the
// UEFI_FIRMWARE_UNAVAILABLE error, which callers pass through unchanged so
// the API can return its code.
func isUEFIUnavailable(err error) bool {
	var vmErr *common.VMError
	return errors.As(err, &vmErr) && vmErr.Code == common.ErrCodeUEFIFirmwareUnavailable
}

// TestHooks replaces the libvirt operations above, for tests in other
// packages (the HTTP handlers). Nil fields keep the current function.
type TestHooks struct {
	CheckUEFIFirmware     func(osType string) error
	PrepareDomainForStart func(uuid string) error
	ReconfigureDomain     func(vm *model.VM) (func() (string, error), error)
	StartDomainByUUID     func(uuid string) error
	UpdateDomainBootOrder func(uuid string, bootFromDisk bool) error
	EjectCDROM            func(uuid string) error
}

// SetTestHooks installs h and returns a function that restores the previous
// operations. Only for tests.
func SetTestHooks(h TestHooks) (restore func()) {
	c, p, r, st, b, e := checkUEFIFirmware, prepareDomainForStart, reconfigureDomain, startDomainByUUID, updateDomainBootOrder, ejectCDROM
	if h.CheckUEFIFirmware != nil {
		checkUEFIFirmware = h.CheckUEFIFirmware
	}
	if h.PrepareDomainForStart != nil {
		prepareDomainForStart = h.PrepareDomainForStart
	}
	if h.ReconfigureDomain != nil {
		reconfigureDomain = h.ReconfigureDomain
	}
	if h.StartDomainByUUID != nil {
		startDomainByUUID = h.StartDomainByUUID
	}
	if h.UpdateDomainBootOrder != nil {
		updateDomainBootOrder = h.UpdateDomainBootOrder
	}
	if h.EjectCDROM != nil {
		ejectCDROM = h.EjectCDROM
	}
	return func() {
		checkUEFIFirmware, prepareDomainForStart, reconfigureDomain, startDomainByUUID, updateDomainBootOrder, ejectCDROM = c, p, r, st, b, e
	}
}

// NewVMServiceForTest returns a VMService holding vms that has not touched
// libvirt or storage. Only for tests.
func NewVMServiceForTest(vms ...model.VM) *VMService {
	s := &VMService{vms: make(map[string]*model.VM)}
	for i := range vms {
		vm := vms[i]
		s.vms[vm.ID] = &vm
	}
	return s
}
