package iso

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
	"go.uber.org/zap"
)

func parseSize(size string) int64 {
	size = strings.TrimSpace(size)
	if size == "" {
		return -1
	}
	space := strings.LastIndexAny(size, "0123456789.")
	if space < 0 {
		return -1
	}
	numStr := strings.TrimSpace(size[:space+1])
	unit := strings.TrimSpace(size[space+1:])

	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return -1
	}

	switch strings.ToUpper(unit) {
	case "B":
		return int64(num)
	case "KB", "K":
		return int64(num * 1024)
	case "MB", "M":
		return int64(num * 1024 * 1024)
	case "GB", "G":
		return int64(num * 1024 * 1024 * 1024)
	case "TB", "T":
		return int64(num * 1024 * 1024 * 1024 * 1024)
	default:
		return -1
	}
}

type Downloader struct {
	ProgressCallback func(progress int)
}

func (d *Downloader) DownloadISO(isoID string) error {
	osInfo := model.GetOSByID(isoID)
	if osInfo == nil || osInfo.DownloadURL == "" {
		return fmt.Errorf("unsupported ISO: %s", isoID)
	}
	url := osInfo.DownloadURL

	isoDir := filepath.Join(common.DefaultStoragePath, "isos")
	if err := os.MkdirAll(isoDir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	isoPath := filepath.Join(isoDir, isoID+".iso")
	tmpPath := isoPath + ".tmp"

	os.Remove(tmpPath)

	headResp, err := http.Head(url)
	var contentLength int64 = -1
	if err == nil {
		contentLength = headResp.ContentLength
		headResp.Body.Close()
	}

	resp, err := http.Get(url)
	if err != nil {
		logger.Error("ISO download HTTP get failed", zap.String("id", isoID), zap.String("url", url), zap.Error(err))
		return fmt.Errorf("failed to download ISO: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		logger.Error("ISO download HTTP error", zap.String("id", isoID), zap.String("url", url), zap.Int("status", resp.StatusCode))
		return fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	if contentLength <= 0 {
		contentLength = resp.ContentLength
	}

	if contentLength <= 0 {
		contentLength = parseSize(osInfo.Size)
		if contentLength > 0 {
			logger.Info("ISO download using estimated size from config", zap.String("id", isoID), zap.String("size", osInfo.Size), zap.Int64("bytes", contentLength))
		}
	}

	file, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}

	removeTmp := true
	defer func() {
		file.Close()
		if removeTmp {
			os.Remove(tmpPath)
		}
	}()

	buf := make([]byte, 1024*1024)
	totalDownloaded := int64(0)
	lastReported := -1

	for {
		n, err := resp.Body.Read(buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read data: %w", err)
		}

		if _, err := file.Write(buf[:n]); err != nil {
			return fmt.Errorf("failed to write data: %w", err)
		}

		totalDownloaded += int64(n)

		if contentLength > 0 {
			progress := int((totalDownloaded * 100) / contentLength)
			if progress > 99 {
				progress = 99
			}
			if progress != lastReported && d.ProgressCallback != nil {
				lastReported = progress
				d.ProgressCallback(progress)
			}
		} else if d.ProgressCallback != nil && lastReported == -1 {
			lastReported = 0
			d.ProgressCallback(-1)
		}
	}

	file.Close()
	file = nil

	if err := os.Rename(tmpPath, isoPath); err != nil {
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	removeTmp = false

	if contentLength > 0 && resp.ContentLength > 0 {
		if fi, err := os.Stat(isoPath); err == nil && fi.Size() != contentLength {
			os.Remove(isoPath)
			return fmt.Errorf("downloaded file size %d does not match expected %d", fi.Size(), contentLength)
		}
	}

	if d.ProgressCallback != nil {
		d.ProgressCallback(100)
	}

	return nil
}

func GetISOPath(isoID string) string {
	return filepath.Join(common.DefaultStoragePath, "isos", isoID+".iso")
}

func ISOExists(isoID string) bool {
	_, err := os.Stat(GetISOPath(isoID))
	return err == nil
}
