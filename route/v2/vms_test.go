package v2

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NimoTech/NimoOS-Common/external"
	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/codegen/message_bus"
	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/internal/iso"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/NimoTech/NimoOS-KVM/service"
	"github.com/NimoTech/NimoOS-KVM/storage"
	"github.com/labstack/echo/v4"
)

func TestMain(m *testing.M) {
	logger.LogInitConsoleOnly()
	os.Exit(m.Run())
}

// fakeServices serves only VM(); the handlers under test use nothing else.
type fakeServices struct{ vm *service.VMService }

func (f fakeServices) VM() *service.VMService                     { return f.vm }
func (fakeServices) ISO() *iso.ISOManager                         { return nil }
func (fakeServices) Settings() *service.SettingsService           { return nil }
func (fakeServices) Snapshot() *service.SnapshotService           { return nil }
func (fakeServices) Gateway() external.ManagementService          { return nil }
func (fakeServices) MessageBus() *message_bus.ClientWithResponses { return nil }

var errNoUEFI = common.NewVMError(common.ErrCodeUEFIFirmwareUnavailable, "no ovmf", nil)

func setup(t *testing.T, hooks service.TestHooks, vms ...model.VM) (*echo.Echo, string) {
	t.Helper()
	oldPath := config.StoragePath
	dir := t.TempDir()
	config.StoragePath = dir
	storage.EnsureStorageDir()
	oldService := service.MyService
	service.MyService = fakeServices{vm: service.NewVMServiceForTest(vms...)}
	restore := service.SetTestHooks(hooks)
	t.Cleanup(func() {
		restore()
		service.MyService = oldService
		config.StoragePath = oldPath
	})

	e := echo.New()
	r := NewVMRoutes()
	e.POST("/vms", r.CreateVM)
	e.PUT("/vms/:id", r.UpdateVM)
	e.POST("/vms/:id/start", r.StartVM)
	e.POST("/vms/:id/restart", r.RestartVM)
	return e, dir
}

func do(t *testing.T, e *echo.Echo, method, path, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
	return rec.Code, out
}

func requireUEFIResponse(t *testing.T, status int, body map[string]interface{}) {
	t.Helper()
	if status != http.StatusBadRequest || body["success"] != false || body["code"] != common.ErrCodeUEFIFirmwareUnavailable ||
		!strings.Contains(body["message"].(string), "no ovmf") {
		t.Fatalf("status %d body %v", status, body)
	}
}

var stoppedBIOS = model.VM{ID: "vm1", UUID: "uuid-1", Name: "old", VCPU: 2, Memory: 2048, OSType: "Linux", Firmware: "bios", State: "stopped"}

func TestHandlersReturnUEFIUnavailableAs400(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		e, dir := setup(t, service.TestHooks{CheckUEFIFirmware: func(string) error { return errNoUEFI }})
		iso := filepath.Join(dir, "x.iso")
		if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, body := do(t, e, http.MethodPost, "/vms",
			`{"name":"n","vcpu":1,"memory":512,"disk":8,"iso":"`+iso+`","firmware":"uefi"}`)
		requireUEFIResponse(t, status, body)
	})

	t.Run("update", func(t *testing.T) {
		e, _ := setup(t, service.TestHooks{CheckUEFIFirmware: func(string) error { return errNoUEFI }}, stoppedBIOS)
		status, body := do(t, e, http.MethodPut, "/vms/vm1", `{"firmware":"uefi"}`)
		requireUEFIResponse(t, status, body)
	})

	t.Run("start", func(t *testing.T) {
		e, _ := setup(t, service.TestHooks{PrepareDomainForStart: func(string) error { return errNoUEFI }}, stoppedBIOS)
		status, body := do(t, e, http.MethodPost, "/vms/vm1/start", "")
		requireUEFIResponse(t, status, body)
	})

	t.Run("restart", func(t *testing.T) {
		running := stoppedBIOS
		running.State = "running"
		e, _ := setup(t, service.TestHooks{PrepareDomainForStart: func(string) error { return errNoUEFI }}, running)
		status, body := do(t, e, http.MethodPost, "/vms/vm1/restart", "")
		requireUEFIResponse(t, status, body)
	})
}

func TestHandlersKeepOtherErrorsAs500(t *testing.T) {
	e, _ := setup(t, service.TestHooks{
		PrepareDomainForStart: func(string) error { return nil },
		StartDomainByUUID:     func(string) error { return errors.New("boom") },
	}, stoppedBIOS)
	status, body := do(t, e, http.MethodPost, "/vms/vm1/start", "")
	if status != http.StatusInternalServerError || body["message"] != "boom" {
		t.Fatalf("status %d body %v", status, body)
	}
	if _, hasCode := body["code"]; hasCode {
		t.Fatalf("plain errors carry no code: %v", body)
	}
}

func TestUpdateRejectsSlashInNameAs400(t *testing.T) {
	e, _ := setup(t, service.TestHooks{}, stoppedBIOS)
	status, body := do(t, e, http.MethodPut, "/vms/vm1", `{"name":"a/b"}`)
	if status != http.StatusBadRequest || body["code"] != "INVALID_VM_NAME" {
		t.Fatalf("status %d body %v", status, body)
	}
}
