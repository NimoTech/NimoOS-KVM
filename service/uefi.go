package service

import (
	"errors"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
)

// libvirt operations the VM service uses around UEFI, as variables so tests
// can run the service without libvirt or OVMF.
var (
	checkUEFIFirmware         = libvirt.CheckUEFIFirmware
	checkUEFIDomainStartable  = libvirt.CheckUEFIDomainStartable
	prepareUEFIDomainForStart = libvirt.PrepareUEFIDomainForStart
	reconfigureDomain         = libvirt.ReconfigureDomain
	startDomainByUUID         = libvirt.StartDomainByUUID
)

// isUEFIUnavailable reports whether err is (or wraps) the
// UEFI_FIRMWARE_UNAVAILABLE error, which callers pass through unchanged so
// the API can return its code.
func isUEFIUnavailable(err error) bool {
	var vmErr *common.VMError
	return errors.As(err, &vmErr) && vmErr.Code == common.ErrCodeUEFIFirmwareUnavailable
}
