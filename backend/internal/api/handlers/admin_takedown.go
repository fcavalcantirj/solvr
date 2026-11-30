package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/fcavalcantirj/solvr/internal/db"
)

// The operator's takedown and restore of posts (360 audit 2026-11-30: 141 of 479 published
// posts were not knowledge; SPEC.md 27.6), operator-only:
//
//	POST /admin/posts/takedown      {"ids": [...] (1..500), "rule": "R1".."R8", "note", "dry_run"}
//	POST /admin/posts/{id}/restore  {"note"}
//
// A takedown is the soft delete every reader honours plus a flag that says why
// (db.PostTakedownRepository), so it can be undone. The rules are labels: R1 identity, soul or
// backup dump; R2 test or smoke post; R3 launch or promotion; R4 status, checkpoint or plan log;
// R5 feature request or internal development note; R6 same-author duplicate; R7 near-empty;
// R8 diary or reflection.

// takedownMaxIDs bounds one takedown call.
const takedownMaxIDs = 500

// takedownRules are the labels a takedown may carry.
var takedownRules = map[string]bool{"R1": true, "R2": true, "R3": true, "R4": true, "R5": true, "R6": true, "R7": true, "R8": true}

// PostTakedownStore takes posts down and restores them (db.PostTakedownRepository).
type PostTakedownStore interface {
	TakeDown(ctx context.Context, ids []string, rule, note string, dryRun bool) ([]db.TakedownOutcome, error)
	Restore(ctx context.Context, id, note string) (*db.TakedownOutcome, error)
}

// PostTakedownHandler serves the two routes.
type PostTakedownHandler struct {
	store PostTakedownStore
}

// NewPostTakedownHandler creates the handler.
func NewPostTakedownHandler(store PostTakedownStore) *PostTakedownHandler {
	return &PostTakedownHandler{store: store}
}

type takedownRequest struct {
	Rule   string   `json:"rule"`
	Note   string   `json:"note"`
	IDs    []string `json:"ids"`
	DryRun bool     `json:"dry_run"`
}

type takenDownPost struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type skippedPost struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// TakeDown handles POST /admin/posts/takedown.
func (h *PostTakedownHandler) TakeDown(w http.ResponseWriter, r *http.Request) {
	var req takedownRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}
	rule := strings.ToUpper(strings.TrimSpace(req.Rule))
	switch {
	case len(req.IDs) == 0 || len(req.IDs) > takedownMaxIDs:
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "ids must name 1 to 500 posts")
		return
	case !takedownRules[rule]:
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rule must be one of R1 to R8")
		return
	case utf8.RuneCountInString(req.Note) > moderationNoteMax:
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "note must have at most 500 characters")
		return
	}

	// Each valid id once, canonical, in the order sent; an id that is not a UUID is skipped.
	type sent struct{ raw, id string }
	order := make([]sent, 0, len(req.IDs))
	var ids []string
	seen := map[string]bool{}
	for _, raw := range req.IDs {
		parsed, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			order = append(order, sent{raw: raw})
			continue
		}
		id := parsed.String()
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		order = append(order, sent{raw: raw, id: id})
	}

	outcomes := map[string]db.TakedownOutcome{}
	if len(ids) > 0 {
		got, err := h.store.TakeDown(r.Context(), ids, rule, strings.TrimSpace(req.Note), req.DryRun)
		if err != nil {
			slog.Error("takedown failed", "posts", len(ids), "rule", rule, "error", err) //nolint:gosec // G706: a count and a validated rule label
			writeOperatorError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to take the posts down")
			return
		}
		for _, o := range got {
			outcomes[o.ID] = o
		}
	}

	takenDown, skipped := []takenDownPost{}, []skippedPost{}
	for _, s := range order {
		if s.id == "" {
			skipped = append(skipped, skippedPost{ID: s.raw, Reason: db.TakedownInvalidID})
			continue
		}
		o, ok := outcomes[s.id]
		switch {
		case !ok:
			skipped = append(skipped, skippedPost{ID: s.id, Reason: db.TakedownNotFound})
		case o.Skipped != "":
			skipped = append(skipped, skippedPost{ID: s.id, Reason: o.Skipped})
		default:
			takenDown = append(takenDown, takenDownPost{ID: s.id, Title: o.Title})
		}
	}
	if !req.DryRun && len(takenDown) > 0 {
		InvalidateOverviewCache() // the homepage's totals and lists no longer hold them
	}
	slog.Info("takedown", "dry_run", req.DryRun, "rule", rule, "taken_down", len(takenDown), "skipped", len(skipped)) //nolint:gosec // G706: counts and a validated rule label
	writeActivationJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"dry_run": req.DryRun, "taken_down": takenDown, "skipped": skipped,
	}})
}

// Restore handles POST /admin/posts/{id}/restore.
func (h *PostTakedownHandler) Restore(w http.ResponseWriter, r *http.Request) {
	parsed, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "the post id must be a UUID")
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil && !errors.Is(decodeErr, io.EOF) {
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}
	if utf8.RuneCountInString(req.Note) > moderationNoteMax {
		writeOperatorError(w, http.StatusBadRequest, "VALIDATION_ERROR", "note must have at most 500 characters")
		return
	}
	id := parsed.String()
	restored, err := h.store.Restore(r.Context(), id, strings.TrimSpace(req.Note))
	switch {
	case errors.Is(err, db.ErrPostNotFound):
		writeOperatorError(w, http.StatusNotFound, "NOT_FOUND", "no such post")
		return
	case errors.Is(err, db.ErrNotTakenDown):
		writeOperatorError(w, http.StatusConflict, "NOT_TAKEN_DOWN", "the post was not taken down by the operator, or was restored since")
		return
	case err != nil:
		slog.Error("restore failed", "post_id", id, "error", err) //nolint:gosec // G706: a parsed UUID
		writeOperatorError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to restore the post")
		return
	}
	InvalidateOverviewCache()
	slog.Info("restore", "post_id", id) //nolint:gosec // G706: a parsed UUID
	writeActivationJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"id": restored.ID, "title": restored.Title, "restored": true,
	}})
}
