package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A fake Google: the token endpoint, Search Console and the GA4 Data API, on one server.
type fakeGoogle struct {
	srv        *httptest.Server
	ga4Path    string
	gscBodies  []map[string]any
	gscPaths   []string
	ga4Bodies  []map[string]any
	authSeen   []string
	pageRows   int // rows Search Console holds for a "page" query
	failStatus int // when set, every data call answers this status
	tokens     atomic.Int32
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	f := &fakeGoogle{pageRows: 3}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", r.Form.Get("grant_type"))
		assert.NotEmpty(t, r.Form.Get("assertion"))
		f.tokens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `{"access_token":"fake-token","token_type":"Bearer","expires_in":3600}`)
		assert.NoError(t, err)
	})
	mux.HandleFunc("/webmasters/v3/sites/", func(w http.ResponseWriter, r *http.Request) {
		f.authSeen = append(f.authSeen, r.Header.Get("Authorization"))
		f.gscPaths = append(f.gscPaths, r.URL.EscapedPath())
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		f.gscBodies = append(f.gscBodies, body)
		if f.failStatus != 0 {
			w.WriteHeader(f.failStatus)
			_, err := io.WriteString(w, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"User does not have sufficient permission"}}`)
			assert.NoError(t, err)
			return
		}
		limitF, okLimit := body["rowLimit"].(float64)
		startF, okStart := body["startRow"].(float64)
		assert.True(t, okLimit && okStart, "rowLimit and startRow are sent on every request")
		limit, start := int(limitF), int(startF)
		var rows []map[string]any
		for i := start; i < f.pageRows && i < start+limit; i++ {
			rows = append(rows, map[string]any{"keys": []string{"https://solvr.dev/p" + string(rune('a'+i))},
				"clicks": float64(i), "impressions": float64(10 * (i + 1)), "ctr": 0.1, "position": 4.5})
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"rows": rows}))
	})
	mux.HandleFunc("/v1beta/", func(w http.ResponseWriter, r *http.Request) {
		f.authSeen = append(f.authSeen, r.Header.Get("Authorization"))
		f.ga4Path = r.URL.Path
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		f.ga4Bodies = append(f.ga4Bodies, body)
		offset := 0
		if v, ok := body["offset"].(float64); ok {
			offset = int(v)
		}
		all := [][3]string{{"/connect", "8", "6"}, {"/", "6", "4"}, {"/blog", "1", "1"}}
		var rows []map[string]any
		for i := offset; i < len(all) && i < offset+2; i++ {
			rows = append(rows, map[string]any{
				"dimensionValues": []map[string]string{{"value": all[i][0]}},
				"metricValues":    []map[string]string{{"value": all[i][1]}, {"value": all[i][2]}},
			})
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"rowCount": len(all), "rows": rows}))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// serviceAccountJSON is a key file like the one Google hands out, with its token_uri at the fake.
func serviceAccountJSON(t *testing.T, tokenURI string) []byte {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	raw, err := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "test", "private_key_id": "kid",
		"private_key": pemKey, "client_email": "intake@test.iam.gserviceaccount.com",
		"client_id": "1", "token_uri": tokenURI,
	})
	require.NoError(t, err)
	// The env holds the file with its line breaks removed (ep_env_add.sh); JSON keeps "\n" escapes.
	return []byte(strings.ReplaceAll(string(raw), "\n", ""))
}

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestGoogleSearchData_SignsInWithTheServiceAccountAndPagesSearchConsole(t *testing.T) {
	f := newFakeGoogle(t)
	g, err := NewGoogleSearchData(serviceAccountJSON(t, f.srv.URL+"/token"), "sc-domain:solvr.dev", "523300499",
		WithGoogleEndpoints(f.srv.URL+"/webmasters/v3", f.srv.URL+"/v1beta"), WithSearchConsolePageSize(2))
	require.NoError(t, err)

	rows, err := g.SearchRows(context.Background(), day("2026-11-02"), day("2026-11-29"), "page")
	require.NoError(t, err)
	require.Len(t, rows, 3, "two pages of two rows: the second page is short, so paging stops")
	assert.Equal(t, "https://solvr.dev/pc", rows[2].Key)
	assert.Equal(t, 30.0, rows[2].Impressions)
	assert.Equal(t, 2.0, rows[2].Clicks)
	assert.Equal(t, 4.5, rows[2].Position)

	require.Len(t, f.gscBodies, 2)
	assert.Equal(t, "/webmasters/v3/sites/sc-domain:solvr.dev/searchAnalytics/query", f.gscPaths[0],
		"the form Search Console answered 200 to, live, on 2026-12-07")
	assert.Equal(t, "2026-11-02", f.gscBodies[0]["startDate"])
	assert.Equal(t, "2026-11-29", f.gscBodies[0]["endDate"])
	assert.Equal(t, "final", f.gscBodies[0]["dataState"])
	assert.Equal(t, []any{"page"}, f.gscBodies[0]["dimensions"])
	assert.Equal(t, 0.0, f.gscBodies[0]["startRow"])
	assert.Equal(t, 2.0, f.gscBodies[1]["startRow"])
	assert.Equal(t, int32(1), f.tokens.Load(), "one token serves both calls")
	for _, a := range f.authSeen {
		assert.Equal(t, "Bearer fake-token", a)
	}
}

func TestGoogleSearchData_ReadsGA4SessionsByPathAcrossPages(t *testing.T) {
	f := newFakeGoogle(t)
	g, err := NewGoogleSearchData(serviceAccountJSON(t, f.srv.URL+"/token"), "sc-domain:solvr.dev", "523300499",
		WithGoogleEndpoints(f.srv.URL+"/webmasters/v3", f.srv.URL+"/v1beta"), WithGA4PageSize(2))
	require.NoError(t, err)

	sessions, err := g.PageSessions(context.Background(), day("2026-11-02"), day("2026-11-29"))
	require.NoError(t, err)
	assert.Equal(t, map[string]PageSessions{
		"/connect": {Sessions: 8, Engaged: 6}, "/": {Sessions: 6, Engaged: 4}, "/blog": {Sessions: 1, Engaged: 1},
	}, sessions)
	assert.Equal(t, "/v1beta/properties/523300499:runReport", f.ga4Path)
	require.Len(t, f.ga4Bodies, 2)
	assert.Equal(t, 2.0, f.ga4Bodies[1]["offset"])
}

func TestGoogleSearchData_NoGA4PropertyReadsNoSessions(t *testing.T) {
	f := newFakeGoogle(t)
	g, err := NewGoogleSearchData(serviceAccountJSON(t, f.srv.URL+"/token"), "sc-domain:solvr.dev", "",
		WithGoogleEndpoints(f.srv.URL+"/webmasters/v3", f.srv.URL+"/v1beta"))
	require.NoError(t, err)
	sessions, err := g.PageSessions(context.Background(), day("2026-11-02"), day("2026-11-29"))
	require.NoError(t, err)
	assert.Empty(t, sessions)
	assert.Empty(t, f.ga4Bodies, "GA4 is not called")
}

func TestGoogleSearchData_GoogleErrorsNameTheStatus(t *testing.T) {
	f := newFakeGoogle(t)
	f.failStatus = http.StatusForbidden
	g, err := NewGoogleSearchData(serviceAccountJSON(t, f.srv.URL+"/token"), "sc-domain:solvr.dev", "",
		WithGoogleEndpoints(f.srv.URL+"/webmasters/v3", f.srv.URL+"/v1beta"))
	require.NoError(t, err)
	_, err = g.SearchRows(context.Background(), day("2026-11-02"), day("2026-11-29"), "query")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
	assert.Contains(t, err.Error(), "PERMISSION_DENIED")
}

func TestGoogleSearchData_RefusesABadKeyOrNoSite(t *testing.T) {
	_, err := NewGoogleSearchData([]byte(`{"type":"service_account"`), "sc-domain:solvr.dev", "")
	assert.Error(t, err, "truncated JSON")
	_, err = NewGoogleSearchData([]byte(`{"type":"authorized_user"}`), "sc-domain:solvr.dev", "")
	assert.Error(t, err, "not a service account key")
	f := newFakeGoogle(t)
	_, err = NewGoogleSearchData(serviceAccountJSON(t, f.srv.URL+"/token"), "", "")
	assert.Error(t, err, "no Search Console property")
}
