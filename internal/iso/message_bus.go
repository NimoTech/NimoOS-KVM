package iso

import (
	"fmt"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"go.uber.org/zap"
)

const (
	SourceID       = "nimoos.kvm"
	EventProgress  = "iso.download.progress"
	EventComplete  = "iso.download.complete"
	EventFailed    = "iso.download.failed"
)

func PublishProgressEvent(isoID string, progress int) {
	properties := map[string]string{
		"iso_id":   isoID,
		"progress": fmt.Sprintf("%d", progress),
	}

	if err := publishEvent(EventProgress, properties); err != nil {
		logger.Error("Failed to publish ISO download progress", zap.Any("error", err))
	}
}

func PublishCompleteEvent(isoID string) {
	properties := map[string]string{
		"iso_id": isoID,
	}

	if err := publishEvent(EventComplete, properties); err != nil {
		logger.Error("Failed to publish ISO download complete", zap.Any("error", err))
	}
}

func PublishFailedEvent(isoID string, errorMsg string) {
	properties := map[string]string{
		"iso_id": isoID,
		"error":  errorMsg,
	}

	if err := publishEvent(EventFailed, properties); err != nil {
		logger.Error("Failed to publish ISO download failed", zap.Any("error", err))
	}
}

func publishEvent(eventName string, properties map[string]string) error {
	_, err := external.PublishEventInSocket(nil, SourceID, eventName, properties)
	return err
}