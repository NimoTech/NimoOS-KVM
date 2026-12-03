package common

import "fmt"

type VMError struct {
	Code    string
	Message string
	Cause   error
}

func (e *VMError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *VMError) Unwrap() error {
	return e.Cause
}

var (
	ErrVMNotFound           = &VMError{Code: "VM_NOT_FOUND", Message: "VM not found"}
	ErrInvalidVMName        = &VMError{Code: "INVALID_VM_NAME", Message: "VM name cannot be empty"}
	ErrInvalidVCPU          = &VMError{Code: "INVALID_VCPU", Message: "vCPU count must be between 1 and 32"}
	ErrInvalidMemory        = &VMError{Code: "INVALID_MEMORY", Message: "memory must be at least 256 MB"}
	ErrInvalidDisk          = &VMError{Code: "INVALID_DISK", Message: "disk size must be at least 8 GB"}
	ErrInvalidISO           = &VMError{Code: "INVALID_ISO", Message: "invalid ISO"}
	ErrISOFileNotFound      = &VMError{Code: "ISO_FILE_NOT_FOUND", Message: "ISO file not found"}
	ErrISOAlreadyDownloaded = &VMError{Code: "ISO_ALREADY_DOWNLOADED", Message: "ISO already downloaded"}
	ErrISODownloading       = &VMError{Code: "ISO_DOWNLOADING", Message: "ISO is already downloading"}
	ErrDiskCreationFailed   = &VMError{Code: "DISK_CREATION_FAILED", Message: "failed to create disk"}
	ErrDomainCreationFailed = &VMError{Code: "DOMAIN_CREATION_FAILED", Message: "failed to create domain"}
)

// ErrCodeUEFIFirmwareUnavailable is returned when a VM asks for UEFI but the
// host has no usable UEFI firmware (typically: the ovmf package is not
// installed). The UI can match on it and offer BIOS instead.
const ErrCodeUEFIFirmwareUnavailable = "UEFI_FIRMWARE_UNAVAILABLE"

func NewVMError(code, message string, cause error) *VMError {
	return &VMError{Code: code, Message: message, Cause: cause}
}
