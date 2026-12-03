package config

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/NimoTech/NimoOS-Common/utils/constants"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/spf13/viper"
)

func Init() {
	viper.SetConfigName("nimoos-kvm.conf")
	viper.SetConfigType("ini")
	viper.AddConfigPath(constants.DefaultConfigPath)

	viper.SetDefault("kvm.port", 8080)
	viper.SetDefault("kvm.libvirt_uri", "qemu:///system")
	viper.SetDefault("kvm.storage_path", common.DefaultStoragePath)
	viper.SetDefault("kvm.network_bridge", common.DefaultNetworkBridge)
	viper.SetDefault("kvm.default_vcpu", common.DefaultVCPU)
	viper.SetDefault("kvm.default_memory", common.DefaultMemory)
	viper.SetDefault("kvm.default_disk_size", common.DefaultDiskSize)
	viper.SetDefault("kvm.virtio_win_iso_path", "/DATA/KVM/virtio-win/virtio-win.iso")
	viper.SetDefault("kvm.firmware_files", "auto")

	viper.SetDefault("log.LogPath", constants.DefaultLogPath)
	viper.SetDefault("log.LogSaveName", "kvm")
	viper.SetDefault("log.LogFileExt", "log")

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			fmt.Printf("failed to read config: %v\n", err)
		}
	}

	RuntimePath = constants.DefaultRuntimePath
	KVMPort = viper.GetInt("kvm.port")
	LibvirtURI = viper.GetString("kvm.libvirt_uri")
	StoragePath = viper.GetString("kvm.storage_path")
	NetworkBridge = viper.GetString("kvm.network_bridge")
	DefaultVCPU = viper.GetInt("kvm.default_vcpu")
	DefaultMemory = viper.GetInt("kvm.default_memory")
	DefaultDiskSize = viper.GetInt("kvm.default_disk_size")
	VirtioWinISOPath = viper.GetString("kvm.virtio_win_iso_path")
	FirmwareFiles = viper.GetString("kvm.firmware_files")

	AppLogSettings.LogPath = viper.GetString("log.LogPath")
	AppLogSettings.LogSaveName = viper.GetString("log.LogSaveName")
	AppLogSettings.LogFileExt = viper.GetString("log.LogFileExt")

	loadOSList()
}

func loadOSList() {
	data, err := os.ReadFile("/etc/nimoos/os.json")
	if err != nil {
		fmt.Printf("WARNING: could not load os.json: %v\n", err)
		return
	}

	var osList []model.OS
	if err := json.Unmarshal(data, &osList); err != nil {
		fmt.Printf("WARNING: could not parse os.json: %v\n", err)
		return
	}

	model.SetOSList(osList)
	fmt.Printf("Loaded %d OS definitions from config\n", len(osList))
}
