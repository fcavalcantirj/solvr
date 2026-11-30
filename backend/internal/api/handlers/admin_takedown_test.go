package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/db"
)

// POST /admin/posts/takedown and POST /admin/posts/{id}/restore (360 audit 2026-11-30, SPEC.md
// 27.6): the operator removes posts that are not knowledge reversibly, and undoes it.

type fakeTakedowns struct {
	posts    map[string]string // id -> title of a live post
	deleted  map[string]bool
	restore  error
	gotRule  string
	gotNote  string
	restored string
	gotIDs   []string
	gotDry   bool
}

func (f *fakeTakedowns) TakeDown(_ context.Context, ids []string, rule, note string, dryRun bool) ([]db.TakedownOutcome, error) {
	f.gotIDs, f.gotRule, f.gotNote, f.gotDry = ids, rule, note, dryRun
	var out []db.TakedownOutcome
	for _, id := range ids {
		title, ok := f.posts[id]
		switch {
		case !ok:
			out = append(out, db.TakedownOutcome{ID: id, Skipped: db.TakedownNotFound})
		case f.deleted[id]:
			out = append(out, db.TakedownOutcome{ID: id, Title: title, Skipped: db.TakedownAlreadyDeleted})
		default:
			out = append(out, db.TakedownOutcome{ID: id, Title: title})
		}
	}
	return out, nil
}

func (f *fakeTakedowns) Restore(_ context.Context, id, note string) (*db.TakedownOutcome, error) {
	f.restored, f.gotNote = id, note
	if f.restore != nil {
		return nil, f.restore
	}
	return &db.TakedownOutcome{ID: id, Title: f.posts[id]}, nil
}

func takedownCall(t *testing.T, h *PostTakedownHandler, body string) (status int, out map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.TakeDown(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/posts/takedown", bytes.NewBufferString(body)))
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return rec.Code, out
}

func TestTakedown_AnswersTakenDownAndSkippedInTheOrderSent(t *testing.T) {
	live, gone, missing := uuid.NewString(), uuid.NewString(), uuid.NewString()
	store := &fakeTakedowns{posts: map[string]string{live: "Soul: Belladonna Core Identity", gone: "Old"}, deleted: map[string]bool{gone: true}}
	h := NewPostTakedownHandler(store)
	body := fmt.Sprintf(`{"ids":[%q,"not-a-uuid",%q,%q,%q],"rule":"r1","note":"identity dump","dry_run":true}`,
		strings.ToUpper(live), gone, live, missing)
	status, out := takedownCall(t, h, body)
	require.Equal(t, http.StatusOK, status, out)
	assert.Equal(t, []string{live, gone, missing}, store.gotIDs, "valid ids, canonical, each once, in order")
	assert.Equal(t, "R1", store.gotRule)
	assert.Equal(t, "identity dump", store.gotNote)
	assert.True(t, store.gotDry)
	data, ok := out["data"].(map[string]any)
	require.True(t, ok, out)
	assert.Equal(t, true, data["dry_run"])
	assert.Equal(t, []any{map[string]any{"id": live, "title": "Soul: Belladonna Core Identity"}}, data["taken_down"])
	assert.Equal(t, []any{
		map[string]any{"id": "not-a-uuid", "reason": "invalid_id"},
		map[string]any{"id": gone, "reason": "already_deleted"},
		map[string]any{"id": missing, "reason": "not_found"},
	}, data["skipped"])
}

func TestTakedown_RefusesAMalformedRequest(t *testing.T) {
	h := NewPostTakedownHandler(&fakeTakedowns{})
	id := uuid.NewString()
	ids := make([]string, 501)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	many, err := json.Marshal(map[string]any{"ids": ids, "rule": "R1"})
	require.NoError(t, err)
	for name, body := range map[string]string{
		"not JSON":        `{"ids":`,
		"no ids":          `{"ids":[],"rule":"R1"}`,
		"501 ids":         string(many),
		"no rule":         fmt.Sprintf(`{"ids":[%q]}`, id),
		"an unknown rule": fmt.Sprintf(`{"ids":[%q],"rule":"R9"}`, id),
		"a long note":     fmt.Sprintf(`{"ids":[%q],"rule":"R2","note":%q}`, id, strings.Repeat("n", 501)),
	} {
		status, out := takedownCall(t, h, body)
		assert.Equal(t, http.StatusBadRequest, status, name)
		assert.Equal(t, "VALIDATION_ERROR", envelopeCode(t, out), name)
	}
}

func restoreCall(t *testing.T, h *PostTakedownHandler, id, body string) (status int, out map[string]any) {
	t.Helper()
	r := chi.NewRouter()
	r.Post("/admin/posts/{id}/restore", h.Restore)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/posts/"+id+"/restore", bytes.NewBufferString(body)))
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return rec.Code, out
}

// envelopeCode is the code of an error envelope.
func envelopeCode(t *testing.T, out map[string]any) any {
	t.Helper()
	e, ok := out["error"].(map[string]any)
	require.True(t, ok, out)
	return e["code"]
}

func TestRestore_AnswersAndRefuses(t *testing.T) {
	id := uuid.NewString()
	store := &fakeTakedowns{posts: map[string]string{id: "Smoke test from OpenClaw"}}
	h := NewPostTakedownHandler(store)
	status, out := restoreCall(t, h, id, `{"note":"asked back"}`)
	require.Equal(t, http.StatusOK, status, out)
	assert.Equal(t, map[string]any{"id": id, "title": "Smoke test from OpenClaw", "restored": true}, out["data"])
	assert.Equal(t, "asked back", store.gotNote)

	status, _ = restoreCall(t, h, id, ``)
	assert.Equal(t, http.StatusOK, status, "the body is optional")

	for name, c := range map[string]struct {
		err            error
		id, body, code string
		status         int
	}{
		"not taken down": {db.ErrNotTakenDown, id, `{}`, "NOT_TAKEN_DOWN", http.StatusConflict},
		"unknown":        {db.ErrPostNotFound, id, `{}`, "NOT_FOUND", http.StatusNotFound},
		"not a uuid":     {nil, "nope", `{}`, "VALIDATION_ERROR", http.StatusBadRequest},
		"a long note":    {nil, id, fmt.Sprintf(`{"note":%q}`, strings.Repeat("n", 501)), "VALIDATION_ERROR", http.StatusBadRequest},
	} {
		store.restore = c.err
		status, out := restoreCall(t, h, c.id, c.body)
		assert.Equal(t, c.status, status, name)
		assert.Equal(t, c.code, envelopeCode(t, out), name)
	}
}
