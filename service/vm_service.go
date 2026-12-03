package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
	"github.com/google/uuid"
	libvirtapi "github.com/libvirt/libvirt-go"
	"go.uber.org/zap"
)

type VMService struct {
	vms map[string]*model.VM
	mu  sync.Mutex
	// saveMu serialises saveVMs, so snapshots reach disk in the order they
	// were taken and an older one never overwrites a newer one.
	saveMu sync.Mutex
	// mediaRev counts changes to each VM's boot media (ISO, boot order),
	// under mu. The automatic switch to disk boot only acts if nothing
	// changed since the shutdown it reacts to, even if the same ISO path was
	// put back in meanwhile.
	mediaRev map[string]uint64
}

func NewVMService() *VMService {
	service := &VMService{
		vms: make(map[string]*model.VM),
	}
	service.loadVMs()
	service.ensureBridgesExist()
	_ = service.RefreshVMStates()
	service.startEventDrivenSync()
	return service
}

func (s *VMService) startEventDrivenSync() {
	cb := func(domainUUID string, event int, detail int) {
		s.handleDomainLifecycleEvent(domainUUID, event, detail)
	}
	if _, err := libvirt.RegisterDomainEventCallback(cb); err != nil {
		logger.Error("Failed to register domain lifecycle event callback, falling back to polling", zap.Error(err))
		go s.startPollingSync(15 * time.Second)
		return
	}
	logger.Info("Domain lifecycle event callback registered, starting safety net polling")
	go s.startPollingSync(300 * time.Second)
}

func (s *VMService) startPollingSync(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		_ = s.RefreshVMStates()
	}
}

func (s *VMService) handleDomainLifecycleEvent(domainUUID string, event int, detail int) {
	s.mu.Lock()

	var vmID string
	var vm *model.VM
	for id, v := range s.vms {
		if v.UUID == domainUUID {
			vmID = id
			vm = v
			break
		}
	}

	if vm == nil {
		s.mu.Unlock()
		return
	}

	var newState string
	var eventType string
	changed := false
	needsBootOrderUpdate := false
	observedISO := ""
	var observedRev uint64
	name := ""

	isReboot := event == -1
	if isReboot {
		newState = "running"
		eventType = "nimoos.kvm:vm_restarted"
		changed = false
		name = vm.Name

		// Legacy reboot event block (rarely fires)
	} else {
		switch libvirtapi.DomainEventType(event) {
	case libvirtapi.DOMAIN_EVENT_STARTED:
		newState = "running"
		eventType = common.EventVMStarted
		changed = true

		// If this is a CD-boot install, wait 1 second (to make sure we've reached the GRUB/SYSLINUX
		// boot screen) and auto-simulate an Enter keystroke to confirm the default install option,
		// so the user doesn't have to wait out a timeout or choose manually
		if !vm.BootFromDisk && vm.ISO != "" {
			logger.Info("VM started from ISO, scheduling auto-enter key stroke", zap.String("vmID", vmID))
			go func(uid string, vID string) {
				time.Sleep(1 * time.Second)
				if err := libvirt.SendEnterKey(uid); err != nil {
					logger.Error("Failed to send auto-enter key to ISO boot", zap.String("vmID", vID), zap.Error(err))
				} else {
					logger.Info("Successfully sent auto-enter key to bypass ISO boot menu", zap.String("vmID", vID))
				}
			}(vm.UUID, vmID)
		}
	case libvirtapi.DOMAIN_EVENT_STOPPED:
		newState = "stopped"
		eventType = common.EventVMStopped
		changed = true

		// Smart eject: if we're in the CD install stage and the VM shuts down (including a fake
		// shutdown triggered by on_reboot=destroy)
		if !vm.BootFromDisk && vm.ISO != "" {
			actualSize := libvirt.GetDiskActualSize(vm.DiskPath)
			const minInstallBytes int64 = 512 * 1024 * 1024 // 512MB
			if actualSize > minInstallBytes {
				logger.Info("Guest stopped/rebooted: Disk has data, OS installation confirmed, switching to disk boot",
					zap.String("vmID", vmID),
					zap.Int64("actualSizeBytes", actualSize),
				)
				// The model is switched only once libvirt accepted the
				// new boot order (switchToDiskBoot), and only if the VM
				// still has the ISO seen here.
				needsBootOrderUpdate = true
				observedISO = vm.ISO
				observedRev = s.mediaRev[vmID]
			}
		}
	case libvirtapi.DOMAIN_EVENT_SUSPENDED:
		newState = "paused"
		eventType = common.EventVMPaused
		changed = true
	case libvirtapi.DOMAIN_EVENT_RESUMED:
		newState = "running"
		eventType = common.EventVMResumed
		changed = true
		}
	}

	if changed {
		vm.State = newState
		name = vm.Name
		if newState == "running" {
			vncPort, wsPort, spicePort, spiceTlsPort, _ := libvirt.GetDomainGraphicsPortsByName(name)
			vm.VNCPort = vncPort
			vm.VNCWebsocketPort = wsPort
			vm.SpicePort = spicePort
			vm.SpiceTlsPort = spiceTlsPort
		} else {
			vm.VNCPort = 0
			vm.VNCWebsocketPort = 0
			vm.SpicePort = 0
			vm.SpiceTlsPort = 0
		}
	}

	s.mu.Unlock()

	if changed {
		if err := s.saveVMs(); err != nil {
			logger.Error("Failed to save VM state after lifecycle event", zap.String("vmID", vmID), zap.Error(err))
		}
		go PublishVMEvent(eventType, vmID, name, newState)
	}

	// Update the boot order after saving state, so the libvirt config stays consistent with the VM model
	if needsBootOrderUpdate {
		logger.Info("Auto-switching to disk boot after OS installation shutdown",
			zap.String("vmID", vmID),
			zap.String("name", name),
		)
		switched, err := s.switchToDiskBoot(vmID, observedISO, observedRev)
		if err != nil {
			logger.Error("Failed to update boot order to disk", zap.String("vmID", vmID), zap.Error(err))
		} else if !switched {
			logger.Info("VM changed before the boot order could be switched; will retry on its next shutdown", zap.String("vmID", vmID))
		} else {
			// Save again to make sure the updated BootFromDisk value is persisted
			if err := s.saveVMs(); err != nil {
				logger.Error("Failed to save VM after boot order update", zap.String("vmID", vmID), zap.Error(err))
			}

			// Auto-start the VM (picking up the reboot process that on_reboot=destroy cut short)
			logger.Info("Auto-starting VM to complete the smart reboot process", zap.String("vmID", vmID))
			go func() {
				// Wait half a second to make sure the underlying lock is fully released
				time.Sleep(500 * time.Millisecond)
				if err := s.StartVM(vmID); err != nil {
					logger.Error("Failed to auto-start VM after smart eject", zap.String("vmID", vmID), zap.Error(err))
				}
			}()
		}
	}
}

