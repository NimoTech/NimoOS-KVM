package iso

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
)

var (
	downloadingISOs  = make(map[string]bool)
	downloadProgress = make(map[string]int)
	mu               sync.Mutex
)

type ISOManager struct {
	downloader *Downloader
}

func NewISOManager() *ISOManager {
	return &ISOManager{
		downloader: &Downloader{},
	}
}

func (m *ISOManager) GetAllISOs() []model.ISO {
	result := make([]model.ISO, 0)

	for _, os := range model.OSList {
		iso := model.ISO{
			ID:       os.ID,
			Name:     os.Name,
			Version:  os.Version,
			Category: os.Category,
			Size:     os.Size,
		}

		if ISOExists(os.ID) {
			iso.Status = "downloaded"
			iso.Path = GetISOPath(os.ID)
		} else if m.IsDownloading(os.ID) {
			iso.Status = "downloading"
		} else {
			iso.Status = "available"
		}

		result = append(result, iso)
	}

	return result
}

func (m *ISOManager) DownloadISO(isoID string, progressCallback func(int)) error {
	mu.Lock()
	if downloadingISOs[isoID] {
		mu.Unlock()
		return nil
	}
	downloadingISOs[isoID] = true
	downloadProgress[isoID] = 0
	mu.Unlock()

	defer func() {
		mu.Lock()
		downloadingISOs[isoID] = false
		mu.Unlock()
	}()

	internalCallback := func(progress int) {
		mu.Lock()
		downloadProgress[isoID] = progress
		mu.Unlock()
		if progressCallback != nil {
			progressCallback(progress)
		}
	}

	m.downloader.ProgressCallback = internalCallback
	return m.downloader.DownloadISO(isoID)
}

func (m *ISOManager) IsDownloading(isoID string) bool {
	mu.Lock()
	defer mu.Unlock()
	return downloadingISOs[isoID]
}

func (m *ISOManager) GetDownloadProgress(isoID string) int {
	mu.Lock()
	defer mu.Unlock()
	return downloadProgress[isoID]
}

func (m *ISOManager) GetISO(id string) *model.ISO {
	for _, os := range model.OSList {
		if os.ID == id {
			iso := &model.ISO{
				ID:       os.ID,
				Name:     os.Name,
				Version:  os.Version,
				Category: os.Category,
				Size:     os.Size,
			}

			if ISOExists(os.ID) {
				iso.Status = "downloaded"
				iso.Path = GetISOPath(os.ID)
			} else if m.IsDownloading(os.ID) {
				iso.Status = "downloading"
				iso.Progress = m.GetDownloadProgress(os.ID)
			} else {
				iso.Status = "available"
			}

			return iso
		}
	}
	return nil
}

func (m *ISOManager) DeleteISO(isoID string) error {
	isoPath := m.GetISOPath(isoID)
	if err := os.Remove(isoPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return nil
}

func (m *ISOManager) GetDownloadedISOs() []model.ISO {
	result := make([]model.ISO, 0)
	for _, iso := range m.GetAllISOs() {
		if iso.Status == "downloaded" {
			result = append(result, iso)
		}
	}
	return result
}

func (m *ISOManager) GetDownloadedISOIDs() []string {
	result := make([]string, 0)
	for _, iso := range m.GetAllISOs() {
		if iso.Status == "downloaded" {
			result = append(result, iso.ID)
		}
	}
	return result
}

func (m *ISOManager) GetISOPath(isoID string) string {
	return filepath.Join(common.DefaultStoragePath, "isos", isoID+".iso")
}
