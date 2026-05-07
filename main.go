//go:generate bash -c "mkdir -p codegen/kvm_service && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,server,spec -package codegen api/kvm/openapi.yaml > codegen/kvm_service/kvm_service_api.go"
//go:generate bash -c "mkdir -p codegen/message_bus && go run github.com/deepmap/oapi-codegen/cmd/oapi-codegen@v1.12.4 -generate types,client -package message_bus ../NimoOS-MessageBus/api/message_bus/openapi.yaml > codegen/message_bus/api.go"

package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-Common/model"
	"github.com/NimoTech/NimoOS-Common/utils/http"
	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/codegen/message_bus"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/route"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/coreos/go-systemd/daemon"
	"github.com/samber/lo"
	"go.uber.org/zap"
)

const localhost = "127.0.0.1"

var (
	commit = "private build"
	date   = "private build"
)

func init() {
	versionFlag := flag.Bool("v", false, "version")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("v%s\n", common.Version)
		os.Exit(0)
	}

	println("git commit:", commit)
	println("build date:", date)

	config.Init()

	logger.LogInit(config.AppLogSettings.LogPath, config.AppLogSettings.LogSaveName, config.AppLogSettings.LogFileExt)
}

func main() {
	var err error
	service.MyService, err = service.NewService()
	if err != nil {
		logger.Error("Failed to initialize service", zap.Any("error", err))
		os.Exit(1)
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(localhost, "0"))
	if err != nil {
		logger.Error("Failed to listen", zap.Any("error", err))
		os.Exit(1)
	}

	apiPaths := []string{
		route.V1APIPath,
	}
	for _, apiPath := range apiPaths {
		err = service.MyService.Gateway().CreateRoute(&model.Route{
			Path:   apiPath,
			Target: "http://" + listener.Addr().String(),
		})
		if err != nil {
			logger.Error("Failed to register route", zap.String("path", apiPath), zap.Any("error", err))
			os.Exit(1)
		}
	}

	go RegMsg()

	v1Router := route.InitV1Router()

	mux := &http.HandlerMultiplexer{
		HandlerMap: map[string]stdhttp.Handler{
			"v1": v1Router,
		},
	}

	if supported, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		logger.Error("Failed to notify systemd", zap.Any("error", err))
	} else if supported {
		logger.Info("Notified systemd that KVM service is ready")
	}

	logger.Info("KVM service is listening...", zap.Any("address", listener.Addr().String()))

	urlFilePath, err := writeAddressFile(config.RuntimePath, external.KVMServiceAddressFilename, "http://"+listener.Addr().String())
	if err != nil {
		logger.Error("Failed to write kvm-service.url", zap.Any("error", err))
	} else {
		logger.Info("KVM service url file created", zap.Any("filepath", urlFilePath))
	}

	server := &stdhttp.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	err = server.Serve(listener)
	if err != nil {
		logger.Error("Failed to serve", zap.Any("error", err))
		os.Exit(1)
	}
}

func RegMsg() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var events []message_bus.EventType
	events = append(events, message_bus.EventType{Name: common.ServiceName + ":vm_status", SourceID: common.ServiceName, PropertyTypeList: []message_bus.PropertyType{}})

	for i := 0; i < 10; i++ {
		response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, events)
		if err != nil {
			logger.Error("error when trying to register event types", zap.Error(err))
		}
		if response != nil && response.StatusCode() != stdhttp.StatusOK {
			logger.Error("error when trying to register event types", zap.String("status", response.Status()))
		}
		if response.StatusCode() == stdhttp.StatusOK {
			break
		}
		time.Sleep(time.Second)
	}

	for eventType, propertyTypes := range common.EventTypes {
		response, err := service.MyService.MessageBus().RegisterEventTypesWithResponse(ctx, lo.Values(propertyTypes))
		if err != nil {
			logger.Error("error when trying to register event types", zap.Error(err), zap.String("eventType", eventType))
		}
		if response != nil && response.StatusCode() != stdhttp.StatusOK {
			logger.Error("error when trying to register event types", zap.String("status", response.Status()), zap.String("eventType", eventType))
		}
	}
}

func writeAddressFile(runtimePath string, filename string, address string) (string, error) {
	err := os.MkdirAll(runtimePath, 0o755)
	if err != nil {
		return "", err
	}

	filepath := filepath.Join(runtimePath, filename)
	return filepath, os.WriteFile(filepath, []byte(address), 0o600)
}
