package iso

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
	"go.uber.org/zap"
)

func parseSize(size string) int64 {
	size = strings.TrimSpace(size)
	if size == "" {
		return -1
	}

	// Split the string into a numeric part and a unit part
	var numStr string
	var unit string

	// Find the numeric part (including the decimal point)
	i := 0
	for ; i < len(size); i++ {
		c := size[i]
		if (c >= '0' && c <= '9') || c == '.' {
			continue
		}
		break
	}

	if i == 0 {
		// No number found
		return -1
	}

	numStr = strings.TrimSpace(size[:i])
	unit = strings.TrimSpace(size[i:])

	// Parse the number
	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return -1
	}

	// Compute the byte count based on the unit
	switch strings.ToUpper(unit) {
	case "B", "BYTE", "BYTES":
		return int64(num)
	case "KB", "K", "KILOBYTE", "KILOBYTES":
		return int64(num * 1024)
	case "MB", "M", "MEGABYTE", "MEGABYTES":
		return int64(num * 1024 * 1024)
	case "GB", "G", "GIGABYTE", "GIGABYTES":
		return int64(num * 1024 * 1024 * 1024)
	case "TB", "T", "TERABYTE", "TERABYTES":
		return int64(num * 1024 * 1024 * 1024 * 1024)
	default:
		// If the unit wasn't recognized, assume MB
		return int64(num * 1024 * 1024)
	}
}

type Downloader struct {
	ProgressCallback func(percent, downloadedBytes float64)
}

