package model

import (
	"time"

	"github.com/google/uuid"
)

type Snapshot struct {
	ID          string    `json:"id"`
	VMID        string    `json:"vmId"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"createdAt"`
}

type CreateSnapshotRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type SnapshotListResponse struct {
	Data []Snapshot `json:"data"`
}

func NewSnapshot(vmID, name, description string) *Snapshot {
	return &Snapshot{
		ID:          uuid.New().String(),
		VMID:        vmID,
		Name:        name,
		Description: description,
		State:       "active",
		CreatedAt:   time.Now(),
	}
}