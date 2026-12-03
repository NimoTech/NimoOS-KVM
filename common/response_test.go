package common

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorResponseFromError(t *testing.T) {
	vmErr := NewVMError(ErrCodeUEFIFirmwareUnavailable, "no firmware", nil)

	resp := ErrorResponseFromError(fmt.Errorf("start: %w", vmErr))
	if resp.Success || resp.Code != ErrCodeUEFIFirmwareUnavailable || resp.Message == "" {
		t.Fatalf("unexpected response %+v", resp)
	}

	plain := ErrorResponseFromError(errors.New("boom"))
	if plain.Code != "" || plain.Message != "boom" {
		t.Fatalf("unexpected response %+v", plain)
	}
}
