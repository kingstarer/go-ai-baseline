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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/v1/thing-model-templates", h.listThingModelTemplates)
	mux.HandleFunc("GET /api/v1/products", h.listProducts)
	mux.HandleFunc("POST /api/v1/products", h.createProduct)
	mux.HandleFunc("GET /api/v1/products/{id}/thing-model", h.getProductThingModel)
	mux.HandleFunc("PATCH /api/v1/products/{id}/thing-model", h.editProductThingModel)
	mux.HandleFunc("POST /api/v1/products/{id}/thing-model/reset", h.resetProductThingModel)
	mux.HandleFunc("PATCH /api/v1/products/{id}", h.updateProduct)
	mux.HandleFunc("DELETE /api/v1/products/{id}", h.deleteProduct)
	mux.HandleFunc("GET /api/v1/devices", h.listDevices)
	mux.HandleFunc("POST /api/v1/devices", h.createDevice)
	mux.HandleFunc("GET /api/v1/devices/{id}", h.getDevice)
	mux.HandleFunc("PATCH /api/v1/devices/{id}", h.updateDevice)
	mux.HandleFunc("DELETE /api/v1/devices/{id}", h.deleteDevice)
	mux.HandleFunc("POST /api/v1/devices/{id}/telemetry", h.reportTelemetry)
	mux.HandleFunc("GET /api/v1/devices/{id}/telemetry/history", h.historyTelemetry)

	var handler http.Handler = mux
	handler = corsMiddleware(deps.CORSOrigins)(handler)
	handler = requestLogMiddleware(deps.Logger)(handler)
	handler = recoverMiddleware(deps.Logger)(handler)
	return handler
}
