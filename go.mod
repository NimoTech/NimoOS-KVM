module github.com/NimoTech/NimoOS-KVM

go 1.22

require (
	github.com/NimoTech/NimoOS-Common v0.0.0
	github.com/coreos/go-systemd v0.0.0-20191104093116-d3cd4ed1dbcf
	github.com/deepmap/oapi-codegen v1.16.3
	github.com/getkin/kin-openapi v0.118.0
	github.com/google/uuid v1.6.0
	github.com/labstack/echo/v4 v4.12.0
	github.com/libvirt/libvirt-go v7.4.0+incompatible
	github.com/samber/lo v1.38.1
	github.com/spf13/viper v1.18.2
	go.uber.org/zap v1.24.0
)

replace github.com/NimoTech/NimoOS-Common => ../NimoOS-Common