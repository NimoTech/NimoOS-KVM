package v2

import (
	"errors"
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

// vmErrorStatus maps errors the caller can fix by changing the request
// (asking for UEFI on a host without UEFI firmware, an invalid VM name) to
// 400; everything else stays 500 as before.
func vmErrorStatus(err error) int {
	var vmErr *common.VMError
	if errors.As(err, &vmErr) {
		switch vmErr.Code {
		case common.ErrCodeUEFIFirmwareUnavailable, common.ErrInvalidVMName.Code:
			return http.StatusBadRequest
		}
	}
	return http.StatusInternalServerError
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func (r *VMRoutes) CreateVM(c echo.Context) error {
	var req model.CreateVMRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	vm := &model.VM{
		Name:             req.Name,
		VCPU:             req.VCPU,
		Memory:           req.Memory,
		Disk:             req.Disk,
		ISO:              req.ISO,
		OSType:           firstNonEmpty(req.OSType, req.OS),
		NetworkMode:      req.NetworkMode,
		NetworkInterface: req.NetworkInterface,
		Firmware:         req.Firmware,
		BootFromDisk:     req.BootFromDisk,
	}

	newVM, err := service.MyService.VM().CreateVM(vm)
	if err != nil {
		return c.JSON(vmErrorStatus(err), common.ErrorResponseFromError(err))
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

func (r *VMRoutes) UpdateVM(c echo.Context) error {
	id := c.Param("id")
	var req model.CreateVMRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	vm := &model.VM{
		Name:             req.Name,
		VCPU:             req.VCPU,
		Memory:           req.Memory,
		Disk:             req.Disk,
		ISO:              req.ISO,
		NetworkMode:      req.NetworkMode,
		NetworkInterface: req.NetworkInterface,
		Firmware:         req.Firmware,
		BootFromDisk:     req.BootFromDisk,
	}

	updatedVM, err := service.MyService.VM().UpdateVM(id, vm)
	if err != nil {
		return c.JSON(vmErrorStatus(err), common.ErrorResponseFromError(err))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": updatedVM}))
}

func (r *VMRoutes) StartVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().StartVM(id); err != nil {
		return c.JSON(vmErrorStatus(err), common.ErrorResponseFromError(err))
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
		return c.JSON(vmErrorStatus(err), common.ErrorResponseFromError(err))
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

func (r *VMRoutes) WakeupVM(c echo.Context) error {
	id := c.Param("id")
	if err := service.MyService.VM().WakeupVM(id); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]string{"status": "running"}))
}

func (r *VMRoutes) GetVNC(c echo.Context) error {
	id := c.Param("id")
	vm, err := service.MyService.VM().GetVMVNCInfo(id)
	if err != nil {
		return c.JSON(http.StatusNotFound, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{
		"vncPort":          vm.VNCPort,
		"vncWebsocketPort": vm.VNCWebsocketPort,
		"spicePort":        vm.SpicePort,
		"spiceTlsPort":     vm.SpiceTlsPort,
	}))
}

type SetBootRequest struct {
	BootFromDisk bool `json:"bootFromDisk"`
}

func (r *VMRoutes) SetBootOrder(c echo.Context) error {
	id := c.Param("id")
	var req SetBootRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}
	if err := service.MyService.VM().SetBootFromDisk(id, req.BootFromDisk); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(nil))
}

type SetAutostartRequest struct {
	Autostart bool `json:"autostart"`
}

func (r *VMRoutes) SetAutostart(c echo.Context) error {
	id := c.Param("id")
	var req SetAutostartRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}
	if err := service.MyService.VM().SetAutostart(id, req.Autostart); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]bool{"autostart": req.Autostart}))
}
