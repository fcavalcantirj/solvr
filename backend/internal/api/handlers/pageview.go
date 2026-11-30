package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/traffic"
)

// POST /v1/analytics/pageview: the site's web server reports a page it served, or, with
// "confirmed": true, a page the browser rendered (its beacon, after hydration and on every
// client-side navigation; SPEC.md 27.6).
//
// The report carries the page's path and what the request for it said about itself: its
// User-Agent, Sec-Fetch-Mode, Sec-Fetch-Dest and Sec-CH-UA, whether it named a language, whether
// it was a prefetch, and the host the visitor came from. The API decides everything: a prefetch
// is not a view and is dropped, and so is a report that is not confirmed whose Sec-Fetch-Dest is
// neither "document" nor absent. Next 15.5's adapter strips the RSC and prefetch headers before
// the web server's middleware sees them (360 audit 2026-11-30), so the destination is the one
// signal left that tells a page someone opened from a fetch a page made. The path is reduced to
// the kind of page it is (traffic.ContentGroupForPath) and the view is classified
// (traffic.Classify). Only the kind, the class and the reason are stored, with the day's source
// key of the address and user agent (traffic.PageViewSourceKey, for the burst rule), whether it
// was confirmed, the validated referring host (traffic.ReferrerHost) and the browser family the
// API derives (traffic.UAFamily): no path, address, user agent or cookie, and no consent is
// needed (SPEC.md 27.7). A row that could not be written is a statistic briefly short, never an
// error the web server must handle. When the API has WEB_REPORT_SECRET, a report is taken only
// with that secret in X-Solvr-Web-Report, which the web server alone has (F6).

// pageViewPathMax bounds path, in bytes: a page path is short, and a longer one is not a page.
const pageViewPathMax = 512

// pageViewHeaderMax bounds a reported header value in characters, as the skill fetch does
// (funnelUserAgentMax): the web server cuts User-Agent and Sec-CH-UA to 200.
const pageViewHeaderMax = 200

// pageViewTokenMax bounds Sec-Fetch-Mode and Sec-Fetch-Dest, one short word each.
const pageViewTokenMax = 20

// PageViewRecorder stores one classified page view (db.PageViewRepository).
type PageViewRecorder interface {
	Record(ctx context.Context, v *db.PageView) error
}

// fetchDestDocument is the Sec-Fetch-Dest of a navigation to a page.
const fetchDestDocument = "document"

// pageViewClientIPMax bounds client_ip: an IPv6 address in text is at most 45 characters.
const pageViewClientIPMax = 45

// webReportHeader carries the web server's secret on each page-view report.
const webReportHeader = "X-Solvr-Web-Report"

// PageViewHandler serves POST /v1/analytics/pageview.
type PageViewHandler struct {
	repo   PageViewRecorder
	secret []byte
	// keySalt keys the source key (traffic.PageViewSourceKey): the web report secret, or,
	// with none set, a value drawn at start, so keys still agree within one process and day.
	keySalt []byte
	now     func() time.Time
}

// NewPageViewHandler wires the handler to the page view store. secret is WEB_REPORT_SECRET:
// when it is set, a report is taken only if it carries the secret; empty takes any report.
func NewPageViewHandler(repo PageViewRecorder, secret string) *PageViewHandler {
	salt := []byte(secret)
	if len(salt) == 0 {
		salt = make([]byte, 32)
		if _, err := rand.Read(salt); err != nil {
			slog.Warn("page views: no random salt for the source key; keys are derived from the day alone", "error", err)
		}
	}
	return &PageViewHandler{repo: repo, secret: []byte(secret), keySalt: salt, now: time.Now}
}

// pageViewReport is the web server's report of one page it served.
type pageViewReport struct {
	Path           string `json:"path"`
	UserAgent      string `json:"user_agent"`
	RequestMode    string `json:"request_mode"`
	FetchDest      string `json:"fetch_dest"`
	ClientHints    string `json:"sec_ch_ua"`
	AcceptLanguage bool   `json:"accept_language"`
	RSC            bool   `json:"rsc"`
	Prefetch       bool   `json:"prefetch"`
	// ClientIP is the visitor's address as the web server saw it (Cloudflare's header). It is
	// turned into the day's source key and never stored or logged.
	ClientIP string `json:"client_ip"`
	// Confirmed is the web server's beacon: the browser rendered this page.
	Confirmed bool `json:"confirmed"`
	// ReferrerHost is the host the visitor came from; anything but a hostname is stored as NULL.
	ReferrerHost string `json:"referrer_host"`
}

// counts reports whether the report is a page view at all: a prefetch never is, and a report
// the browser did not confirm is one only for a navigation ("document") or a client that sends
// no Sec-Fetch headers ("": an agent, curl, an old browser). Any other destination ("empty" for
// an RSC fetch or a prefetch the adapter hid, "iframe", …) is a fetch, not a page opened.
func (p *pageViewReport) counts() bool {
	if p.Prefetch {
		return false
	}
	return p.Confirmed || p.FetchDest == fetchDestDocument || p.FetchDest == ""
}

// Record handles POST /v1/analytics/pageview. With a secret set, a report without it is
// refused before its body is read (401, compared in constant time).
func (h *PageViewHandler) Record(w http.ResponseWriter, r *http.Request) {
	if len(h.secret) > 0 && subtle.ConstantTimeCompare([]byte(r.Header.Get(webReportHeader)), h.secret) != 1 {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "page views are reported only by the site's web server")
		return
	}
	var report pageViewReport
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}
	if msg := report.problem(); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	if !report.counts() {
		writeJSON(w, http.StatusAccepted, map[string]bool{"recorded": false})
		return
	}

	label := db.LabelFor(traffic.Signals{
		Surface:      traffic.SurfacePage,
		UserAgent:    report.UserAgent,
		ClientHints:  report.ClientHints,
		FetchMode:    report.RequestMode,
		HeadersKnown: true,
	})
	view := &db.PageView{
		ContentGroup: traffic.ContentGroupForPath(report.Path),
		Label:        label,
		SourceKey:    traffic.PageViewSourceKey(h.keySalt, h.now(), report.ClientIP, report.UserAgent),
		JSConfirmed:  report.Confirmed,
		ReferrerHost: traffic.ReferrerHost(report.ReferrerHost),
		UAFamily:     traffic.UAFamily(report.UserAgent),
	}
	if err := h.repo.Record(r.Context(), view); err != nil {
		slog.Warn("failed to record a page view", "error", err)
		writeJSON(w, http.StatusAccepted, map[string]bool{"recorded": false})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"recorded": true})
}

// problem names what is wrong with a report, or is empty.
func (p *pageViewReport) problem() string {
	switch {
	case !strings.HasPrefix(p.Path, "/") || len(p.Path) > pageViewPathMax:
		return "path must be the page's path: it starts with / and has at most 512 bytes"
	case utf8.RuneCountInString(p.UserAgent) > pageViewHeaderMax:
		return "user_agent is too long: send at most the first 200 characters of the User-Agent header"
	case utf8.RuneCountInString(p.ClientHints) > pageViewHeaderMax:
		return "sec_ch_ua is too long: send at most the first 200 characters of the Sec-CH-UA header"
	case len(p.RequestMode) > pageViewTokenMax:
		return "request_mode is too long"
	case len(p.FetchDest) > pageViewTokenMax:
		return "fetch_dest is too long"
	case len(p.ClientIP) > pageViewClientIPMax:
		return "client_ip is too long to be an address"
	}
	return ""
}
