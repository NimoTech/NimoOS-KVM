package v2

import (
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
	"net/http"
)

type SettingsRoutes struct{}

func NewSettingsRoutes() *SettingsRoutes {
	return &SettingsRoutes{}
}

func (r *SettingsRoutes) GetSettings(c echo.Context) error {
	settings := service.MyService.Settings().GetSettings()
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": settings}))
}

func (r *SettingsRoutes) UpdateSettings(c echo.Context) error {
	var request model.SaveSettingsRequest
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	if err := service.MyService.Settings().SaveSettings(request); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": request}))
}