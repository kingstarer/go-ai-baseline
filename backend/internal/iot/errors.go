package iot

import "fmt"

// Error 是带稳定 code 的业务错误；HTTP 层按 Code 映射状态码。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

const (
	CodeInvalidRequest      = "invalid_request"
	CodeUnsupported         = "unsupported"
	CodeConflict            = "conflict"
	CodeModelNotFound       = "model_not_found"
	CodeProductNotFound     = "product_not_found"
	CodeDeviceNotFound      = "device_not_found"
	CodeUnknownTelemetry    = "unknown_telemetry"
	CodeInvalidValue        = "invalid_value"
	CodeUnknownProperty     = "unknown_property"
	CodePropertyNotWritable = "property_not_writable"
	CodeUnknownService      = "unknown_service"
	CodeUnknownEvent        = "unknown_event"
	CodeUnauthorized        = "unauthorized"
	CodeForbidden           = "forbidden"
	CodeBadCredentials      = "bad_credentials"
	CodeNotFound            = "not_found"
)

func newError(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}
