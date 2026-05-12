package iso

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
	"go.uber.org/zap"
)

var (
	downloadingISOs       = make(map[string]bool)
	downloadProgress      = make(map[string]float64)
	lastPublishedProgress = make(map[string]float64)
	mu                    sync.Mutex
)

type ISOManager struct {
}

func NewISOManager() *ISOManager {
	cleanupStaleTempFiles()
	return &ISOManager{}
}

func cleanupStaleTempFiles() {
	isoDir := filepath.Join(common.DefaultStoragePath, "isos")
	entries, err := os.ReadDir(isoDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".iso.tmp") {
			path := filepath.Join(isoDir, entry.Name())
			if err := os.Remove(path); err == nil {
				logger.Info("Cleaned up stale temp ISO", zap.String("path", path))
			}
		}
	}
}

func (m *ISOManager) GetAllISOs() []model.OSInfo {
	result := make([]model.OSInfo, 0, len(model.OSList))

	for _, osInfo := range model.OSList {
		item := model.OSInfo{
			ID:                osInfo.ID,
			Name:              osInfo.Name,
			Version:           osInfo.Version,
			Category:          osInfo.Category,
			Size:              osInfo.Size,
			RecommendedVCPU:   osInfo.RecommendedVCPU,
			RecommendedMemory: osInfo.RecommendedMemory,
			MinMemory:         osInfo.MinMemory,
			MinDisk:           osInfo.MinDisk,
		}

		if ISOExists(osInfo.ID) {
			item.Status = "downloaded"
			item.Path = GetISOPath(osInfo.ID)
		} else if m.IsDownloading(osInfo.ID) {
			item.Status = "downloading"
			item.Progress = m.GetDownloadProgress(osInfo.ID)
		} else {
			item.Status = "available"
		}

		result = append(result, item)
	}

	return result
}

func (m *ISOManager) DownloadISO(isoID string, progressCallback func(float64)) error {
	if ISOExists(isoID) {
		return common.ErrISOAlreadyDownloaded
	}

	mu.Lock()
	if downloadingISOs[isoID] {
		mu.Unlock()
		return common.ErrISODownloading
	}
	downloadingISOs[isoID] = true
	downloadProgress[isoID] = 0.0
	lastPublishedProgress[isoID] = 0
	mu.Unlock()

	defer func() {
		mu.Lock()
		downloadingISOs[isoID] = false
		mu.Unlock()
	}()

	internalCallback := func(percent, downloadedBytes float64) {
		percent = math.Round(percent*100) / 100
		mu.Lock()
		downloadProgress[isoID] = percent
		lastPub := lastPublishedProgress[isoID]
		shouldPublish := percent < 0 || percent > lastPub
		if shouldPublish {
			lastPublishedProgress[isoID] = percent
		}
		mu.Unlock()
		if progressCallback != nil {
			progressCallback(percent)
		}
		if percent >= 0 && shouldPublish {
			PublishProgressEvent(isoID, percent, downloadedBytes)
		}
	}

	downloader := &Downloader{}
	downloader.ProgressCallback = internalCallback
	err := downloader.DownloadISO(isoID)
	if err != nil {
		PublishFailedEvent(isoID, err.Error())
		return err
	}
	PublishCompleteEvent(isoID)
	return nil
}

func (m *ISOManager) IsDownloading(isoID string) bool {
	mu.Lock()
	defer mu.Unlock()
	return downloadingISOs[isoID]
}

func (m *ISOManager) GetDownloadProgress(isoID string) float64 {
	mu.Lock()
	defer mu.Unlock()
	return downloadProgress[isoID]
}

func (m *ISOManager) GetISO(id string) *model.OSInfo {
	for _, osInfo := range model.OSList {
		if osInfo.ID == id {
			iso := &model.OSInfo{
				ID:                osInfo.ID,
				Name:              osInfo.Name,
				Version:           osInfo.Version,
				Category:          osInfo.Category,
				Size:              osInfo.Size,
				RecommendedVCPU:   osInfo.RecommendedVCPU,
				RecommendedMemory: osInfo.RecommendedMemory,
				MinMemory:         osInfo.MinMemory,
				MinDisk:           osInfo.MinDisk,
			}

			if ISOExists(osInfo.ID) {
				iso.Status = "downloaded"
				iso.Path = GetISOPath(osInfo.ID)
			} else if m.IsDownloading(osInfo.ID) {
				iso.Status = "downloading"
				iso.Progress = m.GetDownloadProgress(osInfo.ID)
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

func (m *ISOManager) GetDownloadedISOs() []model.OSInfo {
	result := make([]model.OSInfo, 0)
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

func (m *ISOManager) ISOExists(isoID string) bool {
	_, err := os.Stat(m.GetISOPath(isoID))
	return err == nil
}
