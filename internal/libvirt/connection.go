package libvirt

import (
	"sync"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/libvirt/libvirt-go"
	"go.uber.org/zap"
)

var (
	connection *libvirt.Connect
	mu         sync.Mutex
	eventOnce  sync.Once
)

func InitEventLoop() {
	eventOnce.Do(func() {
		if err := libvirt.EventRegisterDefaultImpl(); err != nil {
			logger.Error("Failed to register libvirt event implementation", zap.Error(err))
			return
		}
		go func() {
			for {
				if err := libvirt.EventRunDefaultImpl(); err != nil {
					logger.Info("libvirt event loop exited", zap.Error(err))
					break
				}
			}
		}()
		logger.Info("libvirt event loop started")
	})
}

func GetConnection() (*libvirt.Connect, error) {
	InitEventLoop()

	mu.Lock()
	defer mu.Unlock()

	if connection != nil {
		alive, _ := connection.IsAlive()
		if alive {
			return connection, nil
		}
		logger.Info("libvirt connection lost, reconnecting")
		if connection != nil {
			connection.Close()
		}
		connection = nil
	}

	var err error
	connection, err = libvirt.NewConnect(config.LibvirtURI)
	if err != nil {
		logger.Error("Failed to connect to libvirt", zap.Any("error", err))
		return nil, err
	}
	return connection, nil
}

func CloseConnection() {
	mu.Lock()
	defer mu.Unlock()
	if connection != nil {
		connection.Close()
		connection = nil
	}
}

func IsConnected() bool {
	mu.Lock()
	defer mu.Unlock()
	if connection == nil {
		return false
	}
	alive, _ := connection.IsAlive()
	return alive
}
