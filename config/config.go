package config

type AppSettings struct {
	LogPath     string
	LogSaveName string
	LogFileExt  string
}

var (
	RuntimePath     string
	KVMPort         int
	LibvirtURI      string
	StoragePath     string
	NetworkBridge   string
	DefaultVCPU     int
	DefaultMemory   int
	DefaultDiskSize int
	VirtioWinISOPath string
	AppLogSettings  AppSettings
)