package service

import (
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/storage"
)

type SettingsService struct {
	settings model.Settings
}

func NewSettingsService() *SettingsService {
	service := &SettingsService{}
	service.loadSettings()
	return service
}

// loadSettings:
// 1. settings.json exists → use it (highest priority)
// 2. settings.json missing → use config.* which was loaded from /etc/nimoos/nimoos-kvm.conf (or viper defaults)
func (s *SettingsService) loadSettings() {
	loaded, err := storage.LoadSettings()
	if err != nil || loaded.StoragePath == "" {
		s.settings = model.Settings{
			StoragePath:   config.StoragePath,
			DefaultVCPU:   config.DefaultVCPU,
			DefaultMemory: config.DefaultMemory,
			Autostart:     false,
		}
	} else {
		s.settings = loaded
	}

	// Sync to runtime config for all code paths
	config.StoragePath = s.settings.StoragePath
	config.DefaultVCPU = s.settings.DefaultVCPU
	config.DefaultMemory = s.settings.DefaultMemory
}

func (s *SettingsService) GetSettings() model.Settings {
	return s.settings
}

func (s *SettingsService) SaveSettings(req model.SaveSettingsRequest) error {
	if req.StoragePath != "" {
		s.settings.StoragePath = req.StoragePath
	}
	if req.DefaultVCPU > 0 {
		s.settings.DefaultVCPU = req.DefaultVCPU
	}
	if req.DefaultMemory > 0 {
		s.settings.DefaultMemory = req.DefaultMemory
	}
	s.settings.Autostart = req.Autostart

	config.StoragePath = s.settings.StoragePath
	config.DefaultVCPU = s.settings.DefaultVCPU
	config.DefaultMemory = s.settings.DefaultMemory

	return storage.SaveSettings(s.settings)
}