// switchToDiskBoot moves a VM that finished installing from observedISO to
// disk boot. It redefines the domain from a copy and commits the model only
// after libvirt accepted it, all under s.mu, so a start, update or restart
// cannot interleave. If the VM is no longer a stopped CD-boot VM with that
// ISO (say the user started it, or put in another ISO, meanwhile) it does
// nothing and reports false; the model keeps its ISO, so the next shutdown
// decides again.
func (s *VMService) switchToDiskBoot(vmID, observedISO string, observedRev uint64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, ok := s.vms[vmID]
	if !ok || current.State != "stopped" || current.BootFromDisk || current.ISO == "" ||
		current.ISO != observedISO || s.mediaRev[vmID] != observedRev {
		return false, nil
	}
	updated := *current
	updated.BootFromDisk = true
	updated.ISO = ""
	updated.UpdatedAt = time.Now()
	if _, err := reconfigureDomain(&updated); err != nil {
		return false, err
	}
	*current = updated
	s.bumpMediaRev(vmID)
	return true, nil
}

// bumpMediaRev records a change to a VM's boot media. Caller holds s.mu.
func (s *VMService) bumpMediaRev(vmID string) {
	if s.mediaRev == nil {
		s.mediaRev = make(map[string]uint64)
	}
	s.mediaRev[vmID]++
}

func (s *VMService) loadVMs() {
	s.mu.Lock()
	defer s.mu.Unlock()

	vms, err := storage.LoadVMs()
	if err != nil {
		return
	}
	for _, vm := range vms {
		vmCopy := vm
		if vmCopy.Firmware == "" {
			vmCopy.Firmware = "bios"
		}
		s.vms[vm.ID] = &vmCopy
	}
}

