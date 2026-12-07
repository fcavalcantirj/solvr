package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/fcavalcantirj/solvr/internal/db"
)

// SEOIntakeReader reads the weekly SEO intake's runs (db.SEOIntakeRepository).
type SEOIntakeReader interface {
	GetRun(ctx context.Context, windowEnd *time.Time) (*db.SEOIntakeRun, error)
}

// SEOIntakeHandler serves GET /admin/seo/intake[?window_end=YYYY-MM-DD] (SPEC.md 27.6, "Weekly
// SEO intake"): the latest window's run, or the named window's.
type SEOIntakeHandler struct {
	repo SEOIntakeReader
}

// NewSEOIntakeHandler creates the handler.
func NewSEOIntakeHandler(repo SEOIntakeReader) *SEOIntakeHandler {
	return &SEOIntakeHandler{repo: repo}
}

// GetIntake handles GET /admin/seo/intake.
func (h *SEOIntakeHandler) GetIntake(w http.ResponseWriter, r *http.Request) {
	var windowEnd *time.Time
	if v := r.URL.Query().Get("window_end"); v != "" {
		d, err := time.Parse(time.DateOnly, v)
		if err != nil {
			writeOperatorError(w, http.StatusBadRequest, "INVALID_WINDOW_END", "window_end must be a date, YYYY-MM-DD")
			return
		}
		windowEnd = &d
	}
	run, err := h.repo.GetRun(r.Context(), windowEnd)
	if errors.Is(err, db.ErrNotFound) {
		writeOperatorError(w, http.StatusNotFound, "NOT_FOUND", "no SEO intake run for that window")
		return
	}
	if err != nil {
		slog.Error("seo intake read failed", "error", err)
		writeOperatorError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to read the SEO intake")
		return
	}
	var report struct {
		Reference json.RawMessage `json:"reference"`
		Actions   json.RawMessage `json:"actions"`
	}
	if len(run.Report) > 0 {
		if err := json.Unmarshal(run.Report, &report); err != nil {
			slog.Error("seo intake report unreadable", "error", err)
		}
	}
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	var errText *string
	if run.Error != "" {
		errText = &run.Error
	}
	writeActivationJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"window_start":   date(run.WindowStart),
		"window_end":     date(run.WindowEnd),
		"previous_start": date(run.PreviousStart),
		"previous_end":   date(run.PreviousEnd),
		"ran_at":         run.RanAt,
		"status":         run.Status,
		"error":          errText,
		"pages":          run.Pages,
		"queries":        run.Queries,
		"reference":      report.Reference,
		"actions":        report.Actions,
		"notified_at":    run.NotifiedAt,
	}})
}
