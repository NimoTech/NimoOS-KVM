package service

import (
	"fmt"
	"sync"

	"github.com/NimoTech/NimoOS-KVM/model"
)

type SnapshotService struct {
	snapshots map[string]*model.Snapshot
	mu        sync.Mutex
}

func NewSnapshotService() *SnapshotService {
	return &SnapshotService{
		snapshots: make(map[string]*model.Snapshot),
	}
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

	return result, nil
}

func (s *SnapshotService) CreateSnapshot(vmID string, req model.CreateSnapshotRequest) (*model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot := model.NewSnapshot(vmID, req.Name, req.Description)
	s.snapshots[snapshot.ID] = snapshot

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
	return nil
}

func (s *SnapshotService) DeleteSnapshot(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.snapshots[id]
	if !ok {
		return fmt.Errorf("snapshot not found")
	}

	delete(s.snapshots, id)
	return nil
}