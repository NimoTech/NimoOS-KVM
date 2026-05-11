package service

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type VMService struct {
	vms map[string]*model.VM
	mu  sync.Mutex
}

func NewVMService() *VMService {
	service := &VMService{
		vms: make(map[string]*model.VM),
	}
	service.loadVMs()
	service.ensureBridgesExist()
	_ = service.RefreshVMStates()
	go service.StartPeriodicSync()
	return service
}

func (s *VMService) StartPeriodicSync() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		_ = s.RefreshVMStates()
	}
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

func (s *VMService) saveVMs() error {
	s.mu.Lock()
	vms := make([]model.VM, 0)
	for _, vm := range s.vms {
		vms = append(vms, *vm)
	}
	s.mu.Unlock()
	return storage.SaveVMs(vms)
}

func (s *VMService) ListVMs() ([]model.VM, error) {
	s.mu.Lock()

	result := make([]model.VM, 0)
	for _, vm := range s.vms {
		vmCopy := *vm
		vmCopy.DiskUsedPercent = libvirt.GetDiskUsagePercent(vmCopy.DiskPath, vmCopy.Disk)
		result = append(result, vmCopy)
	}

	s.mu.Unlock()

	sortVMsByCreatedAt(result)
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

	isoPath := vm.ISO
	if _, err := os.Stat(isoPath); os.IsNotExist(err) {
		logger.Error("ISO file not found", zap.String("path", isoPath))
		return nil, common.NewVMError("ISO_FILE_NOT_FOUND", fmt.Sprintf("ISO file not found: %s", isoPath), err)
	}

	exists, err := libvirt.DomainExists(vm.Name)
	if err != nil {
		logger.Error("Failed to check domain existence", zap.String("name", vm.Name), zap.Error(err))
		return nil, common.NewVMError("DOMAIN_CHECK_FAILED", "failed to check domain existence", err)
	}
	if exists {
		logger.Error("VM name already exists", zap.String("name", vm.Name))
		return nil, common.NewVMError("VM_NAME_EXISTS", fmt.Sprintf("VM with name '%s' already exists", vm.Name), nil)
	}

	vmID := uuid.New().String()
	vmUUID := uuid.New().String()

	if vm.NetworkMode == "" {
		vm.NetworkMode = model.NetworkModeNAT
	}

	if vm.Firmware == "" {
		vm.Firmware = "bios"
	}

	if vm.NetworkMode == model.NetworkModeNAT {
		if err := libvirt.EnsureNATNetwork(); err != nil {
			logger.Error("Failed to ensure NAT network", zap.Error(err))
			return nil, common.NewVMError("NETWORK_SETUP_FAILED", "failed to setup NAT network", err)
		}
	}

	diskPath := filepath.Join(config.StoragePath, "vms", vmID, "disk.qcow2")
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

	logger.Info("Creating domain", zap.String("name", newVM.Name), zap.String("uuid", newVM.UUID))

	if err := libvirt.CreateDomain(newVM); err != nil {
		logger.Error("Failed to create domain", zap.String("name", newVM.Name), zap.Error(err))
		if cleanupErr := libvirt.DeleteDisk(diskPath); cleanupErr != nil {
			logger.Error("Failed to cleanup disk after domain creation failed", zap.String("path", diskPath), zap.Error(cleanupErr))
		}
		return nil, common.NewVMError("DOMAIN_CREATION_FAILED", "failed to create domain", err)
	}
	logger.Info("Domain created successfully", zap.String("name", newVM.Name), zap.String("uuid", newVM.UUID))

	s.AddVM(newVM)
	logger.Info("VM added to cache successfully", zap.String("vmID", vmID))
	if err := s.saveVMs(); err != nil {
		logger.Error("Failed to save VM state", zap.String("vmID", vmID), zap.Error(err))
		return nil, common.NewVMError("STATE_SAVE_FAILED", "failed to save VM state", err)
	}

	logger.Info("Publishing event", zap.String("vmID", vmID))
	go PublishVMEvent(common.ServiceName+":vm_created", vmID, newVM.Name, newVM.State)

	logger.Info("VM creation completed successfully", zap.String("vmID", vmID), zap.String("name", newVM.Name))
	return newVM, nil
}

