package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"go-ai-baseline/internal/iot"
)

const maxBodyBytes = 1 << 20

type handlers struct {
	iot    *iot.Service
	logger *slog.Logger
}

func (h *handlers) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handlers) listThingModelTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"templates": h.iot.Templates()})
}

func (h *handlers) getProductThingModel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	model, err := h.iot.ModelDetail(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": model})
}

func (h *handlers) editProductThingModel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var in iot.ThingModelEditInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	model, err := h.iot.EditThingModel(r.Context(), id, in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": model})
}

func (h *handlers) resetProductThingModel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	model, err := h.iot.ResetThingModel(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": model})
}

func (h *handlers) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.iot.ListProducts(r.Context())
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": products})
}

func (h *handlers) createProduct(w http.ResponseWriter, r *http.Request) {
	var in iot.CreateProductInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	product, err := h.iot.CreateProduct(r.Context(), in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"product": product})
}

func (h *handlers) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var in iot.UpdateProductInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	product, err := h.iot.UpdateProduct(r.Context(), id, in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"product": product})
}

func (h *handlers) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.iot.DeleteProduct(r.Context(), id); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := h.iot.ListDevices(r.Context())
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (h *handlers) createDevice(w http.ResponseWriter, r *http.Request) {
	var in iot.CreateDeviceInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	dev, err := h.iot.CreateDevice(r.Context(), in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"device": dev})
}

func (h *handlers) getDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	dev, latest, err := h.iot.GetDevice(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device":          dev,
		"latestTelemetry": latest,
	})
}

func (h *handlers) updateDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var in iot.UpdateDeviceInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	dev, err := h.iot.UpdateDevice(r.Context(), id, in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": dev})
}

func (h *handlers) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.iot.DeleteDevice(r.Context(), id); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type reportTelemetryRequest struct {
	Items []iot.TelemetryInput `json:"items"`
}

func (h *handlers) reportTelemetry(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var req reportTelemetryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	stored, err := h.iot.ReportTelemetry(r.Context(), id, req.Items)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stored": stored})
}

func (h *handlers) historyTelemetry(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	if strings.TrimSpace(query.Get("moduleInstance")) == "" || strings.TrimSpace(query.Get("identifier")) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "moduleInstance and identifier are required")
		return
	}
	from, to, err := parseTimeRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, err.Error())
		return
	}
	q := iot.HistoryQuery{
		ModuleInstance: query.Get("moduleInstance"),
		Identifier:     query.Get("identifier"),
		From:           from,
		To:             to,
		Interval:       query.Get("interval"),
	}
	result, err := h.iot.HistoryTelemetry(r.Context(), id, q)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_id", "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}

func (h *handlers) handleError(w http.ResponseWriter, err error) {
	var iotErr *iot.Error
	if errors.As(err, &iotErr) {
		writeError(w, statusForCode(iotErr.Code), iotErr.Code, iotErr.Message)
		return
	}
	h.logger.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}

func statusForCode(code string) int {
	switch code {
	case iot.CodeInvalidRequest, iot.CodeUnknownTelemetry, iot.CodeInvalidValue,
		iot.CodeUnknownProperty, iot.CodePropertyNotWritable, iot.CodeUnknownService, iot.CodeUnknownEvent:
		return http.StatusBadRequest
	case iot.CodeUnauthorized, iot.CodeBadCredentials:
		return http.StatusUnauthorized
	case iot.CodeForbidden:
		return http.StatusForbidden
	case iot.CodeConflict, iot.CodeUnsupported:
		return http.StatusConflict
	case iot.CodeModelNotFound, iot.CodeProductNotFound, iot.CodeDeviceNotFound, iot.CodeNotFound:
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}
