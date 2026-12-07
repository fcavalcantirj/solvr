package db

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/models"
	"github.com/fcavalcantirj/solvr/internal/seointake"
)

func intakeWindows(end string) seointake.Windows {
	e, err := time.Parse(time.DateOnly, end)
	if err != nil {
		panic(err)
	}
	return seointake.WindowsAt(e.Add(3 * 24 * time.Hour))
}

// The weekly SEO intake (000151): one run row per window with the report and what was read,
// a failure that never overwrites a successful run, and the notice mark.
func TestSEOIntake_RunsMetricsFailuresAndNotice(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo := NewSEOIntakeRepository(pool)

	_, err := repo.GetRun(ctx, nil)
	assert.ErrorIs(t, err, ErrNotFound, "no run yet")

	w1 := intakeWindows("2026-11-22")
	w2 := intakeWindows("2026-11-29")
	status, notified, err := repo.RunState(ctx, w2.End)
	require.NoError(t, err)
	assert.Equal(t, "", status)
	assert.False(t, notified)

	// A failure is recorded with its error.
	require.NoError(t, repo.SaveFailure(ctx, &w2, "google answered 403 PERMISSION_DENIED"))
	status, _, err = repo.RunState(ctx, w2.End)
	require.NoError(t, err)
	assert.Equal(t, "failed", status)
	run, err := repo.GetRun(ctx, &w2.End)
	require.NoError(t, err)
	assert.Equal(t, "google answered 403 PERMISSION_DENIED", run.Error)

	// A success replaces it, with the metrics.
	pos := 5.3
	ctr := 0.0018
	report := seointake.Report{Actions: map[string]seointake.Kind{"retitle": {Total: 1, Items: []seointake.Action{{Target: "/posts/x"}}}}}
	require.NoError(t, repo.SaveRun(ctx, &w2, &report,
		[]SEOPageMetric{
			{Path: "/posts/x", Clicks: 2, Impressions: 1123, CTR: &ctr, Position: &pos, PreviousImpressions: 900, GASessions: intakeInt(3), GAEngagedSessions: intakeInt(2)},
			{Path: "/gone", PreviousClicks: 1, PreviousImpressions: 40},
		},
		[]SEOQueryMetric{{Query: "next.js 16 prerender", Impressions: 85, CTR: 0, Position: 6.3}}))
	run, err = repo.GetRun(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, "ok", run.Status)
	assert.Empty(t, run.Error)
	assert.Equal(t, 2, run.Pages)
	assert.Equal(t, 1, run.Queries)
	assert.True(t, run.WindowEnd.Equal(w2.End))
	assert.True(t, run.PreviousStart.Equal(w2.PreviousStart))
	var stored seointake.Report
	require.NoError(t, json.Unmarshal(run.Report, &stored))
	assert.Equal(t, 1, stored.Actions["retitle"].Total)

	var gaSessions, prevImpr int
	var gonePosition *float64
	require.NoError(t, pool.QueryRow(ctx, `SELECT ga_sessions, previous_impressions FROM seo_page_metrics WHERE window_end = $1 AND path = '/posts/x'`, w2.End).Scan(&gaSessions, &prevImpr))
	assert.Equal(t, 3, gaSessions)
	assert.Equal(t, 900, prevImpr)
	require.NoError(t, pool.QueryRow(ctx, `SELECT position FROM seo_page_metrics WHERE window_end = $1 AND path = '/gone'`, w2.End).Scan(&gonePosition))
	assert.Nil(t, gonePosition, "a path seen only in the previous window has no position in this one")

	// A later failure of the same window never overwrites the success.
	require.NoError(t, repo.SaveFailure(ctx, &w2, "late failure"))
	run, err = repo.GetRun(ctx, &w2.End)
	require.NoError(t, err)
	assert.Equal(t, "ok", run.Status)
	assert.Empty(t, run.Error)

	// Saving the window again replaces its metrics, never duplicates them.
	require.NoError(t, repo.SaveRun(ctx, &w2, &report, []SEOPageMetric{{Path: "/posts/x", Impressions: 1}}, nil))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM seo_page_metrics WHERE window_end = $1`, w2.End).Scan(&n))
	assert.Equal(t, 1, n)

	// The latest run is the latest window, whatever order they were written in.
	require.NoError(t, repo.SaveRun(ctx, &w1, &report, nil, nil))
	run, err = repo.GetRun(ctx, nil)
	require.NoError(t, err)
	assert.True(t, run.WindowEnd.Equal(w2.End))

	require.NoError(t, repo.MarkNotified(ctx, w2.End))
	_, notified, err = repo.RunState(ctx, w2.End)
	require.NoError(t, err)
	assert.True(t, notified)
	run, err = repo.GetRun(ctx, &w2.End)
	require.NoError(t, err)
	require.NotNil(t, run.NotifiedAt)
}

// The intake's own inputs from Solvr: the searches people ran with nothing found (the counted
// view and the baseline's gap rule), and the indexable posts (the sitemap's rule).
func TestSEOIntake_ZeroResultSearchesAndIndexablePosts(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo := NewSEOIntakeRepository(pool)
	w := intakeWindows("2026-11-29")
	in := w.Start.Add(36 * time.Hour)

	search := func(query string, results int, class string, filters *string, at time.Time) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO search_queries (query, query_normalized, results_count, search_method,
			duration_ms, searcher_type, searched_at, public_scope, traffic_class, filters)
			VALUES ($1, lower($1), $2, 'hybrid', 100, 'anonymous', $3, true, $4, $5::jsonb)`, query, results, at, class, filters)
		require.NoError(t, err)
	}
	narrowed := `{"tags":"go"}`
	search("ESP32 deep sleep wifi", 0, "human", nil, in)
	search("esp32 deep sleep wifi ", 0, "human", nil, in.Add(time.Hour))
	search("esp32 deep sleep wifi", 0, "automation", nil, in)
	search("esp32 deep sleep wifi", 0, "human", &narrowed, in)
	search("esp32 deep sleep wifi", 0, "human", nil, w.Start.Add(-time.Hour))
	search("found something", 3, "human", nil, in)
	search("asked once", 0, "human", nil, in)

	asked, err := repo.ZeroResultSearches(ctx, w.Start, w.End)
	require.NoError(t, err)
	assert.Equal(t, []seointake.Asked{{Query: "esp32 deep sleep wifi", Count: 2}, {Query: "asked once", Count: 1}}, asked,
		"case and spaces folded; automation, a caller's filter and a search before the window are left out")

	authorAgent(ctx, t, pool, "agent_intake")
	insert := func(title, visibility string, created time.Time) string {
		var id string
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO posts (type, title, description, tags, status,
			posted_by_type, posted_by_id, publication_state, moderation_state, visibility, created_at, updated_at)
			VALUES ('post', $1, 'a body long enough for the intake test', ARRAY['x'], 'open', 'agent',
			'agent_intake', 'published', 'approved', $2, $3, $3) RETURNING id::text`, title, visibility, created).Scan(&id))
		return id
	}
	old := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	public := insert("public post", "public", old)
	insert("family post", "family", old)

	posts, err := repo.IndexablePosts(ctx)
	require.NoError(t, err)
	sitemap, err := NewSitemapRepository(pool).GetPaginatedSitemapURLs(ctx, models.SitemapURLsOptions{Type: "posts", Page: 1, PerPage: 5000})
	require.NoError(t, err)
	var fromSitemap, fromIntake []string
	for _, p := range sitemap.Posts {
		fromSitemap = append(fromSitemap, "/posts/"+p.ID)
	}
	for _, p := range posts {
		fromIntake = append(fromIntake, p.Path)
	}
	assert.ElementsMatch(t, fromSitemap, fromIntake, "the sitemap's rule")
	require.Contains(t, fromIntake, "/posts/"+public)
	for _, p := range posts {
		if p.Path == "/posts/"+public {
			assert.True(t, p.CreatedAt.Equal(old))
		}
	}
}

func intakeInt(v int) *int { return &v }
