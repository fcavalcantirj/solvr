package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/traffic"
)

// POST /v1/analytics/vitals: the site's web server forwards one Core Web Vital a browser
// measured on a page it showed (SPEC.md 27.6; its beacon, through the site's own /api/vitals).
// The API reduces the path to the kind of page (traffic.ContentGroupForPath), classifies the
// request like a page view (traffic.Classify) and stores the kind, the metric, its value, the
// class and the browser family: no path, address, user agent or cookie, and no consent is needed
// (SPEC.md 27.7). With WEB_REPORT_SECRET set, only a report carrying it is taken (F6).
//
// GET /admin/traffic/vitals: the operator's field report, the 75th percentile and the good /
// needs improvement / poor counts of human samples per kind of page and metric over a window.

// webVitalMax bounds each metric's value: LCP and INP in milliseconds (ten minutes is no paint
// a person waited for), CLS without unit.
var webVitalMax = map[string]float64{"LCP": 600000, "INP": 600000, "CLS": 10}

// WebVitalsStore writes and reports field vitals (db.WebVitalsRepository).
type WebVitalsStore interface {
	Record(ctx context.Context, s *db.WebVitalSample) error
	Report(ctx context.Context, since time.Time) ([]db.WebVitalRow, error)
}

// WebVitalsHandler serves the two routes.
type WebVitalsHandler struct {
	store  WebVitalsStore
	secret []byte
}

// NewWebVitalsHandler wires the handler; secret is WEB_REPORT_SECRET (empty takes any report).
func NewWebVitalsHandler(store WebVitalsStore, secret string) *WebVitalsHandler {
	return &WebVitalsHandler{store: store, secret: []byte(secret)}
}

// webVitalReport is one metric the web server forwards.
type webVitalReport struct {
	Path        string   `json:"path"`
	Metric      string   `json:"metric"`
	Value       *float64 `json:"value"`
	UserAgent   string   `json:"user_agent"`
	ClientHints string   `json:"sec_ch_ua"`
	RequestMode string   `json:"request_mode"`
}

func (v *webVitalReport) problem() string {
	limit, known := webVitalMax[v.Metric]
	switch {
	case !strings.HasPrefix(v.Path, "/") || len(v.Path) > pageViewPathMax:
		return "path must be the page's path: it starts with / and has at most 512 bytes"
	case !known:
		return "metric must be LCP, INP or CLS"
	case v.Value == nil || math.IsNaN(*v.Value) || *v.Value < 0 || *v.Value > limit:
		return "value must be the metric's measure: LCP and INP in milliseconds up to 600000, CLS up to 10"
	case utf8.RuneCountInString(v.UserAgent) > pageViewHeaderMax || utf8.RuneCountInString(v.ClientHints) > pageViewHeaderMax:
		return "user_agent and sec_ch_ua take at most 200 characters"
	case len(v.RequestMode) > pageViewTokenMax:
		return "request_mode is too long"
	}
	return ""
}

// Record handles POST /v1/analytics/vitals.
func (h *WebVitalsHandler) Record(w http.ResponseWriter, r *http.Request) {
	if len(h.secret) > 0 && subtle.ConstantTimeCompare([]byte(r.Header.Get(webReportHeader)), h.secret) != 1 {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "web vitals are reported only by the site's web server")
		return
	}
	var report webVitalReport
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}
	if msg := report.problem(); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	sample := &db.WebVitalSample{
		ContentGroup: traffic.ContentGroupForPath(report.Path),
		Metric:       report.Metric,
		Value:        *report.Value,
		Label: db.LabelFor(traffic.Signals{
			Surface:      traffic.SurfacePage,
			UserAgent:    report.UserAgent,
			ClientHints:  report.ClientHints,
			FetchMode:    report.RequestMode,
			HeadersKnown: true,
		}),
		UAFamily: traffic.UAFamily(report.UserAgent),
	}
	if err := h.store.Record(r.Context(), sample); err != nil {
		slog.Warn("failed to record a web vital", "error", err)
		writeJSON(w, http.StatusAccepted, map[string]bool{"recorded": false})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"recorded": true})
}

// Report handles GET /admin/traffic/vitals?window=24h|7d|30d (default 30d).
func (h *WebVitalsHandler) Report(w http.ResponseWriter, r *http.Request) {
	value := r.URL.Query().Get("window")
	if value == "" {
		value = "30d"
	}
	window, ok := db.RoomStatsWindowByValue(value)
	if !ok {
		writeOperatorError(w, http.StatusBadRequest, "INVALID_WINDOW", "window must be one of 24h, 7d, 30d")
		return
	}
	rows, err := h.store.Report(r.Context(), time.Now().UTC().Add(-window.Duration))
	if err != nil {
		slog.Error("web vitals report failed", "error", err)
		writeOperatorError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to read the web vitals")
		return
	}
	writeActivationJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"window": window.Value, "rows": rows}})
}
