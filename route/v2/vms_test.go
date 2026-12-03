package v2

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NimoTech/NimoOS-KVM/common"
	"github.com/labstack/echo/v4"
)

func TestVMErrorResponse(t *testing.T) {
	uefiErr := fmt.Errorf("start: %w", common.NewVMError(common.ErrCodeUEFIFirmwareUnavailable, "no ovmf", nil))

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"UEFI unavailable is a 400 with its code", uefiErr, http.StatusBadRequest, common.ErrCodeUEFIFirmwareUnavailable},
		{"other VM errors stay 500 but carry their code", common.NewVMError("VM_NAME_EXISTS", "exists", nil), http.StatusInternalServerError, "VM_NAME_EXISTS"},
		{"plain errors stay 500 without a code", errors.New("boom"), http.StatusInternalServerError, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)
			if err := ctx.JSON(vmErrorStatus(c.err), common.ErrorResponseFromError(c.err)); err != nil {
				t.Fatal(err)
			}
			if rec.Code != c.wantStatus {
				t.Fatalf("status %d, want %d", rec.Code, c.wantStatus)
			}
			var body map[string]interface{}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["success"] != false || body["message"] != c.err.Error() {
				t.Fatalf("unexpected body %v", body)
			}
			code, hasCode := body["code"]
			if c.wantCode == "" && hasCode || c.wantCode != "" && code != c.wantCode {
				t.Fatalf("code %v, want %q", code, c.wantCode)
			}
		})
	}
}
