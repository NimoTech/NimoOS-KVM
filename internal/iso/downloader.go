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

	os.Remove(tmpPath)

	// 首先尝试HEAD请求获取Content-Length
	headResp, err := http.Head(url)
	var contentLength int64 = -1
	if err == nil {
		contentLength = headResp.ContentLength
		headResp.Body.Close()
		logger.Info("HEAD request Content-Length", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
	}

	// 创建HTTP客户端，支持重定向
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			logger.Info("Following redirect", zap.String("url", req.URL.String()))
			return nil
		},
	}

	resp, err := client.Get(url)
	if err != nil {
		logger.Error("ISO download HTTP get failed", zap.String("id", isoID), zap.String("url", url), zap.Error(err))
		return fmt.Errorf("failed to download ISO: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		logger.Error("ISO download HTTP error", zap.String("id", isoID), zap.String("url", url), zap.Int("status", resp.StatusCode))
		return fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	// 优先使用GET响应的Content-Length
	if resp.ContentLength > 0 {
		contentLength = resp.ContentLength
		logger.Info("Using GET Content-Length", zap.String("id", isoID), zap.Int64("contentLength", contentLength))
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

	for {
		n, err := resp.Body.Read(buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			logger.Error("Failed to read download data", zap.String("id", isoID), zap.Error(err))
			return fmt.Errorf("failed to read data: %w", err)
		}

		if _, err := file.Write(buf[:n]); err != nil {
			logger.Error("Failed to write download data", zap.String("id", isoID), zap.Error(err))
			return fmt.Errorf("failed to write data: %w", err)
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

	file.Close()
	file = nil

	logger.Info("ISO download completed", zap.String("id", isoID), zap.Int64("totalDownloaded", totalDownloaded))

	if err := os.Rename(tmpPath, isoPath); err != nil {
		logger.Error("Failed to rename temp file", zap.String("id", isoID), zap.Error(err))
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	removeTmp = false

	// 验证下载的文件大小
	if contentLength > 0 {
		if fi, err := os.Stat(isoPath); err == nil {
			if fi.Size() != contentLength {
				logger.Info("Downloaded file size mismatch", zap.String("id", isoID), zap.Int64("downloaded", fi.Size()), zap.Int64("expected", contentLength))
				// 不要因为大小不匹配而删除文件，有时候服务器返回的Content-Length不准确
			} else {
				logger.Info("Downloaded file size verified", zap.String("id", isoID), zap.Int64("size", fi.Size()))
			}
		}
	}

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
