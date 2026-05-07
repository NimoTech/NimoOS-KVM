package service

import (
	"crypto/ecdsa"
	"time"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-KVM/codegen/message_bus"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/iso"
)

var MyService Services

type Services interface {
	VM() *VMService
	ISO() *iso.ISOManager
	Settings() *SettingsService
	Snapshot() *SnapshotService
	Gateway() external.ManagementService
	MessageBus() *message_bus.ClientWithResponses
}

func NewService() (Services, error) {
	gatewayManagement, err := external.NewManagementService(config.RuntimePath)
	if err != nil {
		return nil, err
	}

	vmService := NewVMService()

	// Disable VM state sync for now (requires libvirt)
	// go startVMStateSync(vmService)

	return &store{
		vm:       vmService,
		iso:      iso.NewISOManager(),
		settings: NewSettingsService(),
		snapshot: NewSnapshotService(),
		gateway:  gatewayManagement,
	}, nil
}

func startVMStateSync(vmService *VMService) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		_ = vmService.RefreshVMStates()
	}
}

type store struct {
	vm       *VMService
	iso      *iso.ISOManager
	settings *SettingsService
	snapshot *SnapshotService
	gateway  external.ManagementService
}

func (s *store) VM() *VMService {
	return s.vm
}

func (s *store) ISO() *iso.ISOManager {
	return s.iso
}

func (s *store) Settings() *SettingsService {
	return s.settings
}

func (s *store) Snapshot() *SnapshotService {
	return s.snapshot
}

func (s *store) Gateway() external.ManagementService {
	return s.gateway
}

func (s *store) MessageBus() *message_bus.ClientWithResponses {
	client, _ := message_bus.NewClientWithResponses("", func(c *message_bus.Client) error {
		messageBusAddress, err := external.GetMessageBusAddress(config.RuntimePath)
		if err != nil {
			c.Server = "message bus address not found"
			return nil
		}
		c.Server = messageBusAddress
		return nil
	})
	return client
}

func GetPublicKey() func() (*ecdsa.PublicKey, error) {
	return func() (*ecdsa.PublicKey, error) {
		return external.GetPublicKey(config.RuntimePath)
	}
}