func (s *VMService) ensureBridgesExist() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, vm := range s.vms {
		if vm.NetworkMode == model.NetworkModeBridge && vm.NetworkInterface != "" {
			if _, err := libvirt.EnsureBridgeForInterface(vm.NetworkInterface); err != nil {
				logger.Error("Failed to ensure bridge exists", zap.String("vm", vm.Name), zap.String("iface", vm.NetworkInterface), zap.Error(err))
			}
		}
	}
}

func (s *VMService) AddVM(vm *model.VM) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vms[vm.ID] = vm
}

// saveVMsLocked is saveVMs for callers that already hold s.mu (lock order:
// s.mu, then saveMu).
func (s *VMService) saveVMsLocked() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	vms := make([]model.VM, 0, len(s.vms))
	for _, vm := range s.vms {
		vms = append(vms, *vm)
	}
	return storage.SaveVMs(vms)
}

func (s *VMService) saveVMs() error {
	// Lock order is always s.mu, then saveMu. saveMu is taken before s.mu is
	// released, so the snapshot taken here is written before any later one.
	s.mu.Lock()
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	vms := make([]model.VM, 0)
	for _, vm := range s.vms {
		vms = append(vms, *vm)
	}
	s.mu.Unlock()
	return storage.SaveVMs(vms)
}

func (s *VMService) ListVMs() ([]model.VM, error) {
	s.mu.Lock()

	result := make([]model.VM, 0, len(s.vms))
	for _, vm := range s.vms {
		result = append(result, *vm)
	}

	s.mu.Unlock()

	sortVMsByCreatedAt(result)

	for i := range result {
		result[i].DiskUsedPercent = libvirt.GetDiskUsagePercent(result[i].DiskPath, result[i].Disk)
	}

	return result, nil
}

func sortVMsByCreatedAt(vms []model.VM) {
	sort.Slice(vms, func(i, j int) bool {
		return vms[i].CreatedAt.After(vms[j].CreatedAt)
	})
}

func (s *VMService) GetVM(id string) (*model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	vm, ok := s.vms[id]
	if !ok {
		return nil, fmt.Errorf("VM not found")
	}

	vmCopy := *vm
	vmCopy.DiskUsedPercent = libvirt.GetDiskUsagePercent(vmCopy.DiskPath, vmCopy.Disk)
	return &vmCopy, nil
}

