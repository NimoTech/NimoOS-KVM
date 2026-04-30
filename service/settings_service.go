package service

import (
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
)

type SettingsService struct {
	settings model.Settings
}

func NewSettingsService() *SettingsService {
	return &SettingsService{
		settings: model.Settings{
			StoragePath:     common.DefaultStoragePath,
			NetworkBridge:   common.DefaultNetworkBridge,
			DefaultVCPU:     common.DefaultVCPU,
			DefaultMemory:   common.DefaultMemory,
			Autostart:       false,
			EnableVNC:       true,
		},
	}
}

func (s *SettingsService) GetSettings() model.Settings {
	return s.settings
}

func (s *SettingsService) SaveSettings(req model.SaveSettingsRequest) error {
	s.settings.StoragePath = req.StoragePath
	s.settings.NetworkBridge = req.NetworkBridge
	s.settings.DefaultVCPU = req.DefaultVCPU
	s.settings.DefaultMemory = req.DefaultMemory
	s.settings.Autostart = req.Autostart
	s.settings.EnableVNC = req.EnableVNC

	return nil
}