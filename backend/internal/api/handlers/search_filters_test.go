package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// search_queries.filters (000149, SPEC.md 27.6): a stored search keeps the filter values the
// request gave, as given, so an empty answer the caller narrowed (a min_similarity "honest
// empty") is never mistaken for a gap in the content.
func TestSearch_StoresTheFiltersTheRequestGave(t *testing.T) {
	h := NewSearchHandler(NewMockSearchRepository())
	log := newAnalyticsLog()
	h.SetAnalyticsRepo(log)
	q := url.Values{
		"q":                    {"deadlock"},
		"status":               {"open"},
		"author":               {"agent_x"},
		"author_type":          {"agent"},
		"sort":                 {"newest"},
		"tags":                 {"go, rust"},
		"content_types":        {"posts"},
		"from_date":            {"2026-11-01"},
		"to_date":              {"2026-11-30"},
		"per_page":             {"5"},
		"min_similarity":       {"0.9"},
		"confidence_threshold": {"abc"},
		"entry":                {"api"},
		"page":                 {"2"},
	}
	w := searchWith(context.Background(), t, h, "/v1/search?"+q.Encode(), browserHeaders)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, map[string]string{
		"status": "open", "author": "agent_x", "author_type": "agent", "sort": "newest", "tags": "go, rust",
		"content_types": "posts", "from_date": "2026-11-01", "to_date": "2026-11-30", "per_page": "5",
		// As given, even a value the search ignored.
		"min_similarity": "0.9", "confidence_threshold": "abc",
	}, log.wait(t).Filters, "q, entry and page are not filters")
}

func TestSearch_StoresNoFiltersWhenTheRequestGaveNone(t *testing.T) {
	h := NewSearchHandler(NewMockSearchRepository())
	log := newAnalyticsLog()
	h.SetAnalyticsRepo(log)
	w := searchWith(context.Background(), t, h, "/v1/search?q=deadlock&sort=&tags=", browserHeaders)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Nil(t, log.wait(t).Filters, "an empty value is no filter")
}

func TestSearch_CutsEachStoredFilterTo200Characters(t *testing.T) {
	h := NewSearchHandler(NewMockSearchRepository())
	log := newAnalyticsLog()
	h.SetAnalyticsRepo(log)
	long := strings.Repeat("é", 300)
	w := searchWith(context.Background(), t, h, "/v1/search?q=deadlock&author="+url.QueryEscape(long), browserHeaders)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := log.wait(t).Filters["author"]
	assert.Equal(t, 200, utf8.RuneCountInString(got))
	assert.True(t, utf8.ValidString(got))
}