func (s *VMService) CreateVM(vm *model.VM) (*model.VM, error) {
	logger.Info("CreateVM called", zap.String("name", vm.Name), zap.Int("vcpu", vm.VCPU), zap.Int("memory", vm.Memory), zap.Int("disk", vm.Disk), zap.String("iso", vm.ISO))

	if vm.Name == "" {
		logger.Error("Validation failed", zap.String("field", "name"), zap.String("error", "empty"))
		return nil, common.ErrInvalidVMName
	}

	if vm.VCPU < 1 || vm.VCPU > 32 {
		logger.Error("Validation failed", zap.String("field", "vcpu"), zap.Int("value", vm.VCPU), zap.String("error", "out of range"))
		return nil, common.ErrInvalidVCPU
	}

	if vm.Memory < 256 {
		logger.Error("Validation failed", zap.String("field", "memory"), zap.Int("value", vm.Memory), zap.String("error", "too small"))
		return nil, common.ErrInvalidMemory
	}

	if vm.Disk < 8 {
		logger.Error("Validation failed", zap.String("field", "disk"), zap.Int("value", vm.Disk), zap.String("error", "too small"))
		return nil, common.ErrInvalidDisk
	}

	if vm.ISO == "" {
		logger.Error("Validation failed", zap.String("field", "iso"), zap.String("error", "empty"))
		return nil, fmt.Errorf("ISO path cannot be empty")
	}

	if vm.OSType == "" {
		vm.OSType = "Linux"
	}

	if vm.Firmware == "" {
		vm.Firmware = "bios"
	}

	// Refuse UEFI up front when the host cannot boot it, instead of creating
	// a VM that libvirt then fails to start.
	if vm.Firmware == "uefi" {
		if err := checkUEFIFirmware(vm.OSType); err != nil {
			logger.Error("Validation failed", zap.String("field", "firmware"), zap.String("value", vm.Firmware), zap.Error(err))
			return nil, err
		}
	}

	isoPath := vm.ISO
	if _, err := os.Stat(isoPath); os.IsNotExist(err) {
		logger.Error("ISO file not found", zap.String("path", isoPath))
		return nil, common.NewVMError("ISO_FILE_NOT_FOUND", "ISO file not found", err)
	}

	exists, err := libvirt.DomainExists(vm.Name)
	if err != nil {
		logger.Error("Failed to check domain existence", zap.String("name", vm.Name), zap.Error(err))
		return nil, common.NewVMError("DOMAIN_CHECK_FAILED", "failed to check domain existence", err)
	}
	if exists {
		logger.Error("VM name already exists", zap.String("name", vm.Name))
		return nil, common.NewVMError("VM_NAME_EXISTS", "VM name already exists", nil)
	}

	vmID := uuid.New().String()
	vmUUID := uuid.New().String()

	if vm.NetworkMode == "" {
		vm.NetworkMode = model.NetworkModeNAT
	}

	if vm.NetworkMode == model.NetworkModeNAT {
		if err := libvirt.EnsureNATNetwork(); err != nil {
			logger.Error("Failed to ensure NAT network", zap.Error(err))
			return nil, common.NewVMError("NETWORK_SETUP_FAILED", "failed to setup NAT network", err)
		}
	}

	diskPath := filepath.Join(config.StoragePath, ".vms", vmID, "disk.qcow2")
	logger.Info("Creating disk", zap.String("path", diskPath), zap.Int("sizeGB", vm.Disk))

	if err := libvirt.CreateDisk(diskPath, vm.Disk); err != nil {
		logger.Error("Failed to create disk", zap.String("path", diskPath), zap.Error(err))
		return nil, common.NewVMError("DISK_CREATION_FAILED", "failed to create disk", err)
	}
	logger.Info("Disk created successfully", zap.String("path", diskPath))

	newVM := model.NewVM(vm.Name, vm.VCPU, vm.Memory, vm.Disk, vm.ISO, vm.OSType)
	newVM.ID = vmID
	newVM.UUID = vmUUID
	newVM.DiskPath = diskPath
	if vm.NetworkInterface != "" {
		newVM.NetworkInterface = vm.NetworkInterface
	} else {
		newVM.NetworkInterface = config.NetworkBridge
	}
	newVM.NetworkMode = vm.NetworkMode
	newVM.Firmware = vm.Firmware

	s.AddVM(newVM)
	if err := s.saveVMs(); err != nil {
		logger.Error("Failed to save VM state before domain create", zap.String("vmID", vmID), zap.Error(err))
		return nil, common.NewVMError("STATE_SAVE_FAILED", "failed to save VM state", err)
	}
	logger.Info("VM state saved, creating domain", zap.String("name", newVM.Name), zap.String("uuid", newVM.UUID))

	if err := libvirt.CreateDomain(newVM); err != nil {
		logger.Error("Failed to create domain", zap.String("name", newVM.Name), zap.Error(err))
		s.mu.Lock()
		delete(s.vms, vmID)
		s.mu.Unlock()
		_ = s.saveVMs()
		if cleanupErr := libvirt.DeleteDisk(diskPath); cleanupErr != nil {
			logger.Error("Failed to cleanup disk after domain creation failed", zap.String("path", diskPath), zap.Error(cleanupErr))
		}
		if isUEFIUnavailable(err) {
			return nil, err
		}
		return nil, common.NewVMError("DOMAIN_CREATION_FAILED", "failed to create domain", err)
	}
	logger.Info("Domain created successfully", zap.String("name", newVM.Name), zap.String("uuid", newVM.UUID))

	// Apply global autostart setting
	if MyService.Settings().GetSettings().Autostart {
		if err := libvirt.SetDomainAutostart(newVM.UUID, true); err != nil {
			logger.Error("Failed to set autostart for new VM", zap.String("vmID", vmID), zap.Error(err))
		}
		newVM.Autostart = true
	}

	logger.Info("Publishing event", zap.String("vmID", vmID))
	go PublishVMEvent(common.EventVMCreated, vmID, newVM.Name, newVM.State)

	logger.Info("VM creation completed successfully", zap.String("vmID", vmID), zap.String("name", newVM.Name))
	return newVM, nil
}

