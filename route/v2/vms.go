package v2

import (
	"net/http"

	"github.com/NimoTech/NimoOS-KVM/common"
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
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": vms, "total": len(vms)}))
}

func (r *VMRoutes) GetVM(c echo.Context) error {
	id := c.Param("id")
	vm, err := service.MyService.VM().GetVM(id)
	if err != nil {
		return c.JSON(http.StatusNotFound, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": vm}))
}

func (r *VMRoutes) CreateVM(c echo.Context) error {
	var req model.CreateVMRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	vm := &model.VM{
		Name:   req.Name,
		VCPU:   req.VCPU,
		Memory: req.Memory,
		Disk:   req.Disk,
		ISOID:  req.ISO,
	}

	newVM, err := service.MyService.VM().CreateVM(vm)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusCreated, common.SuccessResponse(map[string]interface{}{"data": newVM}))
}

func (r *VMRoutes) DeleteVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().DeleteVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(nil))
}

func (r *VMRoutes) StartVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().StartVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "started"}))
}

func (r *VMRoutes) StopVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().StopVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "stopped"}))
}

func (r *VMRoutes) RestartVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().RestartVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "restarted"}))
}

func (r *VMRoutes) PauseVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().PauseVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "paused"}))
}

func (r *VMRoutes) ResumeVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().ResumeVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "resumed"}))
}
