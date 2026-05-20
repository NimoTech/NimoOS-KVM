package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
)

var (
	mu sync.Mutex
)

func getStoragePath() string {
	return filepath.Join(config.StoragePath, ".storage")
}

func EnsureStorageDir() {
	if err := os.MkdirAll(getStoragePath(), 0755); err != nil {
		return
	}
}

func SaveVMs(vms []model.VM) error {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "vms.json")
	tmpPath := filePath + ".tmp"
	data, err := json.MarshalIndent(vms, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, filePath)
}

func LoadVMs() ([]model.VM, error) {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "vms.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.VM{}, nil
		}
		return nil, err
	}

	var vms []model.VM
	if err := json.Unmarshal(data, &vms); err != nil {
		return nil, err
	}
	return vms, nil
}

func SaveSnapshots(snapshots []model.Snapshot) error {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "snapshots.json")
	data, err := json.MarshalIndent(snapshots, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, data, 0644)
}

func LoadSnapshots() ([]model.Snapshot, error) {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "snapshots.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.Snapshot{}, nil
		}
		return nil, err
	}

	var snapshots []model.Snapshot
	if err := json.Unmarshal(data, &snapshots); err != nil {
		return nil, err
	}
	return snapshots, nil
}

func SaveSettings(settings model.Settings) error {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "settings.json")
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, data, 0644)
}

func LoadSettings() (model.Settings, error) {
	mu.Lock()
	defer mu.Unlock()

	filePath := filepath.Join(getStoragePath(), "settings.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return model.Settings{}, nil
		}
		return model.Settings{}, err
	}

	var settings model.Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return model.Settings{}, err
	}
	return settings, nil
}
