package iso

import (
	"context"
	"fmt"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"go.uber.org/zap"
)

func PublishProgressEvent(isoID string, percent, downloadedBytes float64) {
	properties := map[string]string{
		"iso_id":     isoID,
		"progress":   fmt.Sprintf("%.2f", percent),
		"downloaded": fmt.Sprintf("%.0f", downloadedBytes),
	}

	if err := publishEvent(common.EventISODownloadProgress, properties); err != nil {
		logger.Error("Failed to publish ISO download progress", zap.Any("error", err))
	}
}

func PublishCompleteEvent(isoID string) {
	properties := map[string]string{
		"iso_id": isoID,
	}

	if err := publishEvent(common.EventISODownloadComplete, properties); err != nil {
		logger.Error("Failed to publish ISO download complete", zap.Any("error", err))
	}
}

func PublishFailedEvent(isoID string, errorMsg string) {
	properties := map[string]string{
		"iso_id": isoID,
		"error":  errorMsg,
	}

	if err := publishEvent(common.EventISODownloadFailed, properties); err != nil {
		logger.Error("Failed to publish ISO download failed", zap.Any("error", err))
	}
}

func publishEvent(eventName string, properties map[string]string) error {
	_, err := external.PublishEventInSocket(context.Background(), common.ServiceName, eventName, properties)
	return err
}
