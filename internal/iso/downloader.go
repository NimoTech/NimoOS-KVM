package iso

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/NimoTech/NimoOS-KVM/common"
)

type Downloader struct {
	ProgressCallback func(progress int)
}

var isoDownloadURLs = map[string]string{
	"debian-12":       "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.4.0-amd64-netinst.iso",
	"ubuntu-2404":     "https://releases.ubuntu.com/24.04/ubuntu-24.04.1-desktop-amd64.iso",
	"centos-stream-9": "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/CentOS-Stream-9-latest-x86_64-dvd1.iso",
	"alpine-319":      "https://dl-cdn.alpinelinux.org/alpine/v3.19/releases/x86_64/alpine-standard-3.19.1-x86_64.iso",
	"freebsd-14":      "https://download.freebsd.org/releases/amd64/14.0-RELEASE/FreeBSD-14.0-RELEASE-amd64-dvd1.iso",
	"arch":            "https://geo.mirror.pkgbuild.com/iso/2024.04.01/archlinux-2024.04.01-x86_64.iso",
}

func (d *Downloader) DownloadISO(isoID string) error {
	url, ok := isoDownloadURLs[isoID]
	if !ok {
		return fmt.Errorf("unsupported ISO: %s", isoID)
	}

	isoPath := filepath.Join(common.DefaultStoragePath, "isos", isoID+".iso")

	if err := os.MkdirAll(filepath.Dir(isoPath), 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("failed to download ISO: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	file, err := os.Create(isoPath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	contentLength := resp.ContentLength
	if contentLength <= 0 {
		contentLength = 1024 * 1024 * 1024
	}

	buf := make([]byte, 1024*1024)
	totalDownloaded := int64(0)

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
		progress := int((totalDownloaded * 100) / contentLength)

		if d.ProgressCallback != nil {
			d.ProgressCallback(progress)
		}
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
