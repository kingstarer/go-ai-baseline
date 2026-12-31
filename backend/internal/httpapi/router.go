// Package httpapi 提供 HTTP 接口层：路由、中间件与响应编解码。
package httpapi

import (
	"log/slog"
	"net/http"

	"go-ai-baseline/internal/iot"
)

type Deps struct {
	Iot         *iot.Service
	Logger      *slog.Logger
	CORSOrigins []string
}

// New 组装路由和中间件，返回可直接挂到 http.Server 的 Handler。
func New(deps Deps) http.Handler {
	h := &handlers{iot: deps.Iot, logger: deps.Logger}
	read := func(fn http.HandlerFunc) http.HandlerFunc { return h.withPermission(iot.PermRead, fn) }
	write := func(fn http.HandlerFunc) http.HandlerFunc { return h.withPermission(iot.PermWrite, fn) }
	call := func(fn http.HandlerFunc) http.HandlerFunc { return h.withPermission(iot.PermServiceCall, fn) }

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("GET /api/v1/auth/profile", h.profile)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)

	mux.HandleFunc("GET /api/v1/adapters", read(h.listAdapters))
	mux.HandleFunc("GET /api/v1/thing-model-templates", read(h.listThingModelTemplates))
	mux.HandleFunc("GET /api/v1/products", read(h.listProducts))
	mux.HandleFunc("POST /api/v1/products", write(h.createProduct))
	mux.HandleFunc("GET /api/v1/products/{id}/thing-model", read(h.getProductThingModel))
	mux.HandleFunc("PATCH /api/v1/products/{id}/thing-model", write(h.editProductThingModel))
	mux.HandleFunc("POST /api/v1/products/{id}/thing-model/reset", write(h.resetProductThingModel))
	mux.HandleFunc("PATCH /api/v1/products/{id}", write(h.updateProduct))
	mux.HandleFunc("DELETE /api/v1/products/{id}", write(h.deleteProduct))

	mux.HandleFunc("GET /api/v1/devices", read(h.listDevices))
	mux.HandleFunc("POST /api/v1/devices", write(h.createDevice))
	mux.HandleFunc("GET /api/v1/devices/tree", read(h.deviceTree))
	mux.HandleFunc("GET /api/v1/devices/{id}", read(h.getDevice))
	mux.HandleFunc("PATCH /api/v1/devices/{id}", write(h.updateDevice))
	mux.HandleFunc("DELETE /api/v1/devices/{id}", write(h.deleteDevice))
	mux.HandleFunc("POST /api/v1/devices/{id}/telemetry", write(h.reportTelemetry))
	mux.HandleFunc("GET /api/v1/devices/{id}/telemetry/history", read(h.historyTelemetry))
	mux.HandleFunc("GET /api/v1/devices/{id}/attributes", read(h.deviceAttributes))
	mux.HandleFunc("PUT /api/v1/devices/{id}/properties/{moduleInstance}/{identifier}", call(h.setDeviceProperty))
	mux.HandleFunc("GET /api/v1/devices/{id}/desired", read(h.listDeviceDesired))
	mux.HandleFunc("POST /api/v1/devices/{id}/services/{moduleInstance}/{identifier}", call(h.callDeviceService))
	mux.HandleFunc("GET /api/v1/devices/{id}/service-calls", read(h.listServiceCalls))
	mux.HandleFunc("GET /api/v1/devices/{id}/events", read(h.listEvents))

	mux.HandleFunc("POST /api/v1/devices/{id}/refresh", call(h.observeDevice))
	mux.HandleFunc("POST /api/v1/devices/{id}/simulate", write(h.simulateDevice))
	mux.HandleFunc("POST /api/v1/devices/{id}/desired/sync", call(h.syncDesired))
	mux.HandleFunc("GET /api/v1/devices/{id}/service-calls/{callId}", read(h.serviceCall))
	mux.HandleFunc("POST /api/v1/devices/{id}/service-calls/{callId}/refresh", call(h.serviceCall))

	var handler http.Handler = mux
	handler = h.authMiddleware(handler)
	handler = corsMiddleware(deps.CORSOrigins)(handler)
	handler = requestLogMiddleware(deps.Logger)(handler)
	handler = recoverMiddleware(deps.Logger)(handler)
	return handler
}
