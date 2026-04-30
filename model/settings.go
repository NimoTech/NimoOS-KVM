package model

type Settings struct {
	StoragePath     string `json:"storagePath"`
	NetworkBridge   string `json:"networkBridge"`
	DefaultVCPU     int    `json:"defaultVcpu"`
	DefaultMemory   int    `json:"defaultMemory"`
	Autostart       bool   `json:"autostart"`
	EnableVNC       bool   `json:"enableVNC"`
}

type SettingsResponse struct {
	Data Settings `json:"data"`
}

type SaveSettingsRequest struct {
	StoragePath     string `json:"storagePath"`
	NetworkBridge   string `json:"networkBridge"`
	DefaultVCPU     int    `json:"defaultVcpu"`
	DefaultMemory   int    `json:"defaultMemory"`
	Autostart       bool   `json:"autostart"`
	EnableVNC       bool   `json:"enableVNC"`
}