package common

import "github.com/NimoTech/NimoOS-KVM/codegen/message_bus"

const (
	Version           = "0.1.0"
	ServiceName       = "kvm"
	DefaultStoragePath = "/DATA/KVM"
	DefaultNetworkBridge = "virbr0"
	DefaultVCPU = 1
	DefaultMemory = 1024
	DefaultDiskSize = 10
)

var EventTypes = map[string]map[string]message_bus.EventType{
	"vm": {
		"create": {
			Name:     ServiceName + ":vm_created",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"start": {
			Name:     ServiceName + ":vm_started",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
			},
		},
		"stop": {
			Name:     ServiceName + ":vm_stopped",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
			},
		},
		"pause": {
			Name:     ServiceName + ":vm_paused",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"resume": {
			Name:     ServiceName + ":vm_resumed",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"delete": {
			Name:     ServiceName + ":vm_deleted",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
			},
		},
	},
	"iso": {
		"download_progress": {
			Name:     ServiceName + ":iso_download_progress",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "iso_id"},
				{Name: "name"},
				{Name: "progress"},
			},
		},
		"download_complete": {
			Name:     ServiceName + ":iso_download_complete",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "iso_id"},
				{Name: "name"},
			},
		},
		"download_failed": {
			Name:     ServiceName + ":iso_download_failed",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "iso_id"},
				{Name: "name"},
				{Name: "error"},
			},
		},
	},
	"snapshot": {
		"create": {
			Name:     ServiceName + ":snapshot_created",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
				{Name: "name"},
			},
		},
		"delete": {
			Name:     ServiceName + ":snapshot_deleted",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
			},
		},
		"restore": {
			Name:     ServiceName + ":snapshot_restored",
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
			},
		},
	},
}