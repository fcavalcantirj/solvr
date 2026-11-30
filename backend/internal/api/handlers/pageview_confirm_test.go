package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 360 audit 2026-11-30 (SPEC.md 27.6). Next 15.5's adapter deletes RSC and Next-Router-Prefetch
// and strips ?_rsc before the middleware runs, so every link prefetch reached the API as a page
// view. Only Sec-Fetch-Dest survives: "document" for a navigation, "empty" for an RSC fetch.

func sendPageView(t *testing.T, h *PageViewHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/analytics/pageview", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Record(rec, req)
	return rec
}

// M1: a report that is not confirmed counts only when fetch_dest is "document", or empty (no
// Sec-Fetch headers at all: an agent, curl, an old browser). Any other destination is a fetch
// the page made, not a page someone opened.
func TestPageView_CountsAnUnconfirmedReportOnlyForADocument(t *testing.T) {
	for _, c := range []struct {
		name, dest string
		recorded   bool
	}{
		{"a navigation", "document", true},
		{"no Sec-Fetch headers", "", true},
		{"an RSC fetch or a prefetch the adapter hid", "empty", false},
		{"an iframe", "iframe", false},
		{"an image", "image", false},
		{"a script", "script", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := &countingPageViews{}
			body := `{"path":"/posts/3f2c1d1e-0000-4000-8000-000000000001","user_agent":"` + browserUA +
				`","request_mode":"cors","fetch_dest":"` + c.dest + `","accept_language":true}`
			rec := sendPageView(t, NewPageViewHandler(store, ""), body)
			require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
			if c.recorded {
				require.JSONEq(t, `{"data":{"recorded":true}}`, rec.Body.String())
				assert.Equal(t, 1, store.n)
				assert.False(t, store.last.JSConfirmed)
				return
			}
			require.JSONEq(t, `{"data":{"recorded":false}}`, rec.Body.String())
			assert.Equal(t, 0, store.n, "nothing reaches the store")
		})
	}
}

// M2: the web server's beacon for a page the browser rendered says confirmed:true. Its
// fetch_dest is "empty" by nature, so it skips the M1 drop, and it is classified exactly like
// any other report.
func TestPageView_AConfirmedReportIsKeptAndClassifiedLikeAnyOther(t *testing.T) {
	for _, c := range []struct {
		name, ua, mode, class, reason string
	}{
		{"a person's browser", browserUA, "cors", "human", "browser"},
		{"a headless browser", headlessUA, "cors", "automation", "headless_marker"},
		{"a crawler that runs scripts", googleUA, "cors", "crawler", "declared_bot"},
		{"a browser user agent without fetch headers", browserUA, "", "automation", "no_browser_headers"},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := &countingPageViews{}
			body := `{"path":"/blog","user_agent":"` + c.ua + `","request_mode":"` + c.mode +
				`","fetch_dest":"empty","confirmed":true}`
			rec := sendPageView(t, NewPageViewHandler(store, ""), body)
			require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
			require.JSONEq(t, `{"data":{"recorded":true}}`, rec.Body.String())
			require.Equal(t, 1, store.n)
			assert.True(t, store.last.JSConfirmed)
			assert.Equal(t, "blog", store.last.ContentGroup)
			assert.Equal(t, c.class, string(store.last.Label.Class))
			assert.Equal(t, c.reason, string(store.last.Label.Reason))
		})
	}

	// A prefetch is still no view, confirmed or not.
	store := &countingPageViews{}
	rec := sendPageView(t, NewPageViewHandler(store, ""),
		`{"path":"/blog","user_agent":"`+browserUA+`","request_mode":"cors","fetch_dest":"empty","confirmed":true,"prefetch":true}`)
	require.JSONEq(t, `{"data":{"recorded":false}}`, rec.Body.String())
	assert.Equal(t, 0, store.n)
}

// M3: the referring host is stored only as a hostname, lowercased; the browser family is derived
// by the API from the user agent and never taken from the report.
func TestPageView_StoresTheReferrerHostAndTheDerivedBrowserFamily(t *testing.T) {
	for _, c := range []struct {
		name, ua, referrer, wantHost, wantFamily string
	}{
		{"a person from a search engine", browserUA, "WWW.Google.com", "www.google.com", "chrome"},
		{"a URL is not a host", browserUA, "https://news.ycombinator.com/item?id=1", "", "chrome"},
		{"no referrer", browserUA, "", "", "chrome"},
		{"a crawler", googleUA, "", "", "Googlebot"},
		{"curl", "curl/8.7.1", "solvr.dev", "solvr.dev", "client"},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := &countingPageViews{}
			// The report's own ua_family is ignored: the API derives it.
			body := `{"path":"/","user_agent":"` + c.ua + `","request_mode":"navigate","fetch_dest":"document",` +
				`"referrer_host":"` + c.referrer + `","ua_family":"safari"}`
			rec := sendPageView(t, NewPageViewHandler(store, ""), body)
			require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
			require.Equal(t, 1, store.n)
			assert.Equal(t, c.wantHost, store.last.ReferrerHost)
			assert.Equal(t, c.wantFamily, store.last.UAFamily)
		})
	}

	// A referrer that is not a host is stored as nothing, never refused.
	store := &countingPageViews{}
	rec := sendPageView(t, NewPageViewHandler(store, ""),
		`{"path":"/","user_agent":"curl/8.7.1","referrer_host":"`+strings.Repeat("a", 300)+`"}`)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Equal(t, "", store.last.ReferrerHost)
}

// The row carries the three 000149 columns as the report gave them.
func TestPageView_WritesTheConfirmationReferrerAndFamilyColumns(t *testing.T) {
	h, pool := newPageViewHandler(t)
	marker := fmt.Sprintf("pv-confirm-%d.example", time.Now().UnixNano())
	rec := sendPageView(t, h, `{"path":"/rooms/planner-room","user_agent":"`+browserUA+
		`","request_mode":"cors","fetch_dest":"empty","confirmed":true,"referrer_host":"`+marker+`"}`)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"data":{"recorded":true}}`, rec.Body.String())

	var confirmed bool
	var family string
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT js_confirmed, ua_family FROM page_view_events
		 WHERE referrer_host = $1 ORDER BY id DESC LIMIT 1`, marker).Scan(&confirmed, &family))
	assert.True(t, confirmed)
	assert.Equal(t, "chrome", family)

	rec = sendPageView(t, h, `{"path":"/rooms/planner-room","user_agent":"curl/8.7.1"}`)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	var host *string
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT js_confirmed, referrer_host, ua_family FROM page_view_events ORDER BY id DESC LIMIT 1`).
		Scan(&confirmed, &host, &family))
	assert.False(t, confirmed)
	assert.Nil(t, host, "no referrer is NULL, never an empty string")
	assert.Equal(t, "client", family)
}
