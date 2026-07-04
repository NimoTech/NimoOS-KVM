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
	DiskUsedPercent  float64   `json:"diskUsedPercent"`
	DiskPath         string    `json:"diskPath"`
	ISO              string    `json:"iso"`
	OSType           string    `json:"os"`
	NetworkMode      string    `json:"networkMode"`
	NetworkInterface string    `json:"networkInterface"`
	Firmware         string    `json:"firmware"`
	BootFromDisk     bool      `json:"bootFromDisk"`
	VNCPort          int       `json:"vncPort"`
	VNCWebsocketPort int       `json:"vncWebsocketPort"`
	SpicePort        int       `json:"spicePort"`
	SpiceTlsPort     int       `json:"spiceTlsPort"`
	Autostart        bool      `json:"autostart"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type CreateVMRequest struct {
	Name             string `json:"name"`
	VCPU             int    `json:"vcpu"`
	Memory           int    `json:"memory"`
	Disk             int    `json:"disk"`
	ISO              string `json:"iso"`
	OS               string `json:"os"`
	OSType           string `json:"osType"`
	NetworkMode      string `json:"networkMode"`
	NetworkInterface string `json:"networkInterface"`
	Firmware         string `json:"firmware"`
	BootFromDisk     bool   `json:"bootFromDisk"`
}

type VMListResponse struct {
	Data  []VM `json:"data"`
	Total int  `json:"total"`
}

func NewVM(name string, vcpu, memory, disk int, iso, osType string) *VM {
	return &VM{
		ID:        uuid.New().String(),
		Name:      name,
		VCPU:      vcpu,
		Memory:    memory,
		Disk:      disk,
		ISO:       iso,
		OSType:    osType,
		State:     "stopped",
		Autostart: false,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}
