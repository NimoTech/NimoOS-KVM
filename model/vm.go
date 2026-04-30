package model

import (
	"time"

	"github.com/google/uuid"
)

type VM struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	UUID       string    `json:"uuid"`
	State      string    `json:"state"`
	VCPU       int       `json:"vcpu"`
	Memory     int       `json:"memory"`
	Disk       int       `json:"disk"`
	DiskPath   string    `json:"diskPath"`
	ISOID      string    `json:"isoId"`
	OSType     string    `json:"os"`
	Network    string    `json:"network"`
	Autostart  bool      `json:"autostart"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type CreateVMRequest struct {
	Name   string `json:"name"`
	VCPU   int    `json:"vcpu"`
	Memory int    `json:"memory"`
	Disk   int    `json:"disk"`
	ISO    string `json:"iso"`
}

type VMListResponse struct {
	Data  []VM  `json:"data"`
	Total int   `json:"total"`
}

func NewVM(name string, vcpu, memory, disk int, isoID, osType string) *VM {
	return &VM{
		ID:        uuid.New().String(),
		Name:      name,
		VCPU:      vcpu,
		Memory:    memory,
		Disk:      disk,
		ISOID:     isoID,
		OSType:    osType,
		State:     "stopped",
		Network:   "virbr0",
		Autostart: false,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}