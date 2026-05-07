package model

import (
	"time"
)

type ISO struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Version   string    `json:"version"`
	Category  string    `json:"category"`
	Size      string    `json:"size"`
	Path      string    `json:"path"`
	Status    string    `json:"status"`
	Progress  int       `json:"progress"`
	CreatedAt time.Time `json:"createdAt"`
}

type DownloadISORequest struct {
	ID string `json:"id"`
}

type ISOListResponse struct {
	Data []ISO `json:"data"`
}

type OSConfig struct {
	MachineType       string
	DiskType         string
	NICModel         string
	BootDev          string
	RecommendedVCPU  int
	RecommendedMemory int
	MinMemory        int
	MinDisk          int
}

var OSConfigs = map[string]OSConfig{
	"debian-12": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "cdrom",
		RecommendedVCPU:   2,
		RecommendedMemory: 2048,
		MinMemory:         512,
		MinDisk:           8,
	},
	"ubuntu-2404": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "hd",
		RecommendedVCPU:   2,
		RecommendedMemory: 4096,
		MinMemory:         1024,
		MinDisk:           10,
	},
	"win10": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio-net",
		BootDev:           "cdrom",
		RecommendedVCPU:   2,
		RecommendedMemory: 4096,
		MinMemory:         2048,
		MinDisk:           40,
	},
	"win11": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio-net",
		BootDev:           "cdrom",
		RecommendedVCPU:   2,
		RecommendedMemory: 4096,
		MinMemory:         4096,
		MinDisk:           60,
	},
	"centos-stream-9": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "hd",
		RecommendedVCPU:   2,
		RecommendedMemory: 2048,
		MinMemory:         1024,
		MinDisk:           10,
	},
	"alpine-319": {
		MachineType:       "virt-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "hd",
		RecommendedVCPU:   1,
		RecommendedMemory: 512,
		MinMemory:         256,
		MinDisk:           2,
	},
	"freebsd-14": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "hd",
		RecommendedVCPU:   2,
		RecommendedMemory: 2048,
		MinMemory:         1024,
		MinDisk:           10,
	},
	"arch": {
		MachineType:       "pc-q35-7.2",
		DiskType:          "qcow2",
		NICModel:          "virtio",
		BootDev:           "hd",
		RecommendedVCPU:   2,
		RecommendedMemory: 2048,
		MinMemory:         512,
		MinDisk:           10,
	},
}

var OSList = []ISO{
	{
		ID:       "debian-12",
		Name:     "Debian",
		Version:  "12 (Bookworm)",
		Category: "linux",
		Size:     "628 MB",
		Status:   "available",
	},
	{
		ID:       "ubuntu-2404",
		Name:     "Ubuntu",
		Version:  "24.04 LTS",
		Category: "linux",
		Size:     "1.5 GB",
		Status:   "available",
	},
	{
		ID:       "win10",
		Name:     "Windows 10",
		Version:  "22H2",
		Category: "windows",
		Size:     "~5.5 GB",
		Status:   "available",
	},
	{
		ID:       "win11",
		Name:     "Windows 11",
		Version:  "23H2",
		Category: "windows",
		Size:     "~5.2 GB",
		Status:   "available",
	},
	{
		ID:       "centos-stream-9",
		Name:     "CentOS Stream",
		Version:  "9",
		Category: "linux",
		Size:     "900 MB",
		Status:   "available",
	},
	{
		ID:       "alpine-319",
		Name:     "Alpine Linux",
		Version:  "3.19",
		Category: "linux",
		Size:     "195 MB",
		Status:   "available",
	},
	{
		ID:       "freebsd-14",
		Name:     "FreeBSD",
		Version:  "14.0",
		Category: "bsd",
		Size:     "1.1 GB",
		Status:   "available",
	},
	{
		ID:       "arch",
		Name:     "Arch Linux",
		Version:  "2024.04",
		Category: "linux",
		Size:     "810 MB",
		Status:   "available",
	},
}

func NewISO(id, name, version, category, size string) *ISO {
	return &ISO{
		ID:        id,
		Name:      name,
		Version:   version,
		Category:  category,
		Size:      size,
		Status:    "downloading",
		Progress:  0,
		CreatedAt: time.Now(),
	}
}

func GetOSByID(id string) *ISO {
	for _, os := range OSList {
		if os.ID == id {
			return &os
		}
	}
	return nil
}

func GetOSConfig(id string) *OSConfig {
	if config, ok := OSConfigs[id]; ok {
		return &config
	}
	defaultConfig := OSConfigs["debian-12"]
	return &defaultConfig
}
