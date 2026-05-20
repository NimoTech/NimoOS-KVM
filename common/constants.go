package common

import "github.com/NimoTech/NimoOS-KVM/codegen/message_bus"

const (
	Version              = "0.1.0"
	ServiceName          = "kvm"
	DefaultStoragePath   = "/DATA/KVM"
	DefaultNetworkBridge = "virbr0"
	DefaultVCPU          = 2
	DefaultMemory        = 2048
	DefaultDiskSize      = 20

	// VM Events
	EventVMCreated          = ServiceName + ":vm_created"
	EventVMDeleted          = ServiceName + ":vm_deleted"
	EventVMStarted          = ServiceName + ":vm_started"
	EventVMStopped          = ServiceName + ":vm_stopped"
	EventVMPaused           = ServiceName + ":vm_paused"
	EventVMResumed          = ServiceName + ":vm_resumed"
	EventVMAutostartChanged = ServiceName + ":vm_autostart_changed"

	// ISO Events
	EventISODownloadProgress = ServiceName + ":iso_download_progress"
	EventISODownloadComplete = ServiceName + ":iso_download_complete"
	EventISODownloadFailed   = ServiceName + ":iso_download_failed"

	// Snapshot Events
	EventSnapshotCreated  = ServiceName + ":snapshot_created"
	EventSnapshotDeleted  = ServiceName + ":snapshot_deleted"
	EventSnapshotRestored = ServiceName + ":snapshot_restored"
)

var EventTypes = map[string]map[string]message_bus.EventType{
	"vm": {
		"create": {
			Name:     EventVMCreated,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"start": {
			Name:     EventVMStarted,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
			},
		},
		"stop": {
			Name:     EventVMStopped,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
			},
		},
		"pause": {
			Name:     EventVMPaused,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"resume": {
			Name:     EventVMResumed,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "name"},
				{Name: "status"},
			},
		},
		"delete": {
			Name:     EventVMDeleted,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
			},
		},
	},
	"iso": {
		"download_progress": {
			Name:     EventISODownloadProgress,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "iso_id"},
				{Name: "name"},
				{Name: "progress"},
			},
		},
		"download_complete": {
			Name:     EventISODownloadComplete,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "iso_id"},
				{Name: "name"},
			},
		},
		"download_failed": {
			Name:     EventISODownloadFailed,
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
			Name:     EventSnapshotCreated,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
				{Name: "name"},
			},
		},
		"delete": {
			Name:     EventSnapshotDeleted,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
			},
		},
		"restore": {
			Name:     EventSnapshotRestored,
			SourceID: ServiceName,
			PropertyTypeList: []message_bus.PropertyType{
				{Name: "vm_id"},
				{Name: "snapshot_id"},
			},
		},
	},
}
