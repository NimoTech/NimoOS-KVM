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

type OS struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Version           string `json:"version"`
	Category          string `json:"category"`
	Size              string `json:"size"`
	DownloadURL       string `json:"downloadURL"`
	MachineType       string `json:"machineType"`
	DiskType          string `json:"diskType"`
	NICModel          string `json:"nicModel"`
	RecommendedVCPU   int    `json:"recommendedVcpu"`
	RecommendedMemory int    `json:"recommendedMemory"`
	MinMemory         int    `json:"minMemory"`
	MinDisk           int    `json:"minDisk"`
}

type OSInfo struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Version           string `json:"version"`
	Category          string `json:"category"`
	Size              string `json:"size"`
	Status            string `json:"status"`
	Progress          int    `json:"progress"`
	Path              string `json:"path,omitempty"`
	RecommendedVCPU   int    `json:"recommendedVcpu"`
	RecommendedMemory int    `json:"recommendedMemory"`
	MinMemory         int    `json:"minMemory"`
	MinDisk           int    `json:"minDisk"`
}

var OSList []OS

func SetOSList(list []OS) {
	OSList = list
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

func GetOSByID(id string) *OS {
	for _, os := range OSList {
		if os.ID == id {
			return &os
		}
	}
	return nil
}

func GetOSConfig(id string) *OS {
	for _, os := range OSList {
		if os.ID == id {
			return &os
		}
	}
	if len(OSList) > 0 {
		return &OSList[0]
	}
	return nil
}

func GetISOList() []ISO {
	result := make([]ISO, 0, len(OSList))
	for _, os := range OSList {
		result = append(result, ISO{
			ID:       os.ID,
			Name:     os.Name,
			Version:  os.Version,
			Category: os.Category,
			Size:     os.Size,
			Status:   "available",
		})
	}
	return result
}
