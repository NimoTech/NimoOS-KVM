package v2

import (
	"net/http"

	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
)

type VMRoutes struct{}

func NewVMRoutes() *VMRoutes {
	return &VMRoutes{}
}

func (r *VMRoutes) GetVMs(c echo.Context) error {
	vms, err := service.MyService.VM().ListVMs()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, vms)
}

func (r *VMRoutes) GetVM(c echo.Context) error {
	id := c.Param("id")
	vm, err := service.MyService.VM().GetVM(id)
	if err != nil {
		return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, vm)
}

func (r *VMRoutes) CreateVM(c echo.Context) error {
	var vm model.VM
	if err := c.Bind(&vm); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	newVM, err := service.MyService.VM().CreateVM(&vm)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusCreated, newVM)
}

func (r *VMRoutes) DeleteVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().DeleteVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.NoContent(http.StatusNoContent)
}

func (r *VMRoutes) StartVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().StartVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "started"})
}

func (r *VMRoutes) StopVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().StopVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "stopped"})
}

func (r *VMRoutes) RestartVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().RestartVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "restarted"})
}

func (r *VMRoutes) PauseVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().PauseVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "paused"})
}

func (r *VMRoutes) ResumeVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().ResumeVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "resumed"})
}