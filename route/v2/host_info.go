package v2

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/labstack/echo/v4"
)

type HostInfoRoutes struct{}

func NewHostInfoRoutes() *HostInfoRoutes {
	return &HostInfoRoutes{}
}

type HostInfo struct {
	CPUCores          int      `json:"cpuCores"`
	AvailableMemoryMB int      `json:"availableMemoryMB"`
	AvailableDiskGB   int      `json:"availableDiskGB"`
	NetworkInterfaces []string `json:"networkInterfaces"`
	DefaultVCPU       int      `json:"defaultVcpu"`
	DefaultMemory     int      `json:"defaultMemory"`
	DefaultDiskSize   int      `json:"defaultDiskSize"`
}

func (r *HostInfoRoutes) GetHostInfo(c echo.Context) error {
	info := HostInfo{
		CPUCores:          runtime.NumCPU(),
		AvailableMemoryMB: getAvailableMemoryMB(),
		AvailableDiskGB:   getAvailableDiskGB(),
		NetworkInterfaces: getBridgeInterfaces(),
		DefaultVCPU:       config.DefaultVCPU,
		DefaultMemory:     config.DefaultMemory,
		DefaultDiskSize:   config.DefaultDiskSize,
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(info))
}

func getAvailableMemoryMB() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "MemAvailable:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.Atoi(fields[1])
				if err == nil {
					return kb / 1024
				}
			}
		}
	}
	return 0
}

func getAvailableDiskGB() int {
	var stat syscall.Statfs_t
	storagePath := config.StoragePath
	if storagePath == "" {
		storagePath = "/DATA"
	}
	if err := syscall.Statfs(storagePath, &stat); err != nil {
		return 0
	}
	availableBytes := stat.Bavail * uint64(stat.Bsize)
	return int(availableBytes / (1024 * 1024 * 1024))
}

func getBridgeInterfaces() []string {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return nil
	}

	physical := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if name == "lo" {
			continue
		}

		devicePath := fmt.Sprintf("/sys/class/net/%s/device", name)
		if _, err := os.Stat(devicePath); os.IsNotExist(err) {
			continue
		}

		physical = append(physical, name)
	}

	return physical
}
