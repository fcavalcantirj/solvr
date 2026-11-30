package db

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The filters a search request gave (search_queries.filters, 000149; SPEC.md 27.6).
//
// An empty answer to a search the caller narrowed (a min_similarity "honest empty", a tag, an
// author, a date range…) says what the caller asked for, not that the content has a gap. Every
// zero-result figure counts only the empty answers nobody narrowed (zeroResultGapExpr); the
// search itself still counts.

// SearchNarrowingFilters are the filters that narrow what a search can find. sort, per_page and
// confidence_threshold change the order, the page or the verdict, never the matches.
var SearchNarrowingFilters = []string{
	"min_similarity", "tags", "status", "author", "author_type", "content_types", "from_date", "to_date",
}

// zeroResultGapExpr is the one test of a zero-result search for every report that counts them:
// no result, and no filter that narrowed the search. It reads search_queries' columns (directly
// or through counted_search_queries).
var zeroResultGapExpr = "(results_count = 0 AND NOT (COALESCE(filters, '{}'::jsonb) ?| ARRAY['" +
	strings.Join(SearchNarrowingFilters, "', '") + "']))"

// searchFiltersJSON is the jsonb value stored for a search's filters: NULL when it gave none.
func searchFiltersJSON(filters map[string]string) (any, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		return nil, fmt.Errorf("encode search filters: %w", err)
	}
	return string(raw), nil
}