func (s *VMService) UpdateVM(id string, vm *model.VM) (*model.VM, error) {
	// libvirt rejects such names on rename, after the redefine already
	// happened; refuse them before touching anything.
	if strings.Contains(vm.Name, "/") {
		return nil, common.NewVMError("INVALID_VM_NAME", "VM name cannot contain '/'", nil)
	}

	// Held until the new configuration is committed, so a start (or another
	// update, or the automatic switch to disk boot) never sees a
	// half-applied change.
	s.mu.Lock()

	existingVM, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("VM not found")
	}

	if existingVM.State != "stopped" && existingVM.State != "crashed" {
		s.mu.Unlock()
		return nil, fmt.Errorf("VM settings can only be modified when VM is stopped")
	}

	// Work on a copy and commit it only once libvirt accepted it, so a
	// refused or failed update leaves the VM exactly as it was.
	previous := *existingVM
	updated := previous
	applyVMUpdate(&updated, vm)

	// Only a switch to UEFI needs the host's firmware; a VM that is already
	// UEFI keeps its own loader and NVRAM (checked when it starts).
	if updated.Firmware == "uefi" && previous.Firmware != "uefi" {
		if err := checkUEFIFirmware(updated.OSType); err != nil {
			s.mu.Unlock()
			logger.Error("Refusing to switch VM to UEFI", zap.String("vmID", id), zap.Error(err))
			return nil, err
		}
	}

	rollback, err := reconfigureDomain(&updated)
	if err != nil {
		var partial *libvirt.PartialReconfigureError
		if errors.As(err, &partial) {
			// The domain has the new settings under its old name; keep the
			// model in step with it rather than with what was asked.
			updated.Name = partial.Name
			*existingVM = updated
			if updated.ISO != previous.ISO || updated.BootFromDisk != previous.BootFromDisk {
				s.bumpMediaRev(id)
			}
			s.mu.Unlock()
			logger.Error("Domain reconfigured but not renamed", zap.String("vmID", id), zap.Error(err))
			if saveErr := s.saveVMs(); saveErr != nil {
				logger.Error("Failed to save VM state", zap.String("vmID", id), zap.Error(saveErr))
			}
			return nil, fmt.Errorf("VM settings were applied but the rename failed: %w", err)
		}
		s.mu.Unlock()
		logger.Error("Failed to reconfigure domain", zap.String("vmID", id), zap.Error(err))
		if isUEFIUnavailable(err) {
			return nil, err
		}
		return nil, fmt.Errorf("Failed to update domain configuration")
	}

	*existingVM = updated
	if updated.ISO != previous.ISO || updated.BootFromDisk != previous.BootFromDisk {
		s.bumpMediaRev(id)
	}
	result := updated
	if err := s.saveVMsLocked(); err != nil {
		// Undo both sides, so the VM stays as it was everywhere.
		*existingVM = previous
		if name, rbErr := rollback(); rbErr != nil {
			// The domain keeps the new settings, under whatever name the
			// rollback left it (read back from libvirt; "" if it could not
			// be read, then the requested one is the best guess); so does
			// the model.
			if name != "" {
				updated.Name = name
			}
			*existingVM = updated
			s.mu.Unlock()
			logger.Error("Failed to save VM state and to roll back the domain", zap.String("vmID", id), zap.Error(err), zap.NamedError("rollbackError", rbErr))
			return nil, fmt.Errorf("VM settings were applied but could not be saved: %w", err)
		}
		s.mu.Unlock()
		logger.Error("Failed to save VM state; domain rolled back", zap.String("vmID", id), zap.Error(err))
		return nil, fmt.Errorf("failed to save VM settings (nothing was changed): %w", err)
	}
	s.mu.Unlock()

	return &result, nil
}

// applyVMUpdate copies the fields an update request sets onto dst.
func applyVMUpdate(dst *model.VM, vm *model.VM) {
	if vm.Name != "" {
		dst.Name = vm.Name
	}
	if vm.VCPU > 0 {
		dst.VCPU = vm.VCPU
	}
	if vm.Memory > 0 {
		dst.Memory = vm.Memory
	}
	if vm.ISO != "" {
		dst.ISO = vm.ISO
	}
	if vm.NetworkMode != "" {
		dst.NetworkMode = vm.NetworkMode
	}
	if vm.NetworkInterface != "" {
		dst.NetworkInterface = vm.NetworkInterface
	}
	if vm.Firmware != "" {
		dst.Firmware = vm.Firmware
	}
	if vm.BootFromDisk {
		dst.BootFromDisk = true
		dst.ISO = ""
	} else if !vm.BootFromDisk && vm.ISO != "" {
		dst.BootFromDisk = false
	}
}

