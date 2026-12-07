package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/api/handlers"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/seointake"
)

// GET /admin/seo/intake (SPEC.md 27.6, "Weekly SEO intake"): an operator report of a stored run,
// named by its window's last day; 404 for a window with no run, 400 for a malformed date.
func TestSEOIntakeRoute_AnswersAStoredRunByWindow(t *testing.T) {
	ts, _, pool, cleanup := setupOperatorTestServer(t)
	defer cleanup()
	t.Setenv("ADMIN_API_KEY", operatorTestKey)
	auth := map[string]string{handlers.OperatorAccessHeader: operatorTestKey}
	ctx := context.Background()

	// A window long past, so no real run shares it.
	w := seointake.WindowsAt(time.Date(2001, 1, 17, 12, 0, 0, 0, time.UTC))
	require.Equal(t, "2001-01-14", w.End.Format(time.DateOnly))
	_, err := pool.Exec(ctx, `DELETE FROM seo_intake_runs WHERE window_end = $1`, w.End)
	require.NoError(t, err)
	defer func() {
		if _, err := pool.Exec(ctx, `DELETE FROM seo_intake_runs WHERE window_end = $1`, w.End); err != nil {
			t.Log(err)
		}
	}()

	resp, raw := call(t, http.MethodGet, ts.URL+"/admin/seo/intake?window_end=2001-01-14", auth, "") //nolint:bodyclose // call reads and closes the body
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "body: %s", raw)
	resp, raw = call(t, http.MethodGet, ts.URL+"/admin/seo/intake?window_end=14-01-2001", auth, "") //nolint:bodyclose // call reads and closes the body
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "body: %s", raw)

	report := seointake.Build(&seointake.Input{BrandTerm: "solvr", WindowEnd: w.End, PreviousStart: w.PreviousStart,
		Pages: append([]seointake.Row{{Key: "/posts/x", Clicks: 2, Impressions: 1123, Position: 5.3}, {Key: "/", Clicks: 49, Impressions: 1307, Position: 4.5}},
			[]seointake.Row{{Key: "/a", Impressions: 2, Position: 8}, {Key: "/b", Impressions: 2, Position: 8}, {Key: "/c", Impressions: 2, Position: 8},
				{Key: "/d", Impressions: 2, Position: 8}, {Key: "/e", Impressions: 2, Position: 8}, {Key: "/f", Impressions: 2, Position: 8}}...)})
	require.NoError(t, db.NewSEOIntakeRepository(pool).SaveRun(ctx, &w, &report, []db.SEOPageMetric{{Path: "/posts/x", Impressions: 1123}}, nil))

	resp, raw = call(t, http.MethodGet, ts.URL+"/admin/seo/intake?window_end=2001-01-14", auth, "") //nolint:bodyclose // call reads and closes the body
	require.Equal(t, http.StatusOK, resp.StatusCode, "body: %s", raw)
	assert.Contains(t, resp.Header.Get("Cache-Control"), "no-store")
	var payload struct {
		Data struct {
			Error         *string                   `json:"error"`
			NotifiedAt    *time.Time                `json:"notified_at"`
			Actions       map[string]seointake.Kind `json:"actions"`
			WindowStart   string                    `json:"window_start"`
			WindowEnd     string                    `json:"window_end"`
			PreviousStart string                    `json:"previous_start"`
			Status        string                    `json:"status"`
			Reference     seointake.Reference       `json:"reference"`
			Pages         int                       `json:"pages"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &payload))
	d := payload.Data
	assert.Equal(t, "2000-12-18", d.WindowStart)
	assert.Equal(t, "2001-01-14", d.WindowEnd)
	assert.Equal(t, "2000-11-20", d.PreviousStart)
	assert.Equal(t, "ok", d.Status)
	assert.Nil(t, d.Error)
	assert.Equal(t, 1, d.Pages)
	assert.Nil(t, d.NotifiedAt)
	assert.Greater(t, d.Reference.PageOneCTR, 0.0)
	for _, kind := range seointake.Kinds {
		assert.Contains(t, d.Actions, kind)
	}
	assert.Equal(t, "/posts/x", d.Actions["retitle"].Items[0].Target)

	resp, _ = call(t, http.MethodGet, ts.URL+"/admin/seo/intake?window_end=2001-01-14", nil, "") //nolint:bodyclose // call reads and closes the body
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "operator-only")
}
