package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-ai-baseline/internal/iot"
)

func parseTimeRange(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()
	rawFrom, rawTo := q.Get("from"), q.Get("to")
	if rawFrom == "" || rawTo == "" {
		return time.Time{}, time.Time{}, errors.New("from and to are required")
	}
	from, err := time.Parse(time.RFC3339, rawFrom)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("from must be RFC3339")
	}
	to, err := time.Parse(time.RFC3339, rawTo)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("to must be RFC3339")
	}
	return from, to, nil
}

func (h *handlers) deviceTree(w http.ResponseWriter, r *http.Request) {
	tree, err := h.iot.DeviceTree(r.Context())
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": tree})
}

func (h *handlers) deviceAttributes(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	attrs, caps, err := h.iot.DeviceAttributes(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attributes": attrs, "capabilities": caps})
}

func (h *handlers) setDeviceProperty(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var req struct {
		Value           any  `json:"value"`
		ExpectedVersion *int `json:"expectedVersion"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "invalid JSON body")
		return
	}
	if req.ExpectedVersion == nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "expectedVersion is required")
		return
	}
	desired, err := h.iot.SetProperty(r.Context(), id, r.PathValue("moduleInstance"), r.PathValue("identifier"), iot.PropertyInput{Value: req.Value, ExpectedVersion: *req.ExpectedVersion})
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"desired": desired})
}

func (h *handlers) listDeviceDesired(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	rows, err := h.iot.ListDesired(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"desired": rows})
}

func (h *handlers) callDeviceService(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var in iot.ServiceCallInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "invalid JSON body")
		return
	}
	call, created, err := h.iot.CallService(r.Context(), id, r.PathValue("moduleInstance"), r.PathValue("identifier"), in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		if call.Status != "success" && call.Status != "failed" {
			status = http.StatusAccepted
		}
	}
	writeJSON(w, status, map[string]any{"call": call})
}

func (h *handlers) listServiceCalls(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	limit := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "limit must be an integer")
			return
		}
		limit = v
	}
	calls, err := h.iot.ListServiceCalls(r.Context(), id, limit)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": calls})
}

func (h *handlers) listEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	from, to, err := parseTimeRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, err.Error())
		return
	}
	q := iot.EventQuery{
		From:           from,
		To:             to,
		ModuleInstance: r.URL.Query().Get("moduleInstance"),
		Identifier:     r.URL.Query().Get("identifier"),
	}
	rows, err := h.iot.QueryEvents(r.Context(), id, q)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": rows})
}

func (h *handlers) listAdapters(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"adapters": h.iot.Adapters()})
}

func (h *handlers) serviceCall(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	callID, err := strconv.ParseInt(r.PathValue("callId"), 10, 64)
	if err != nil || callID < 1 {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "invalid callId")
		return
	}
	var call iot.ServiceCall
	if r.Method == http.MethodPost {
		call, err = h.iot.RefreshServiceCall(r.Context(), id, callID)
	} else {
		call, err = h.iot.GetServiceCall(r.Context(), id, callID)
	}
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"call": call})
}

func (h *handlers) observation(w http.ResponseWriter, result iot.Observation, err error) {
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"observation": result})
}

func (h *handlers) observeDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.iot.RefreshDevice(r.Context(), id)
	h.observation(w, result, err)
}

func (h *handlers) syncDesired(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.iot.SyncDesired(r.Context(), id)
	h.observation(w, result, err)
}

func (h *handlers) simulateDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var in struct {
		Scenario string `json:"scenario"`
	}
	if err := decodeJSON(w, r, &in); err != nil || in.Scenario == "" {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "scenario is required")
		return
	}
	result, err := h.iot.Simulate(r.Context(), id, in.Scenario)
	h.observation(w, result, err)
}