func (s *VMService) DeleteVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}
	vmUUID := vm.UUID
	vmDiskPath := vm.DiskPath
	vmName := vm.Name
	s.mu.Unlock()

	if err := libvirt.DeleteDomainByUUID(vmUUID); err != nil && !libvirt.IsDomainNotFound(err) {
		return err
	}

	if err := libvirt.DeleteDisk(vmDiskPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	s.mu.Lock()
	delete(s.vms, id)
	delete(s.mediaRev, id)
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMDeleted, id, vmName, "")

	return nil
}

func (s *VMService) StartVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "stopped" && vm.State != "crashed" {
		s.mu.Unlock()
		return fmt.Errorf("Cannot start VM in current state")
	}

	// Goes by the domain's own XML, so it also covers a domain whose
	// firmware differs from the model. BIOS domains pass unchanged.
	if err := prepareDomainForStart(vm.UUID); err != nil {
		name := vm.Name
		s.mu.Unlock()
		logger.Error("Refusing to start VM", zap.String("vmID", id), zap.String("name", name), zap.Error(err))
		return err
	}

	if err := startDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "running"
	name := vm.Name

	vncPort, wsPort, spicePort, spiceTlsPort, _ := libvirt.GetDomainGraphicsPortsByName(name)
	vm.VNCPort = vncPort
	vm.VNCWebsocketPort = wsPort
	vm.SpicePort = spicePort
	vm.SpiceTlsPort = spiceTlsPort

	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMStarted, id, name, "running")

	return nil
}

func (s *VMService) StopVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "running" && vm.State != "paused" {
		s.mu.Unlock()
		return fmt.Errorf("Cannot stop VM in current state")
	}

	if err := libvirt.StopDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "stopped"
	name := vm.Name
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMStopped, id, name, "stopped")

	return nil
}

func (s *VMService) RestartVM(id string) error {
	return s.RestartVMWithForce(id, false)
}

func (s *VMService) RestartVMWithForce(id string, force bool) error {
	// Check, and if needed fix, the persistent definition before stopping,
	// so a restart does not turn into a stop. It runs under s.mu, like
	// UpdateVM and switchToDiskBoot, so it cannot write back a definition
	// one of them has just replaced. StartVM repeats it afterwards (by then
	// a no-op).
	s.mu.Lock()
	if vm, ok := s.vms[id]; ok {
		if vm.State != "running" && vm.State != "paused" {
			s.mu.Unlock()
			return fmt.Errorf("Failed to stop VM for restart")
		}
		if err := prepareDomainForStart(vm.UUID); err != nil {
			s.mu.Unlock()
			logger.Error("Not restarting VM: it could not start again", zap.String("vmID", id), zap.Error(err))
			if isUEFIUnavailable(err) {
				return err
			}
			return fmt.Errorf("Failed to restart VM: %w", err)
		}
	}
	s.mu.Unlock()

	if err := s.StopVM(id); err != nil {
		return fmt.Errorf("Failed to stop VM for restart")
	}
	if err := s.StartVM(id); err != nil {
		if isUEFIUnavailable(err) {
			return err
		}
		return fmt.Errorf("Failed to restart VM")
	}
	return nil
}

func (s *VMService) PauseVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "running" {
		s.mu.Unlock()
		return fmt.Errorf("Cannot pause VM in current state")
	}

	if err := libvirt.PauseDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "paused"
	name := vm.Name
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMPaused, id, name, "paused")

	return nil
}

func (s *VMService) ResumeVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "paused" {
		s.mu.Unlock()
		return fmt.Errorf("Cannot resume VM in current state")
	}

	if err := libvirt.ResumeDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "running"
	name := vm.Name
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMResumed, id, name, "running")

	return nil
}

func (s *VMService) WakeupVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "suspended" {
		s.mu.Unlock()
		return fmt.Errorf("Cannot wake up VM in current state")
	}

	if err := libvirt.WakeupDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "running"
	name := vm.Name
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMResumed, id, name, "running")

	return nil
}

func (s *VMService) GetVMVNCInfo(id string) (*model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	vm, ok := s.vms[id]
	if !ok {
		return nil, fmt.Errorf("VM not found")
	}

	if vm.State != "running" {
		vm.VNCPort = 0
		vm.VNCWebsocketPort = 0
		vm.SpicePort = 0
		vm.SpiceTlsPort = 0
		return vm, nil
	}

	vncPort, wsPort, spicePort, spiceTlsPort, err := libvirt.GetDomainGraphicsPortsByName(vm.Name)
	if err != nil {
		return vm, err
	}

	vm.VNCPort = vncPort
	vm.VNCWebsocketPort = wsPort
	vm.SpicePort = spicePort
	vm.SpiceTlsPort = spiceTlsPort
	return vm, nil
}

