package httpapi

import (
	"net/http"

	"go-ai-baseline/internal/iot"
)

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var in iot.LoginInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, iot.CodeInvalidRequest, "invalid JSON body")
		return
	}
	result, err := h.iot.Login(r.Context(), in)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *handlers) profile(w http.ResponseWriter, r *http.Request) {
	p, err := h.iot.Profile(r.Context())
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	token, _ := bearerToken(r)
	if err := h.iot.Logout(r.Context(), token); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
