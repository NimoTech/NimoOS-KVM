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
	"github.com/NimoTech/NimoOS-KVM/internal/libvirt"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
)

type SettingsRoutes struct{}

func NewSettingsRoutes() *SettingsRoutes {
	return &SettingsRoutes{}
}

func (r *SettingsRoutes) GetSettings(c echo.Context) error {
	settings := service.MyService.Settings().GetSettings()
	uefi := libvirt.GetUEFIStatus()
	info := map[string]interface{}{
		"storagePath":          settings.StoragePath,
		"defaultVcpu":          settings.DefaultVCPU,
		"defaultMemory":        settings.DefaultMemory,
		"autostart":            settings.Autostart,
		"cpuCores":             runtime.NumCPU(),
		"availableMemoryMB":    getAvailableMemoryMB(),
		"availableDiskGB":      getAvailableDiskGB(),
		"networkInterfaces":    getBridgeInterfaces(),
		"defaultDiskSize":      config.DefaultDiskSize,
		// uefiAvailable is false when the host has no usable UEFI firmware;
		// uefi carries the reason, error code and missing files so the UI
		// can grey out the UEFI option and say why.
		"uefiAvailable":        uefi.Available,
		"uefi":                 uefi,
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(info))
}

func (r *SettingsRoutes) UpdateSettings(c echo.Context) error {
	var request model.SaveSettingsRequest
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	if err := service.MyService.Settings().SaveSettings(request); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": request}))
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
