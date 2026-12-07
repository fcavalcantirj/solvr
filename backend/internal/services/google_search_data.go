package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"golang.org/x/oauth2/google"

	"github.com/fcavalcantirj/solvr/internal/seointake"
)

// GoogleSearchData reads Search Console and the GA4 Data API with a Google service account
// (SPEC.md 27.6, "Weekly SEO intake"). It asks only for the two read-only scopes.
type GoogleSearchData struct {
	client      *http.Client
	gscBase     string
	ga4Base     string
	site        string
	ga4Property string
	gscPageSize int
	ga4PageSize int
}

const (
	defaultGSCBase = "https://www.googleapis.com/webmasters/v3"
	defaultGA4Base = "https://analyticsdata.googleapis.com/v1beta"
	// Search Console answers at most 25,000 rows a request; GA4 at most 250,000, 10,000 is plenty.
	defaultGSCPageSize = 25000
	defaultGA4PageSize = 10000
	// maxGooglePages bounds paging, so a misbehaving answer can never loop forever.
	maxGooglePages = 40
	// maxGoogleBody bounds one answer's size.
	maxGoogleBody = 64 << 20
	googleTimeout = 60 * time.Second
)

// GoogleSearchDataOption changes a default (tests point the client at a fake Google).
type GoogleSearchDataOption func(*GoogleSearchData)

// WithGoogleEndpoints sets the Search Console and GA4 Data API base URLs.
func WithGoogleEndpoints(gscBase, ga4Base string) GoogleSearchDataOption {
	return func(g *GoogleSearchData) { g.gscBase, g.ga4Base = gscBase, ga4Base }
}

// WithSearchConsolePageSize sets the rows asked per Search Console request.
func WithSearchConsolePageSize(n int) GoogleSearchDataOption {
	return func(g *GoogleSearchData) { g.gscPageSize = n }
}

// WithGA4PageSize sets the rows asked per GA4 request.
func WithGA4PageSize(n int) GoogleSearchDataOption {
	return func(g *GoogleSearchData) { g.ga4PageSize = n }
}

// NewGoogleSearchData signs in with a service account key (the JSON file Google hands out) for the
// Search Console property site and, when ga4Property is set, the GA4 property.
func NewGoogleSearchData(keyJSON []byte, site, ga4Property string, opts ...GoogleSearchDataOption) (*GoogleSearchData, error) {
	if site == "" {
		return nil, errors.New("no Search Console property")
	}
	var probe struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(keyJSON, &probe); err != nil {
		return nil, fmt.Errorf("service account key is not JSON: %w", err)
	}
	if probe.Type != "service_account" {
		return nil, fmt.Errorf("key type %q is not service_account", probe.Type)
	}
	cfg, err := google.JWTConfigFromJSON(keyJSON,
		"https://www.googleapis.com/auth/webmasters.readonly",
		"https://www.googleapis.com/auth/analytics.readonly")
	if err != nil {
		return nil, fmt.Errorf("service account key: %w", err)
	}
	client := cfg.Client(context.Background())
	client.Timeout = googleTimeout
	g := &GoogleSearchData{
		client: client, gscBase: defaultGSCBase, ga4Base: defaultGA4Base,
		site: site, ga4Property: ga4Property,
		gscPageSize: defaultGSCPageSize, ga4PageSize: defaultGA4PageSize,
	}
	for _, opt := range opts {
		opt(g)
	}
	return g, nil
}

// Site is the Search Console property read.
func (g *GoogleSearchData) Site() string { return g.site }

