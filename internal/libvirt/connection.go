package libvirt

import (
	"sync"

	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/libvirt/libvirt-go"
	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"go.uber.org/zap"
)

var (
	connection *libvirt.Connect
	once       sync.Once
)

func GetConnection() (*libvirt.Connect, error) {
	var err error
	once.Do(func() {
		connection, err = libvirt.NewConnect(config.LibvirtURI)
		if err != nil {
			logger.Error("Failed to connect to libvirt", zap.Any("error", err))
		}
	})
	if err != nil {
		return nil, err
	}
	return connection, nil
}

func CloseConnection() {
	if connection != nil {
		connection.Close()
	}
}

func IsConnected() bool {
	if connection == nil {
		return false
	}
	alive, _ := connection.IsAlive()
	return alive
}