func (s *VMService) UpdateVM(id string, vm *model.VM) (*model.VM, error) {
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

	if vm.Name != "" {
		existingVM.Name = vm.Name
	}
	if vm.VCPU > 0 {
		existingVM.VCPU = vm.VCPU
	}
	if vm.Memory > 0 {
		existingVM.Memory = vm.Memory
	}
	if vm.ISO != "" || vm.ISO == "" {
		existingVM.ISO = vm.ISO
	}
	if vm.NetworkMode != "" {
		existingVM.NetworkMode = vm.NetworkMode
	}
	if vm.NetworkInterface != "" {
		existingVM.NetworkInterface = vm.NetworkInterface
	}
	if vm.Firmware != "" {
		existingVM.Firmware = vm.Firmware
	}
	if vm.BootFromDisk {
		existingVM.BootFromDisk = true
	} else if !vm.BootFromDisk && vm.ISO != "" {
		existingVM.BootFromDisk = false
	}

	s.mu.Unlock()

	if err := libvirt.ReconfigureDomain(existingVM); err != nil {
		logger.Error("Failed to reconfigure domain", zap.String("vmID", id), zap.Error(err))
		return nil, fmt.Errorf("failed to update domain configuration: %w", err)
	}

	vmsCopy := make([]model.VM, 0, len(s.vms))
	s.mu.Lock()
	for _, v := range s.vms {
		vmsCopy = append(vmsCopy, *v)
	}
	s.mu.Unlock()

	if err := storage.SaveVMs(vmsCopy); err != nil {
		return nil, err
	}

	return existingVM, nil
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
	s.mu.Unlock()

	if err := libvirt.DeleteDomainByUUID(vmUUID); err != nil && !libvirt.IsDomainNotFound(err) {
		return err
	}

	if err := libvirt.DeleteDisk(vmDiskPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	s.mu.Lock()
	delete(s.vms, id)
	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.ServiceName+":vm_deleted", id, "", "")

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
		state := vm.State
		s.mu.Unlock()
		return fmt.Errorf("cannot start VM in state: %s", state)
	}

	if err := libvirt.StartDomainByUUID(vm.UUID); err != nil {
		s.mu.Unlock()
		return err
	}

	vm.State = "running"
	name := vm.Name

	vncPort, wsPort, _ := libvirt.GetDomainGraphicsPortsByName(name)
	vm.VNCPort = vncPort
	vm.VNCWebsocketPort = wsPort

	s.mu.Unlock()

	if err := s.saveVMs(); err != nil {
		return err
	}

	go PublishVMEvent(common.ServiceName+":vm_started", id, name, "")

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
		state := vm.State
		s.mu.Unlock()
		return fmt.Errorf("cannot stop VM in state: %s", state)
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

	go PublishVMEvent(common.ServiceName+":vm_stopped", id, name, "")

	return nil
}

func (s *VMService) RestartVM(id string) error {
	return s.RestartVMWithForce(id, false)
}

func (s *VMService) RestartVMWithForce(id string, force bool) error {
	if err := s.StopVM(id); err != nil {
		return err
	}
	return s.StartVM(id)
}

func (s *VMService) PauseVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}

	if vm.State != "running" {
		state := vm.State
		s.mu.Unlock()
		return fmt.Errorf("cannot pause VM in state: %s", state)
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

	go PublishVMEvent(common.ServiceName+":vm_paused", id, name, "paused")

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
		state := vm.State
		s.mu.Unlock()
		return fmt.Errorf("cannot resume VM in state: %s", state)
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

	go PublishVMEvent(common.ServiceName+":vm_resumed", id, name, "running")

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
		return vm, nil
	}

	vncPort, wsPort, err := libvirt.GetDomainGraphicsPortsByName(vm.Name)
	if err != nil {
		return vm, err
	}

	vm.VNCPort = vncPort
	vm.VNCWebsocketPort = wsPort
	return vm, nil
}

func (s *VMService) RefreshVMStates() error {
	domains, err := libvirt.GetAllDomains()
	if err != nil {
		return err
	}

	s.mu.Lock()

	libvirtUUIDs := make(map[string]bool, len(domains))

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
			}
		}
	}

	deletedIDs := make([]string, 0)
	for id, vm := range s.vms {
		if !libvirtUUIDs[vm.UUID] {
			delete(s.vms, id)
			deletedIDs = append(deletedIDs, id)
		}
	}

	s.mu.Unlock()

	if len(deletedIDs) > 0 {
		_ = s.saveVMs()
	}

	return nil
}

func (s *VMService) SetBootFromDisk(id string, bootFromDisk bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	vm, ok := s.vms[id]
	if !ok {
		return fmt.Errorf("VM not found")
	}

	return libvirt.UpdateDomainBootOrder(vm.UUID, bootFromDisk)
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

	go PublishVMEvent(common.ServiceName+":vm_autostart_changed", id, "", "")

	return nil
}