func (g *GoogleSearchData) post(ctx context.Context, endpoint string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("google: closing the answer", "error", cerr)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGoogleBody))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Status  string `json:"status"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if jerr := json.Unmarshal(data, &e); jerr != nil {
			return fmt.Errorf("google answered %d", resp.StatusCode)
		}
		return fmt.Errorf("google answered %d %s: %s", resp.StatusCode, e.Error.Status, e.Error.Message)
	}
	return json.Unmarshal(data, out)
}

// SearchRows reads Search Console's final data for [start, end] by one dimension ("page" or
// "query"), every row, paged.
func (g *GoogleSearchData) SearchRows(ctx context.Context, start, end time.Time, dimension string) ([]seointake.Row, error) {
	endpoint := g.gscBase + "/sites/" + url.PathEscape(g.site) + "/searchAnalytics/query"
	var all []seointake.Row
	for page := 0; page < maxGooglePages; page++ {
		var out struct {
			Rows []struct {
				Keys        []string `json:"keys"`
				Clicks      float64  `json:"clicks"`
				Impressions float64  `json:"impressions"`
				Position    float64  `json:"position"`
			} `json:"rows"`
		}
		body := map[string]any{
			"startDate": start.Format(time.DateOnly), "endDate": end.Format(time.DateOnly),
			"dimensions": []string{dimension}, "dataState": "final",
			"rowLimit": g.gscPageSize, "startRow": page * g.gscPageSize,
		}
		if err := g.post(ctx, endpoint, body, &out); err != nil {
			return nil, fmt.Errorf("search console %s rows: %w", dimension, err)
		}
		for _, r := range out.Rows {
			if len(r.Keys) == 0 {
				continue
			}
			all = append(all, seointake.Row{Key: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions, Position: r.Position})
		}
		if len(out.Rows) < g.gscPageSize {
			return all, nil
		}
	}
	return nil, fmt.Errorf("search console %s rows: more than %d pages", dimension, maxGooglePages)
}

// PageSessions are one path's GA4 sessions in a window.
type PageSessions struct {
	Sessions int
	Engaged  int
}

// PageSessions reads GA4 sessions and engaged sessions by page path for [start, end]. Without a
// GA4 property it reads nothing.
func (g *GoogleSearchData) PageSessions(ctx context.Context, start, end time.Time) (map[string]PageSessions, error) {
	result := map[string]PageSessions{}
	if g.ga4Property == "" {
		return result, nil
	}
	endpoint := g.ga4Base + "/properties/" + url.PathEscape(g.ga4Property) + ":runReport"
	for page := 0; page < maxGooglePages; page++ {
		offset := page * g.ga4PageSize
		var out struct {
			Rows []struct {
				Dimensions []struct{ Value string } `json:"dimensionValues"`
				Metrics    []struct{ Value string } `json:"metricValues"`
			} `json:"rows"`
			RowCount int `json:"rowCount"`
		}
		body := map[string]any{
			"dateRanges": []map[string]string{{"startDate": start.Format(time.DateOnly), "endDate": end.Format(time.DateOnly)}},
			"dimensions": []map[string]string{{"name": "pagePath"}},
			"metrics":    []map[string]string{{"name": "sessions"}, {"name": "engagedSessions"}},
			"limit":      g.ga4PageSize, "offset": offset,
		}
		if err := g.post(ctx, endpoint, body, &out); err != nil {
			return nil, fmt.Errorf("ga4 sessions: %w", err)
		}
		for _, r := range out.Rows {
			if len(r.Dimensions) < 1 || len(r.Metrics) < 2 {
				continue
			}
			sessions, serr := strconv.Atoi(r.Metrics[0].Value)
			engaged, eerr := strconv.Atoi(r.Metrics[1].Value)
			if serr != nil || eerr != nil {
				return nil, fmt.Errorf("ga4 sessions: a metric of %q is not a whole number", r.Dimensions[0].Value)
			}
			cur := result[r.Dimensions[0].Value]
			result[r.Dimensions[0].Value] = PageSessions{Sessions: cur.Sessions + sessions, Engaged: cur.Engaged + engaged}
		}
		if len(out.Rows) == 0 || offset+len(out.Rows) >= out.RowCount {
			return result, nil
		}
	}
	return nil, fmt.Errorf("ga4 sessions: more than %d pages", maxGooglePages)
}
