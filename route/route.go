package route

import (
	"github.com/NimoTech/NimoOS-Common/utils/jwt"
	v2 "github.com/NimoTech/NimoOS-KVM/route/v2"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const (
	V1APIPath = "/v1/kvm"
)

func InitV1Router() *echo.Echo {
	e := echo.New()
	e.HideBanner = true

	e.Use(middleware.LoggerWithConfig(middleware.LoggerConfig{
		Format: "${time_rfc3339} ${status} ${method} ${path}\n",
	}))

	e.Use(middleware.Recover())

	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization"},
	}))

	api := e.Group("/v1/kvm")
	api.Use(jwt.JWT(service.GetPublicKey()))

	isoRoutes := v2.NewISORoutes()
	api.GET("/isos", isoRoutes.GetISOs)
	api.GET("/isos/:id", isoRoutes.GetISO)
	api.POST("/isos/download", isoRoutes.DownloadISO)
	api.DELETE("/isos/:id", isoRoutes.DeleteISO)
	api.GET("/isos/:id/progress", isoRoutes.GetISODownloadProgress)

	vmRoutes := v2.NewVMRoutes()
	api.GET("/vms", vmRoutes.GetVMs)
	api.GET("/vms/:id", vmRoutes.GetVM)
	api.POST("/vms", vmRoutes.CreateVM)
	api.PUT("/vms/:id", vmRoutes.UpdateVM)
	api.DELETE("/vms/:id", vmRoutes.DeleteVM)
	api.POST("/vms/:id/start", vmRoutes.StartVM)
	api.POST("/vms/:id/stop", vmRoutes.StopVM)
	api.POST("/vms/:id/restart", vmRoutes.RestartVM)
	api.POST("/vms/:id/pause", vmRoutes.PauseVM)
	api.POST("/vms/:id/resume", vmRoutes.ResumeVM)
	api.POST("/vms/:id/wakeup", vmRoutes.WakeupVM)
	api.GET("/vms/:id/vnc", vmRoutes.GetVNC)
	api.POST("/vms/:id/boot", vmRoutes.SetBootOrder)
	api.POST("/vms/:id/autostart", vmRoutes.SetAutostart)

	snapshotRoutes := v2.NewSnapshotRoutes()
	api.GET("/vms/:vm_id/snapshots", snapshotRoutes.GetSnapshots)
	api.POST("/vms/:vm_id/snapshots", snapshotRoutes.CreateSnapshot)
	api.DELETE("/vms/:vm_id/snapshots/:snapshot_id", snapshotRoutes.DeleteSnapshot)
	api.POST("/vms/:vm_id/snapshots/:snapshot_id/restore", snapshotRoutes.RestoreSnapshot)

	settingsRoutes := v2.NewSettingsRoutes()
	api.GET("/settings", settingsRoutes.GetSettings)
	api.PUT("/settings", settingsRoutes.UpdateSettings)

	hostInfoRoutes := v2.NewHostInfoRoutes()
	api.GET("/host-info", hostInfoRoutes.GetHostInfo)

	return e
}
