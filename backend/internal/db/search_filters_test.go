package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/models"
)

// search_queries.filters (000149, SPEC.md 27.6): a search stores the filter values it was given,
// and an empty answer the caller narrowed is no content gap. Every zero-result figure leaves it
// out; the search itself still counts.
func TestSearchFilters_StoredAndLeftOutOfEveryZeroResultFigure(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx := context.Background()
	repo := NewSearchAnalyticsRepository(pool)
	now := time.Now().UTC().Add(-time.Hour)

	insert := func(query string, results int, filters map[string]string) {
		t.Helper()
		require.NoError(t, repo.Insert(ctx, models.SearchQuery{
			Query: query, QueryNormalized: query, ResultsCount: results, SearchMethod: "hybrid", DurationMs: 9,
			SearcherType: "agent", Page: 1, SearchedAt: now, Filters: filters,
		}))
	}
	insert("gap one", 0, nil)
	insert("gap one", 0, map[string]string{"sort": "newest", "per_page": "5", "confidence_threshold": "0.8"})
	insert("honest empty", 0, map[string]string{"min_similarity": "0.9"})
	insert("narrowed by tag", 0, map[string]string{"tags": "go,rust"})
	insert("narrowed by date", 0, map[string]string{"from_date": "2026-11-01", "to_date": "2026-11-02"})
	insert("narrowed by author", 0, map[string]string{"author": "a1", "author_type": "agent", "status": "open", "content_types": "posts"})
	insert("found", 4, map[string]string{"min_similarity": "0.5"})
	insert("found", 4, nil)

	// The filters are stored as given; no filter is NULL, never an empty object.
	var stored *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT filters::text FROM search_queries WHERE query = 'honest empty'`).Scan(&stored))
	require.NotNil(t, stored)
	assert.JSONEq(t, `{"min_similarity": "0.9"}`, *stored)
	var nulls int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM search_queries WHERE filters IS NULL`).Scan(&nulls))
	assert.Equal(t, 2, nulls)

	// /admin/search-analytics: the zero-result list and rate.
	zero, err := repo.GetZeroResults(ctx, 7, 20)
	require.NoError(t, err)
	require.Len(t, zero, 1, "only the empty answers nobody narrowed: %+v", zero)
	assert.Equal(t, "gap one", zero[0].Query)
	assert.Equal(t, 2, zero[0].Count, "a sort, a page size or a confidence bar narrows nothing")
	summary, err := repo.GetSummary(ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, 8, summary.TotalSearches, "every search still counts")
	assert.InDelta(t, 2.0/8.0, summary.ZeroResultRate, 1e-9)

	// GET /v1/data/*: the public zero-result rate.
	breakdown, err := NewDataAnalyticsRepository(pool).GetBreakdown(ctx, "7d", false)
	require.NoError(t, err)
	assert.Equal(t, 8, breakdown.TotalSearches)
	assert.InDelta(t, 2.0/8.0, breakdown.ZeroResultRate, 1e-9)

	// /admin/return-usage: the language buckets.
	buckets, err := NewReturnUsageRepository(pool).languageDemand(ctx, now.Add(-time.Hour), now.Add(time.Hour))
	require.NoError(t, err)
	for _, b := range buckets {
		if b.Bucket == "latin_other" {
			assert.Equal(t, 8, b.Queries)
			assert.Equal(t, 2, b.ZeroResults)
		}
	}
}
