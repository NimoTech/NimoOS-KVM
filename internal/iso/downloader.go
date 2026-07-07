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

	// 将字符串分成数字部分和单位部分
	var numStr string
	var unit string

	// 查找数字部分（包括小数点）
	i := 0
	for ; i < len(size); i++ {
		c := size[i]
		if (c >= '0' && c <= '9') || c == '.' {
			continue
		}
		break
	}

	if i == 0 {
		// 没有找到数字
		return -1
	}

	numStr = strings.TrimSpace(size[:i])
	unit = strings.TrimSpace(size[i:])

	// 解析数字
	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return -1
	}

	// 根据单位计算字节数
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
		// 如果没有识别到单位，假设是 MB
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

	// 尝试解析动态 URL，失败时回退到静态 URL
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

	// 创建HTTP客户端，支持重定向
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			logger.Info("Following redirect", zap.String("url", req.URL.String()))
			return nil
		},
	}

	// 首先尝试HEAD请求获取Content-Length
	headResp, err := client.Head(url)
	var contentLength int64 = -1
	if err == nil {
		contentLength = headResp.ContentLength
		headResp.Body.Close()
		logger.Info("HEAD request Content-Length", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
	} else {
		// 如果 HEAD 失败，尝试以 GET 探测大小
		gResp, err := client.Get(url)
		if err == nil {
			contentLength = gResp.ContentLength
			gResp.Body.Close()
			logger.Info("GET request Content-Length fallback", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
		}
	}

	// 如果仍然没有Content-Length，尝试从配置中解析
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
				// 核心防护逻辑：若已下载完期望大小的全部数据，即使读取抛错（如 EOF 时的连接重置），也忽略并正常视为成功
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
			break // 成功下载完毕，跳出重试循环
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
