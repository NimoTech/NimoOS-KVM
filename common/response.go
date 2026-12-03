package common

import "errors"

type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
	// Code is the stable VMError code, when the error carries one.
	Code string `json:"code,omitempty"`
}

func SuccessResponse(data interface{}) Response {
	return Response{
		Success: true,
		Data:    data,
	}
}

// ErrorResponseFromError is ErrorResponse that also carries the VMError code,
// if err wraps one.
func ErrorResponseFromError(err error) Response {
	resp := ErrorResponse(err.Error())
	var vmErr *VMError
	if errors.As(err, &vmErr) {
		resp.Code = vmErr.Code
	}
	return resp
}

func ErrorResponse(err string) Response {
	return Response{
		Success: false,
		Message: err,
	}
}
