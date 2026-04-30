package iso

import (
	"path/filepath"
	"sync"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
)

var (
	downloadingISOs = make(map[string]bool)
	mu              sync.Mutex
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
	mu.Unlock()

	defer func() {
		mu.Lock()
		downloadingISOs[isoID] = false
		mu.Unlock()
	}()

	m.downloader.ProgressCallback = progressCallback
	return m.downloader.DownloadISO(isoID)
}

func (m *ISOManager) IsDownloading(isoID string) bool {
	mu.Lock()
	defer mu.Unlock()
	return downloadingISOs[isoID]
}

func (m *ISOManager) DeleteISO(isoID string) error {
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