package iso

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// resolveDownloadURL 根据 OS ID 解析最新的下载 URL。
// fallbackURL 在解析失败时作为兜底返回。
func resolveDownloadURL(osID, fallbackURL string) (string, error) {
	resolver, ok := osURLResolvers[osID]
	if !ok {
		return fallbackURL, nil
	}
	return resolver(fallbackURL)
}

// osURLResolvers 各发行版的解析函数映射表
var osURLResolvers = map[string]func(fallbackURL string) (string, error){
	"debian-13":       resolveDebianURL,
	"ubuntu-2404":     resolveUbuntuURL,
	"alpine-319":      resolveAlpineURL,
	"freebsd-14":      resolveFreeBSDURL,
	"centos-stream-9": resolveCentOSURL,
	"arch":            resolveArchURL,
}

// fetchAndReadLines 请求 URL 并返回按行分割的文本内容
func fetchAndReadLines(url string) ([]string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s returned status %d", url, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", url, err)
	}

	return strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n"), nil
}

// resolveDebianURL 从 Debian CD 镜像 SHA256SUMS 中解析最新的 netinst ISO 文件名
func resolveDebianURL(fallbackURL string) (string, error) {
	const checksumURL = "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/SHA256SUMS"
	const baseURL = "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/"

	lines, err := fetchAndReadLines(checksumURL)
	if err != nil {
		return fallbackURL, err
	}

	for _, line := range lines {
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			filename := parts[len(parts)-1]
			if strings.Contains(filename, "netinst") && strings.HasSuffix(filename, ".iso") {
				return baseURL + filename, nil
			}
		}
	}

	return fallbackURL, fmt.Errorf("could not find debian netinst ISO in SHA256SUMS")
}

// resolveUbuntuURL 从 Ubuntu releases SHA256SUMS 中解析最新的 desktop ISO 文件名
func resolveUbuntuURL(fallbackURL string) (string, error) {
	const checksumURL = "https://releases.ubuntu.com/24.04/SHA256SUMS"
	const baseURL = "https://releases.ubuntu.com/24.04/"

	lines, err := fetchAndReadLines(checksumURL)
	if err != nil {
		return fallbackURL, err
	}

	var latestFilename string
	for _, line := range lines {
		if strings.Contains(line, "desktop-amd64.iso") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				filename := parts[len(parts)-1]
				filename = strings.TrimPrefix(filename, "*")
				filename = strings.TrimPrefix(filename, " ")
				latestFilename = filename
			}
		}
	}

	if latestFilename != "" {
		return baseURL + latestFilename, nil
	}

	return fallbackURL, fmt.Errorf("could not find ubuntu desktop ISO in SHA256SUMS")
}

// resolveAlpineURL 从 Alpine latest-stable 的 latest-releases.yaml 中解析最新的 standard ISO 文件名
func resolveAlpineURL(fallbackURL string) (string, error) {
	const yamlURL = "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/latest-releases.yaml"
	const baseURL = "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/"

	lines, err := fetchAndReadLines(yamlURL)
	if err != nil {
		return fallbackURL, err
	}

	var flavor, file string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "flavor:") {
			flavor = strings.TrimSpace(strings.TrimPrefix(trimmed, "flavor:"))
		} else if strings.HasPrefix(trimmed, "file:") && flavor == "alpine-standard" {
			file = strings.TrimSpace(strings.TrimPrefix(trimmed, "file:"))
			if strings.HasSuffix(file, ".iso") {
				return baseURL + file, nil
			}
		} else if trimmed == "-" {
			flavor = ""
		}
	}

	return fallbackURL, fmt.Errorf("could not find alpine standard ISO in latest-releases.yaml")
}

// resolveFreeBSDURL 从 FreeBSD 14.4 到 14.9 取最新可用的 disc1 ISO 文件名
func resolveFreeBSDURL(fallbackURL string) (string, error) {
	var latestURL string
	for minor := 4; minor <= 9; minor++ {
		version := fmt.Sprintf("14.%d", minor)
		checksumURL := fmt.Sprintf("https://download.freebsd.org/releases/ISO-IMAGES/%s/CHECKSUM.SHA256-FreeBSD-%s-RELEASE-amd64", version, version)
		baseURL := fmt.Sprintf("https://download.freebsd.org/releases/ISO-IMAGES/%s/", version)

		resp, err := http.Head(checksumURL)
		if err != nil {
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			continue
		}
		resp.Body.Close()

		lines, err := fetchAndReadLines(checksumURL)
		if err != nil {
			continue
		}

		for _, line := range lines {
			if strings.Contains(line, "disc1.iso") {
				idx := strings.Index(line, "(")
				endIdx := strings.Index(line, ")")
				if idx >= 0 && endIdx > idx {
					filename := line[idx+1 : endIdx]
					if strings.HasSuffix(filename, ".iso") {
						latestURL = baseURL + filename
					}
				}
			}
		}
	}

	if latestURL != "" {
		return latestURL, nil
	}
	return fallbackURL, fmt.Errorf("could not find any available FreeBSD 14.x version")
}

// resolveCentOSURL 从 CentOS Stream SHA256SUM 中解析最新的 dvd1 ISO 文件名
func resolveCentOSURL(fallbackURL string) (string, error) {
	const checksumURL = "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/SHA256SUM"
	const baseURL = "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/"

	lines, err := fetchAndReadLines(checksumURL)
	if err != nil {
		return fallbackURL, err
	}

	for _, line := range lines {
		if strings.Contains(line, "dvd1.iso") {
			idx := strings.Index(line, "(")
			endIdx := strings.Index(line, ")")
			if idx >= 0 && endIdx > idx {
				filename := line[idx+1 : endIdx]
				return baseURL + filename, nil
			}
		}
	}

	return fallbackURL, fmt.Errorf("could not find centos stream dvd1 ISO in SHA256SUM")
}

// resolveArchURL 从 Arch Linux sha256sums.txt 中解析最新的 ISO 文件名
func resolveArchURL(fallbackURL string) (string, error) {
	const checksumURL = "https://geo.mirror.pkgbuild.com/iso/latest/sha256sums.txt"
	const baseURL = "https://geo.mirror.pkgbuild.com/iso/latest/"

	lines, err := fetchAndReadLines(checksumURL)
	if err != nil {
		return fallbackURL, err
	}

	for _, line := range lines {
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			filename := parts[len(parts)-1]
			if strings.HasPrefix(filename, "archlinux-") && strings.HasSuffix(filename, ".iso") {
				return baseURL + filename, nil
			}
		}
	}

	return fallbackURL, fmt.Errorf("could not find arch linux ISO in sha256sums.txt")
}
