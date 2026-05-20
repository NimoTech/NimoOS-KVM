package model

type Settings struct {
	StoragePath   string `json:"storagePath"`
	DefaultVCPU   int    `json:"defaultVcpu"`
	DefaultMemory int    `json:"defaultMemory"`
	Autostart     bool   `json:"autostart"`
}

type SaveSettingsRequest struct {
	StoragePath   string `json:"storagePath"`
	DefaultVCPU   int    `json:"defaultVcpu"`
	DefaultMemory int    `json:"defaultMemory"`
	Autostart     bool   `json:"autostart"`
}