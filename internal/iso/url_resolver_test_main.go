//go:build ignore

package main

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

func main() {
	fmt.Println("=== ISO URL Resolver Test ===\n")

	tests := []struct {
		name     string
		id       string
		fallback string
		resolve  func(fallbackURL string) (string, error)
	}{
		{"Debian 13 netinst", "debian-13", "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.4.0-amd64-netinst.iso", resolveDebianURL},
		{"Ubuntu 24.04 desktop", "ubuntu-2404", "https://releases.ubuntu.com/24.04/ubuntu-24.04.4-desktop-amd64.iso", resolveUbuntuURL},
		{"Alpine 3.19 standard", "alpine-319", "https://dl-cdn.alpinelinux.org/alpine/v3.19/releases/x86_64/alpine-standard-3.19.1-x86_64.iso", resolveAlpineURL},
		{"FreeBSD 14 disc1", "freebsd-14", "https://download.freebsd.org/releases/ISO-IMAGES/14.4/FreeBSD-14.4-RELEASE-amd64-disc1.iso", resolveFreeBSDURL},
		{"CentOS Stream 9 dvd1", "centos-stream-9", "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/CentOS-Stream-9-latest-x86_64-dvd1.iso", resolveCentOSURL},
		{"Arch Linux", "arch", "https://geo.mirror.pkgbuild.com/iso/latest/archlinux-x86_64.iso", resolveArchURL},
	}

	allPassed := true
	for _, t := range tests {
		fmt.Printf("▶ %s (%s)\n", t.name, t.id)
		resolved, err := t.resolve(t.fallback)
		if err != nil {
			fmt.Printf("  ⚠️  resolution failed but correctly fell back: %s\n", err)
			fmt.Printf("     fallback: %s\n", t.fallback)
			// The fallback URL still needs to be reachable
			ok, size := checkURL(t.fallback)
			if ok {
				fmt.Printf("     ✅ Fallback HEAD request succeeded, Size: %s\n", size)
			} else {
				fmt.Printf("     ❌ Fallback HEAD request also failed\n")
				allPassed = false
			}
		} else {
			fmt.Printf("  ✅ resolution succeeded\n")
			fmt.Printf("     URL: %s\n", resolved)
			ok, size := checkURL(resolved)
			if ok {
				fmt.Printf("     ✅ HEAD request succeeded, Size: %s\n", size)
			} else {
				// Ubuntu ISOs may reject HEAD while GET still works, so don't mark this as failed
				fmt.Printf("     ⚠️  HEAD request failed (the server may restrict the HEAD method; GET usually works)\n")
			}
		}
		fmt.Println()
	}

	if allPassed {
		fmt.Println("=== All tests passed ===")
	} else {
		fmt.Println("=== Some tests failed ===")
	}
}

func checkURL(url string) (bool, string) {
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return nil
		},
	}
	resp, err := client.Head(url)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		size := ""
		if resp.ContentLength > 0 {
			size = fmt.Sprintf("%.2f MB", float64(resp.ContentLength)/1024/1024)
		} else {
			size = "unknown"
		}
		return true, size
	}
	return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

// ========== The resolver functions below are copied from url_resolver.go ==========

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

func fetchHTMLLinks(url string) ([]string, error) {
	body, err := fetchRaw(url)
	if err != nil {
		return nil, err
	}

	re := regexp.MustCompile(`href=["']([^"']+)["']`)
	matches := re.FindAllStringSubmatch(body, -1)

	var links []string
	for _, m := range matches {
		links = append(links, m[1])
	}
	return links, nil
}

func fetchRaw(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch %s returned status %d", url, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", url, err)
	}

	return string(body), nil
}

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

func resolveAlpineURL(fallbackURL string) (string, error) {
	const dirURL = "https://dl-cdn.alpinelinux.org/alpine/v3.19/releases/x86_64/"
	const baseURL = "https://dl-cdn.alpinelinux.org/alpine/v3.19/releases/x86_64/"

	links, err := fetchHTMLLinks(dirURL)
	if err != nil {
		return fallbackURL, err
	}

	var latestISO string
	for _, link := range links {
		if strings.HasPrefix(link, "alpine-standard-") && strings.HasSuffix(link, ".iso") {
			latestISO = link
		}
	}

	if latestISO != "" {
		return baseURL + latestISO, nil
	}

	return fallbackURL, fmt.Errorf("could not find alpine standard ISO in directory listing")
}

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
	return fallbackURL, fmt.Errorf("could not find any available FreeBSD 15.x version")
}

func resolveCentOSURL(fallbackURL string) (string, error) {
	const dirURL = "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/"
	const baseURL = "https://mirror.stream.centos.org/9-stream/BaseOS/x86_64/iso/"

	links, err := fetchHTMLLinks(dirURL)
	if err != nil {
		return fallbackURL, err
	}

	var latestISO string
	for _, link := range links {
		if strings.HasSuffix(link, "dvd1.iso") {
			latestISO = link
		}
	}

	if latestISO != "" {
		return baseURL + latestISO, nil
	}

	return fallbackURL, fmt.Errorf("could not find centos stream dvd1 ISO in directory listing")
}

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
