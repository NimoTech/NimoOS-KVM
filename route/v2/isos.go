package v2

import (
	"net/http"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

type ISORoutes struct{}

func NewISORoutes() *ISORoutes {
	return &ISORoutes{}
}

func (r *ISORoutes) GetISOs(c echo.Context) error {
	isos := service.MyService.ISO().GetAllISOs()
	return c.JSON(http.StatusOK, common.SuccessResponse(isos))
}

func (r *ISORoutes) GetISO(c echo.Context) error {
	id := c.Param("id")
	iso := service.MyService.ISO().GetISO(id)
	if iso == nil {
		return c.JSON(http.StatusNotFound, common.ErrorResponse("ISO not found"))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": iso}))
}

func (r *ISORoutes) DownloadISO(c echo.Context) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse("invalid request body"))
	}

	if req.ID == "" {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse("missing iso id"))
	}

	go func() {
		if err := service.MyService.ISO().DownloadISO(req.ID, nil); err != nil {
			if err == common.ErrISOAlreadyDownloaded || err == common.ErrISODownloading {
				logger.Info("ISO download skipped", zap.String("id", req.ID), zap.Error(err))
			} else {
				logger.Error("ISO download failed", zap.String("id", req.ID), zap.Error(err))
			}
		}
	}()

	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "downloading"}))
}

func (r *ISORoutes) DeleteISO(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.ISO().DeleteISO(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(nil))
}

func (r *ISORoutes) GetISODownloadProgress(c echo.Context) error {
	id := c.Param("id")
	if service.MyService.ISO().IsDownloading(id) {
		progress := service.MyService.ISO().GetDownloadProgress(id)
		return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"status": "downloading", "progress": progress}))
	}
	if service.MyService.ISO().ISOExists(id) {
		return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"status": "completed", "progress": 100}))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"status": "available", "progress": 0}))
}
