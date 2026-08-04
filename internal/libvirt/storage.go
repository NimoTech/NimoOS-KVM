package libvirt

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/libvirt/libvirt-go"
)

func CreateDisk(path string, sizeGB int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	cmd := fmt.Sprintf("qemu-img create -f qcow2 %s %dG", path, sizeGB)
	output, err := RunCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to create disk: %w, output: %s", err, output)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("disk file was not created: %s", path)
	}

	return nil
}

func DeleteDisk(path string) error {
	vmDir := filepath.Dir(path)
	return os.RemoveAll(vmDir)
}

func CreateStoragePool(name, path string) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	xml := fmt.Sprintf(`
<pool type='dir'>
  <name>%s</name>
  <target>
    <path>%s</path>
  </target>
</pool>`, name, path)

	_, err = conn.StoragePoolDefineXML(xml, 0)
	if err != nil {
		return fmt.Errorf("failed to define storage pool: %w", err)
	}

	pool, err := conn.LookupStoragePoolByName(name)
	if err != nil {
		return err
	}

	return pool.Create(0)
}

func GetStoragePool(name string) (*libvirt.StoragePool, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}

	return conn.LookupStoragePoolByName(name)
}

func CreateISODirectory() error {
	isoPath := filepath.Join(config.StoragePath, "isos")
	return os.MkdirAll(isoPath, 0755)
}

func CreateVMDirectory() error {
	vmPath := filepath.Join(config.StoragePath, ".vms")
	return os.MkdirAll(vmPath, 0755)
}

func RunCommand(cmd string) (string, error) {
	output, err := exec.Command("bash", "-c", cmd).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("command failed: %w, output: %s", err, string(output))
	}
	return string(output), nil
}

type qemuImgInfo struct {
	VirtualSize int64 `json:"virtual-size"`
	ActualSize  int64 `json:"actual-size"`
}

func GetDiskUsagePercent(diskPath string, diskSizeGB int) float64 {
	if diskPath == "" || diskSizeGB <= 0 {
		return 0
	}

	if _, err := os.Stat(diskPath); os.IsNotExist(err) {
		return 0
	}

	cmd := fmt.Sprintf("qemu-img info --output json %s", diskPath)
	output, err := RunCommand(cmd)
	if err != nil {
		return 0
	}

	var info qemuImgInfo
	if err := json.Unmarshal([]byte(output), &info); err != nil {
		return 0
	}

	if info.VirtualSize <= 0 {
		return 0
	}

	percent := float64(info.ActualSize) / float64(info.VirtualSize) * 100
	if percent > 100 {
		percent = 100
	}
	if percent < 0 {
		percent = 0
	}

	return percent
}

// GetDiskActualSize returns the disk's actual usage in bytes (actual-size).
// Obtained via qemu-img info, which avoids the percentage conversion and is more precise.
func GetDiskActualSize(diskPath string) int64 {
	if diskPath == "" {
		return 0
	}
	if _, err := os.Stat(diskPath); os.IsNotExist(err) {
		return 0
	}

	cmd := fmt.Sprintf("qemu-img info --output json %s", diskPath)
	output, err := RunCommand(cmd)
	if err != nil {
		return 0
	}

	var info qemuImgInfo
	if err := json.Unmarshal([]byte(output), &info); err != nil {
		return 0
	}

	return info.ActualSize
}