func (d *Downloader) DownloadISO(isoID string) error {
	osInfo := model.GetOSByID(isoID)
	if osInfo == nil || osInfo.DownloadURL == "" {
		return fmt.Errorf("unsupported ISO: %s", isoID)
	}
	url := osInfo.DownloadURL

	// Try to resolve a dynamic URL, falling back to the static URL on failure
	resolvedURL, err := resolveDownloadURL(isoID, osInfo.DownloadURL)
	if err != nil {
		logger.Info("ISO URL resolution failed, using fallback URL",
			zap.String("id", isoID),
			zap.String("fallbackURL", osInfo.DownloadURL),
			zap.Error(err),
		)
	}
	url = resolvedURL

	logger.Info("Starting ISO download", zap.String("id", isoID), zap.String("url", url), zap.String("expectedSize", osInfo.Size))

	isoDir := filepath.Join(config.StoragePath, "isos")
	if err := os.MkdirAll(isoDir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	isoPath := filepath.Join(isoDir, isoID+".iso")
	tmpPath := isoPath + ".tmp"

	// Create an HTTP client that follows redirects
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			logger.Info("Following redirect", zap.String("url", req.URL.String()))
			return nil
		},
	}

	// First try a HEAD request to get the Content-Length
	headResp, err := client.Head(url)
	var contentLength int64 = -1
	if err == nil {
		contentLength = headResp.ContentLength
		headResp.Body.Close()
		logger.Info("HEAD request Content-Length", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
	} else {
		// If HEAD fails, try probing the size with a GET
		gResp, err := client.Get(url)
		if err == nil {
			contentLength = gResp.ContentLength
			gResp.Body.Close()
			logger.Info("GET request Content-Length fallback", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
		}
	}

	// If we still don't have a Content-Length, try parsing it from the config
	if contentLength <= 0 {
		contentLength = parseSize(osInfo.Size)
		if contentLength > 0 {
			logger.Info("ISO download using estimated size from config", zap.String("id", isoID), zap.String("size", osInfo.Size), zap.Int64("bytes", contentLength))
		} else {
			logger.Info("Could not determine ISO size, progress will be unknown", zap.String("id", isoID))
		}
	}

	maxRetries := 10
	var file *os.File
	removeTmp := true
	defer func() {
		if file != nil {
			file.Close()
		}
		if removeTmp {
			os.Remove(tmpPath)
		}
	}()

	totalDownloaded := int64(0)

	for retry := 0; retry < maxRetries; retry++ {
		var localSize int64 = 0
		if fi, err := os.Stat(tmpPath); err == nil {
			localSize = fi.Size()
		}

		if contentLength > 0 && localSize >= contentLength {
			totalDownloaded = localSize
			break
		}

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		rangeActive := false
		if localSize > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", localSize))
			rangeActive = true
			logger.Info("Attempting to resume download", zap.String("id", isoID), zap.Int64("startByte", localSize), zap.Int("retry", retry))
		}

		resp, err := client.Do(req)
		if err != nil {
			logger.Error("ISO download HTTP request failed, retrying...", zap.String("id", isoID), zap.Int("retry", retry), zap.Error(err))
			time.Sleep(3 * time.Second)
			continue
		}

		isPartial := (resp.StatusCode == http.StatusPartialContent)
		if rangeActive && !isPartial {
			logger.Info("Server does not support Range requests, restarting from 0", zap.String("id", isoID), zap.Int("statusCode", resp.StatusCode))
			resp.Body.Close()
			os.Remove(tmpPath)
			localSize = 0

			req, _ = http.NewRequest("GET", url, nil)
			resp, err = client.Do(req)
			if err != nil || resp.StatusCode != http.StatusOK {
				if resp != nil {
					resp.Body.Close()
				}
				logger.Error("ISO download restart from 0 failed", zap.String("id", isoID), zap.Error(err))
				time.Sleep(3 * time.Second)
				continue
			}
		} else if !rangeActive && resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			logger.Error("ISO download HTTP error", zap.String("id", isoID), zap.Int("status", resp.StatusCode))
			time.Sleep(3 * time.Second)
			continue
		} else if rangeActive && isPartial {
			logger.Info("Server accepted Range request, resuming", zap.String("id", isoID), zap.Int64("startByte", localSize))
		}

		if resp.ContentLength > 0 && !rangeActive {
			contentLength = resp.ContentLength
		}

		if localSize > 0 && isPartial {
			file, err = os.OpenFile(tmpPath, os.O_APPEND|os.O_WRONLY, 0644)
		} else {
			file, err = os.Create(tmpPath)
		}
		if err != nil {
			resp.Body.Close()
			return fmt.Errorf("failed to open/create tmp file: %w", err)
		}

		totalDownloaded = localSize
		buf := make([]byte, 1024*1024)
		downloadFailed := false

		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, writeErr := file.Write(buf[:n]); writeErr != nil {
					resp.Body.Close()
					file.Close()
					file = nil
					logger.Error("Failed to write download data", zap.String("id", isoID), zap.Error(writeErr))
					return fmt.Errorf("failed to write data: %w", writeErr)
				}
				totalDownloaded += int64(n)
				downloadedBytes := float64(totalDownloaded)

				if contentLength > 0 {
					progress := float64(totalDownloaded) / float64(contentLength) * 100.0
					if progress > 99.99 {
						progress = 99.99
					}
					if d.ProgressCallback != nil {
						d.ProgressCallback(progress, downloadedBytes)
					}
				} else if d.ProgressCallback != nil {
					d.ProgressCallback(-1, downloadedBytes)
				}
			}

			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				// Core safeguard: if we've already downloaded the full expected size, ignore the
				// read error (e.g. a connection reset on EOF) and treat it as a normal success
				if contentLength > 0 && totalDownloaded >= contentLength {
					logger.Info("Ignoring read error because file is fully downloaded", zap.String("id", isoID), zap.Error(readErr))
					break
				}
				logger.Error("Failed to read download data during transfer", zap.String("id", isoID), zap.Error(readErr))
				downloadFailed = true
				break
			}
		}

		resp.Body.Close()
		file.Close()
		file = nil

		if !downloadFailed {
			break // Download completed successfully, exit the retry loop
		}

		logger.Info("Download interrupted, preparing to retry/resume", zap.String("id", isoID), zap.Int("retry", retry))
		time.Sleep(3 * time.Second)
	}

	logger.Info("ISO download phase finished", zap.String("id", isoID), zap.Int64("totalDownloaded", totalDownloaded))

	if contentLength > 0 && totalDownloaded < contentLength {
		return fmt.Errorf("download incomplete: got %d bytes, expected %d", totalDownloaded, contentLength)
	}

	if err := os.Rename(tmpPath, isoPath); err != nil {
		logger.Error("Failed to rename temp file", zap.String("id", isoID), zap.Error(err))
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	removeTmp = false

	if d.ProgressCallback != nil {
		d.ProgressCallback(100.0, float64(totalDownloaded))
	}

	return nil
}

func GetISOPath(isoID string) string {
	return filepath.Join(config.StoragePath, "isos", isoID+".iso")
}

func GetISOPathWithFallback(isoID string) string {
	newPath := GetISOPath(isoID)
	if _, err := os.Stat(newPath); err == nil {
		return newPath
	}
	oldPath := filepath.Join(common.DefaultStoragePath, "isos", isoID+".iso")
	if _, err := os.Stat(oldPath); err == nil {
		return oldPath
	}
	return newPath
}

func ISOExists(isoID string) bool {
	_, err := os.Stat(GetISOPath(isoID))
	if err == nil {
		return true
	}
	_, err = os.Stat(filepath.Join(common.DefaultStoragePath, "isos", isoID+".iso"))
	return err == nil
}
