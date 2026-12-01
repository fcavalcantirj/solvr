package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/traffic"
)

// POST /v1/analytics/vitals and GET /admin/traffic/vitals (SPEC.md 27.6, SEO 360 re-measure of
// 2026-12-01): the site's web server forwards each Core Web Vital a browser measured on a page it
// showed; the API stores the kind of page, the metric, its value, the view's class and browser
// family, and reports the 75th percentile per kind of page to the operator.

type fakeWebVitals struct {
	since time.Time
	err   error
	got   []db.WebVitalSample
	rows  []db.WebVitalRow
}

func (f *fakeWebVitals) Record(_ context.Context, s *db.WebVitalSample) error {
	if f.err != nil {
		return f.err
	}
	f.got = append(f.got, *s)
	return nil
}

func (f *fakeWebVitals) Report(_ context.Context, since time.Time) ([]db.WebVitalRow, error) {
	f.since = since
	return f.rows, f.err
}

const chromeUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

func postVital(h *WebVitalsHandler, body, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/analytics/vitals", strings.NewReader(body))
	if secret != "" {
		req.Header.Set(webReportHeader, secret)
	}
	w := httptest.NewRecorder()
	h.Record(w, req)
	return w
}

func TestWebVitals_RecordsTheKindOfPageTheMetricAndTheClass(t *testing.T) {
	store := &fakeWebVitals{}
	h := NewWebVitalsHandler(store, "s3cret")
	w := postVital(h, `{"path":"/blog/a-post","metric":"LCP","value":2312.5,"user_agent":"`+chromeUA+`","sec_ch_ua":"\"Chromium\";v=\"141\"","request_mode":"cors"}`, "s3cret")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	assert.JSONEq(t, `{"data":{"recorded":true}}`, w.Body.String())
	require.Len(t, store.got, 1)
	got := store.got[0]
	assert.Equal(t, "blog", got.ContentGroup)
	assert.Equal(t, "LCP", got.Metric)
	assert.Equal(t, 2312.5, got.Value)
	assert.Equal(t, traffic.Human, got.Label.Class)
	assert.Equal(t, "chrome", got.UAFamily)
}

func TestWebVitals_TakesReportsOnlyFromTheWebServer(t *testing.T) {
	store := &fakeWebVitals{}
	h := NewWebVitalsHandler(store, "s3cret")
	for _, secret := range []string{"", "wrong"} {
		w := postVital(h, `{"path":"/","metric":"CLS","value":0.01}`, secret)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	}
	assert.Empty(t, store.got)
}

func TestWebVitals_RefusesWhatIsNotAVital(t *testing.T) {
	store := &fakeWebVitals{}
	h := NewWebVitalsHandler(store, "")
	for _, body := range []string{
		`{"path":"/","metric":"FID","value":10}`,
		`{"path":"/","metric":"LCP","value":-1}`,
		`{"path":"/","metric":"LCP","value":600001}`,
		`{"path":"/","metric":"CLS","value":11}`,
		`{"path":"nope","metric":"LCP","value":10}`,
		`{"path":"/","metric":"LCP"}`,
		`not json`,
	} {
		w := postVital(h, body, "")
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
	}
	assert.Empty(t, store.got)
}

func TestWebVitals_AFailedWriteIsNeverAnErrorForTheWebServer(t *testing.T) {
	h := NewWebVitalsHandler(&fakeWebVitals{err: errors.New("db down")}, "")
	w := postVital(h, `{"path":"/","metric":"INP","value":80}`, "")
	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.JSONEq(t, `{"data":{"recorded":false}}`, w.Body.String())
}

func TestWebVitals_ReportsTheWindowToTheOperator(t *testing.T) {
	store := &fakeWebVitals{rows: []db.WebVitalRow{{ContentGroup: "post", Metric: "LCP", Samples: 4, P75: 2550, Good: 3, NeedsImprovement: 1}}}
	h := NewWebVitalsHandler(store, "")
	w := httptest.NewRecorder()
	h.Report(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/traffic/vitals?window=30d", http.NoBody))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data struct {
			Window string           `json:"window"`
			Rows   []db.WebVitalRow `json:"rows"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "30d", body.Data.Window)
	assert.Equal(t, store.rows, body.Data.Rows)
	assert.WithinDuration(t, time.Now().Add(-30*24*time.Hour), store.since, time.Minute)

	w = httptest.NewRecorder()
	h.Report(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/traffic/vitals?window=1y", http.NoBody))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
