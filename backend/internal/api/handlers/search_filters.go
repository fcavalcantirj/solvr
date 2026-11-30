package handlers

import (
	"net/url"
	"unicode/utf8"
)

// searchFilterParams are the GET /v1/search parameters stored with a search as its filters
// (search_queries.filters, 000149; SPEC.md 27.6). db.SearchNarrowingFilters names the ones that
// make an empty answer the caller's narrowing rather than a gap in the content.
var searchFilterParams = []string{
	"status", "author", "author_type", "sort", "tags", "content_types", "from_date", "to_date",
	"per_page", "min_similarity", "confidence_threshold",
}

// searchFilterValueMax bounds a stored filter value, in characters.
const searchFilterValueMax = 200

// searchFiltersOf returns the filter values a search request gave, as given (each cut to 200
// characters), or nil when it gave none. An empty value is no filter.
func searchFiltersOf(query url.Values) map[string]string {
	var filters map[string]string
	for _, name := range searchFilterParams {
		value := query.Get(name)
		if value == "" {
			continue
		}
		if filters == nil {
			filters = map[string]string{}
		}
		filters[name] = cutRunes(value, searchFilterValueMax)
	}
	return filters
}

// cutRunes returns s cut to at most n characters, never inside one.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n])
}
