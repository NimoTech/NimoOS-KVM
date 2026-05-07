package v2

import (
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
	"net/http"
)

type SnapshotRoutes struct{}

func NewSnapshotRoutes() *SnapshotRoutes {
	return &SnapshotRoutes{}
}

func (r *SnapshotRoutes) GetSnapshots(c echo.Context) error {
	vmID := c.Param("vm_id")
	snapshots, err := service.MyService.Snapshot().GetSnapshotsByVMID(vmID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(map[string]interface{}{"data": snapshots}))
}

func (r *SnapshotRoutes) CreateSnapshot(c echo.Context) error {
	vmID := c.Param("vm_id")
	var request model.CreateSnapshotRequest
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, common.ErrorResponse(err.Error()))
	}

	snapshot, err := service.MyService.Snapshot().CreateSnapshot(vmID, request)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusCreated, common.SuccessResponse(map[string]interface{}{"data": snapshot}))
}

func (r *SnapshotRoutes) DeleteSnapshot(c echo.Context) error {
	snapshotID := c.Param("snapshot_id")
	if err := service.MyService.Snapshot().DeleteSnapshot(snapshotID); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(nil))
}

func (r *SnapshotRoutes) RestoreSnapshot(c echo.Context) error {
	vmID := c.Param("vm_id")
	snapshotID := c.Param("snapshot_id")
	if err := service.MyService.Snapshot().RestoreSnapshot(vmID, snapshotID); err != nil {
		return c.JSON(http.StatusInternalServerError, common.ErrorResponse(err.Error()))
	}
	return c.JSON(http.StatusOK, common.SuccessResponse(nil))
}