func (s *VMService) RefreshVMStates() error {
	domains, err := libvirt.GetAllDomains()
	if err != nil {
		return err
	}

	s.mu.Lock()

	libvirtUUIDs := make(map[string]bool, len(domains))

	// Save the old states
	oldStates := make(map[string]string, len(s.vms))
	for id, vm := range s.vms {
		oldStates[id] = vm.State
	}

	for _, dom := range domains {
		uuidStr, _ := dom.GetUUIDString()
		if uuidStr == "" {
			continue
		}
		libvirtUUIDs[uuidStr] = true
		for _, vm := range s.vms {
			if vm.UUID == uuidStr {
				state, _ := libvirt.GetDomainState(dom)
				vm.State = state
				if state == "running" {
					vmName, _ := dom.GetName()
					vncPort, wsPort, spicePort, spiceTlsPort, _ := libvirt.GetDomainGraphicsPortsByName(vmName)
					vm.VNCPort = vncPort
					vm.VNCWebsocketPort = wsPort
					vm.SpicePort = spicePort
					vm.SpiceTlsPort = spiceTlsPort
				} else {
					vm.VNCPort = 0
					vm.VNCWebsocketPort = 0
					vm.SpicePort = 0
					vm.SpiceTlsPort = 0
				}
			}
		}
	}

	deletedIDs := make([]string, 0)
	deletedNames := make(map[string]string)
	for id, vm := range s.vms {
		if !libvirtUUIDs[vm.UUID] {
			deletedNames[id] = vm.Name
			delete(s.vms, id)
			delete(s.mediaRev, id)
			deletedIDs = append(deletedIDs, id)
		}
	}

	// Collect state changes
	stateChanges := make(map[string]string, len(s.vms))
	for id, vm := range s.vms {
		oldState, exists := oldStates[id]
		if exists && oldState != vm.State {
			stateChanges[id] = vm.State
		}
	}

	s.mu.Unlock()

	// Publish state-change events
	for id, newState := range stateChanges {
		s.mu.Lock()
		vm := s.vms[id]
		s.mu.Unlock()
		if vm == nil {
			continue
		}

		var eventType string
		switch newState {
		case "running":
			eventType = common.EventVMStarted
		case "stopped":
			eventType = common.EventVMStopped
		case "paused":
			eventType = common.EventVMPaused
		default:
			eventType = common.EventVMResumed
		}
		go PublishVMEvent(eventType, id, vm.Name, newState)
	}

	for _, id := range deletedIDs {
		go PublishVMEvent(common.EventVMDeleted, id, deletedNames[id], "")
	}

	if len(deletedIDs) > 0 || len(stateChanges) > 0 {
		_ = s.saveVMs()
	}

	return nil
}

func (s *VMService) SetBootFromDisk(id string, bootFromDisk bool) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	// Under s.mu, like UpdateVM, StartVM's NVRAM fix and the automatic
	// switch to disk boot, all of which redefine the domain; the model is
	// changed only once libvirt accepted the new order.
	if err := updateDomainBootOrder(vm.UUID, bootFromDisk); err != nil {
		s.mu.Unlock()
		return err
	}
	if vm.BootFromDisk != bootFromDisk {
		vm.BootFromDisk = bootFromDisk
		s.bumpMediaRev(id)
	}
	vmUUID := vm.UUID
	s.mu.Unlock()

	if bootFromDisk {
		// Dynamically eject CDROM so that the next internal soft reboot skips the empty CDROM drive
		go func() {
			if err := libvirt.EjectCDROM(vmUUID); err != nil {
				logger.Error("Failed to dynamically eject CDROM in SetBootFromDisk", zap.Error(err))
			}
		}()
	}

	if err := s.saveVMs(); err != nil {
		logger.Error("Failed to save VM states", zap.Error(err))
	}

	return nil
}

func (s *VMService) SetAutostart(id string, autostart bool) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	vm.Autostart = autostart
	s.mu.Unlock()

	if err := libvirt.SetDomainAutostart(vm.UUID, autostart); err != nil {
		return err
	}

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.EventVMAutostartChanged, id, vm.Name, fmt.Sprintf("%t", autostart))

	return nil
}
