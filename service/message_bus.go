package service

import (
	"context"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-KVM/common"
)

func PublishVMEvent(eventType, vmID, name, status string) {
	properties := map[string]string{
		"vm_id": vmID,
	}
	if name != "" {
		properties["name"] = name
	}
	if status != "" {
		properties["status"] = status
	}

	_ = publishEvent(eventType, properties)
}

func PublishISOEvent(eventType, isoID, name, progress, errorMsg string) {
	properties := map[string]string{
		"iso_id": isoID,
	}
	if name != "" {
		properties["name"] = name
	}
	if progress != "" {
		properties["progress"] = progress
	}
	if errorMsg != "" {
		properties["error"] = errorMsg
	}

	_ = publishEvent(eventType, properties)
}

func PublishSnapshotEvent(eventType, vmID, snapshotID, name string) {
	properties := map[string]string{
		"vm_id":        vmID,
		"snapshot_id": snapshotID,
	}
	if name != "" {
		properties["name"] = name
	}

	_ = publishEvent(eventType, properties)
}

func publishEvent(eventType string, properties map[string]string) error {
	_, err := external.PublishEventInSocket(context.Background(), common.ServiceName, eventType, properties)
	return err
}