package model

import (
	"time"

	"github.com/google/uuid"
)

const (
	NetworkModeNAT    = "nat"
	NetworkModeBridge = "bridge"
)

type VM struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	UUID             string    `json:"uuid"`
	State            string    `json:"state"`
	VCPU             int       `json:"vcpu"`
	Memory           int       `json:"memory"`
	Disk             int       `json:"disk"`
	DiskPath         string    `json:"diskPath"`
	ISOID            string    `json:"iso"`
	OSType           string    `json:"os"`
	Network          string    `json:"network"`
	NetworkMode      string    `json:"networkMode"`
	VNCPort          int       `json:"vncPort"`
	VNCWebsocketPort int       `json:"vncWebsocketPort"`
	Autostart        bool      `json:"autostart"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type CreateVMRequest struct {
	Name        string `json:"name"`
	VCPU        int    `json:"vcpu"`
	Memory      int    `json:"memory"`
	Disk        int    `json:"disk"`
	ISO         string `json:"iso"`
	NetworkMode string `json:"networkMode"`
}

type VMListResponse struct {
	Data  []VM `json:"data"`
	Total int  `json:"total"`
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
