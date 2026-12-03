package config

type AppSettings struct {
	LogPath     string
	LogSaveName string
	LogFileExt  string
}

var (
	RuntimePath      string
	KVMPort          int
	LibvirtURI       string
	StoragePath      string
	NetworkBridge    string
	DefaultVCPU      int
	DefaultMemory    int
	DefaultDiskSize  int
	VirtioWinISOPath string
	// FirmwareFiles says whether the UEFI firmware files the libvirt daemon
	// uses are visible to this service: "auto" (decide from the connection
	// URI), "local" (they are, e.g. a shared /usr/share/OVMF or ssh to this
	// machine) or "remote" (they are not, e.g. a daemon in a container with
	// its own filesystem).
	FirmwareFiles  string
	AppLogSettings AppSettings
)
