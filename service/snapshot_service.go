package service

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
	"github.com/google/uuid"
)

type SnapshotService struct {
	snapshots map[string]*model.Snapshot
	mu        sync.Mutex
}

func NewSnapshotService() *SnapshotService {
	service := &SnapshotService{
		snapshots: make(map[string]*model.Snapshot),
	}
	service.loadSnapshots()
	return service
}

func (s *SnapshotService) loadSnapshots() {
	snapshots, err := storage.LoadSnapshots()
	if err != nil {
		return
	}
	for _, snapshot := range snapshots {
		snapshotCopy := snapshot
		s.snapshots[snapshot.ID] = &snapshotCopy
	}
}

func (s *SnapshotService) saveSnapshots() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveSnapshotsLocked()
}

func (s *SnapshotService) saveSnapshotsLocked() error {
	snapshots := make([]model.Snapshot, 0)
	for _, snapshot := range s.snapshots {
		snapshots = append(snapshots, *snapshot)
	}
	return storage.SaveSnapshots(snapshots)
}

func (s *SnapshotService) GetSnapshotsByVMID(vmID string) ([]model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make([]model.Snapshot, 0)
	for _, snapshot := range s.snapshots {
		if snapshot.VMID == vmID {
			result = append(result, *snapshot)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	return result, nil
}

func (s *SnapshotService) CreateSnapshot(vmID string, req model.CreateSnapshotRequest) (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	vm, err := MyService.VM().GetVM(vmID)
	if err != nil {
		return nil, err
	}

	if vm.Firmware == "uefi" {
		return nil, fmt.Errorf("snapshots are not supported for VMs with UEFI firmware")
	}

	domain, err := libvirt.GetDomainByUUID(vm.UUID)
	if err != nil {
		return nil, err
	}

	snapshotID := uuid.New().String()

	if err := libvirt.CreateSnapshot(domain, req.Name, req.Description); err != nil {
		return nil, err
	}

	snapshot := &model.Snapshot{
		ID:          snapshotID,
		VMID:        vmID,
		Name:        req.Name,
		Description: req.Description,
		State:       "active",
		CreatedAt:   time.Now(),
	}

	s.snapshots[snapshotID] = snapshot

	if err := s.saveSnapshotsLocked(); err != nil {
		return nil, err
	}

	return snapshot, nil
}

func (s *SnapshotService) GetSnapshotByID(id string) (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot, ok := s.snapshots[id]
	if !ok {
		return nil, fmt.Errorf("snapshot not found")
	}

	return snapshot, nil
}

func (s *SnapshotService) RestoreSnapshot(vmID, snapshotID string) error {
	s.mu.Lock()
	snapshot, ok := s.snapshots[snapshotID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("snapshot not found")
	}
	snapshotName := snapshot.Name
	s.mu.Unlock()

	vm, err := MyService.VM().GetVM(vmID)
	if err != nil {
		return err
	}

	domain, err := libvirt.GetDomainByUUID(vm.UUID)
	if err != nil {
		return err
	}

	if err := libvirt.RevertToSnapshot(domain, snapshotName); err != nil {
		return err
	}

	return nil
}

func (s *SnapshotService) DeleteSnapshot(id string) error {
	s.mu.Lock()
	snapshot, ok := s.snapshots[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("snapshot not found")
	}
	vmID := snapshot.VMID
	snapshotName := snapshot.Name
	s.mu.Unlock()

	vm, err := MyService.VM().GetVM(vmID)
	if err != nil {
		return err
	}

	domain, err := libvirt.GetDomainByUUID(vm.UUID)
	if err != nil {
		return err
	}

	if err := libvirt.DeleteSnapshot(domain, snapshotName); err != nil {
		return err
	}

	s.mu.Lock()
	delete(s.snapshots, id)
	if err := s.saveSnapshotsLocked(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()

	return nil
}
