package service

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/google/uuid"
)

type VMService struct {
	vms  map[string]*model.VM
	mu   sync.Mutex
}

func NewVMService() *VMService {
	return &VMService{
		vms: make(map[string]*model.VM),
	}
}

func (s *VMService) ListVMs() ([]model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make([]model.VM, 0)
	for _, vm := range s.vms {
		result = append(result, *vm)
	}

	return result, nil
}

func (s *VMService) GetVM(id string) (*model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	vm, ok := s.vms[id]
	if !ok {
		return nil, fmt.Errorf("VM not found")
	}

	return vm, nil
}

func (s *VMService) CreateVM(vm *model.VM) (*model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	osInfo := model.GetOSByID(vm.ISOID)
	if osInfo == nil {
		return nil, fmt.Errorf("invalid ISO")
	}

	vmID := uuid.New().String()
	vmUUID := uuid.New().String()

	diskPath := filepath.Join(config.StoragePath, "vms", vmID, "disk.qcow2")

	if err := libvirt.CreateDisk(diskPath, vm.Disk); err != nil {
		return nil, err
	}

	newVM := model.NewVM(vm.Name, vm.VCPU, vm.Memory, vm.Disk, vm.ISOID, osInfo.Name)
	newVM.ID = vmID
	newVM.UUID = vmUUID
	newVM.DiskPath = diskPath
	newVM.Network = config.NetworkBridge

	if err := libvirt.CreateDomain(newVM); err != nil {
		libvirt.DeleteDisk(diskPath)
		return nil, err
	}

	s.vms[vmID] = newVM

	go PublishVMEvent(common.ServiceName+":vm_created", vmID, newVM.Name, newVM.State)

	return newVM, nil
}

func (s *VMService) UpdateVM(id string, vm *model.VM) (*model.VM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existingVM, ok := s.vms[id]
	if !ok {
		return nil, fmt.Errorf("VM not found")
	}

	if vm.Name != "" {
		existingVM.Name = vm.Name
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
	s.mu.Unlock()

	if err := libvirt.DeleteDomainByUUID(vm.UUID); err != nil {
		return err
	}

	if err := libvirt.DeleteDisk(vm.DiskPath); err != nil {
		return err
	}

	s.mu.Lock()
	delete(s.vms, id)
	s.mu.Unlock()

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
	s.mu.Unlock()

	if err := libvirt.StartDomainByUUID(vm.UUID); err != nil {
		return err
	}

	s.mu.Lock()
	vm.State = "running"
	name := vm.Name
	s.mu.Unlock()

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
	s.mu.Unlock()

	if err := libvirt.StopDomainByUUID(vm.UUID); err != nil {
		return err
	}

	s.mu.Lock()
	vm.State = "stopped"
	name := vm.Name
	s.mu.Unlock()

	go PublishVMEvent(common.ServiceName+":vm_stopped", id, name, "")

	return nil
}

func (s *VMService) RestartVM(id string) error {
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
	s.mu.Unlock()

	if err := libvirt.PauseDomainByUUID(vm.UUID); err != nil {
		return err
	}

	s.mu.Lock()
	vm.State = "paused"
	s.mu.Unlock()

	return nil
}

func (s *VMService) ResumeVM(id string) error {
	s.mu.Lock()
	vm, ok := s.vms[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("VM not found")
	}
	s.mu.Unlock()

	if err := libvirt.ResumeDomainByUUID(vm.UUID); err != nil {
		return err
	}

	s.mu.Lock()
	vm.State = "running"
	s.mu.Unlock()

	return nil
}

func (s *VMService) RefreshVMStates() error {
	domains, err := libvirt.GetAllDomains()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, dom := range domains {
		uuidStr, _ := dom.GetUUIDString()
		for _, vm := range s.vms {
			if vm.UUID == uuidStr {
				state, _ := libvirt.GetDomainState(dom)
				vm.State = state
			}
		}
	}

	return nil
}