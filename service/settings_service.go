package service

import (
	"github.com/NimoTech/NimoOS-KVM/common"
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

func (s *SettingsService) loadSettings() {
	loadedSettings, err := storage.LoadSettings()
	if err != nil || loadedSettings.StoragePath == "" {
		s.settings = model.Settings{
			StoragePath:     common.DefaultStoragePath,
			NetworkBridge:   common.DefaultNetworkBridge,
			DefaultVCPU:     common.DefaultVCPU,
			DefaultMemory:   common.DefaultMemory,
			Autostart:       false,
			EnableVNC:       true,
		}
		return
	}
	s.settings = loadedSettings
}

func (s *SettingsService) GetSettings() model.Settings {
	return s.settings
}

func (s *SettingsService) SaveSettings(req model.SaveSettingsRequest) error {
	if req.StoragePath != "" {
		s.settings.StoragePath = req.StoragePath
	}
	if req.NetworkBridge != "" {
		s.settings.NetworkBridge = req.NetworkBridge
	}
	if req.DefaultVCPU > 0 {
		s.settings.DefaultVCPU = req.DefaultVCPU
	}
	if req.DefaultMemory > 0 {
		s.settings.DefaultMemory = req.DefaultMemory
	}
	s.settings.Autostart = req.Autostart
	s.settings.EnableVNC = req.EnableVNC

	return storage.SaveSettings(s.settings)
}