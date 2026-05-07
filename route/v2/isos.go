package v2

import (
	"net/http"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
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
		_ = service.MyService.ISO().DownloadISO(req.ID, nil)
	}()

	return c.JSON(http.StatusAccepted, common.SuccessResponse(map[string]string{"status": "downloading"}))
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
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"status": "completed", "progress": 100}))
}
