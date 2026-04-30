package v2

import (
	"net/http"

	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
)

type ISORoutes struct{}

func NewISORoutes() *ISORoutes {
	return &ISORoutes{}
}

func (r *ISORoutes) GetISOs(c echo.Context) error {
	isos := service.MyService.ISO().GetAllISOs()
	return c.JSON(http.StatusOK, isos)
}

func (r *ISORoutes) GetISO(c echo.Context) error {
	id := c.Param("id")
	isos := service.MyService.ISO().GetAllISOs()
	for _, iso := range isos {
		if iso.ID == id {
			return c.JSON(http.StatusOK, iso)
		}
	}
	return c.JSON(http.StatusNotFound, map[string]string{"error": "ISO not found"})
}

func (r *ISORoutes) DownloadISO(c echo.Context) error {
	isoID := c.QueryParam("id")
	if isoID == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "missing iso id"})
	}

	go func() {
		_ = service.MyService.ISO().DownloadISO(isoID, nil)
	}()

	return c.JSON(http.StatusAccepted, map[string]string{"status": "downloading"})
}

func (r *ISORoutes) DeleteISO(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.ISO().DeleteISO(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.NoContent(http.StatusNoContent)
}

func (r *ISORoutes) GetISODownloadProgress(c echo.Context) error {
	id := c.Param("id")
	if service.MyService.ISO().IsDownloading(id) {
		return c.JSON(http.StatusOK, map[string]interface{}{"status": "downloading", "progress": 0})
	}
	return c.JSON(http.StatusOK, map[string]interface{}{"status": "completed", "progress": 100})
}
