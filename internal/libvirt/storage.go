package libvirt

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/libvirt/libvirt-go"
)

func CreateDisk(path string, sizeGB int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	cmd := fmt.Sprintf("qemu-img create -f qcow2 %s %dG", path, sizeGB)
	_, err := runCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to create disk: %w", err)
	}

	return nil
}

func DeleteDisk(path string) error {
	return os.Remove(path)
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
	vmPath := filepath.Join(config.StoragePath, "vms")
	return os.MkdirAll(vmPath, 0755)
}

func runCommand(cmd string) (string, error) {
	return "", nil
}