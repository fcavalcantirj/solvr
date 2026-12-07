package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/seointake"
	"github.com/fcavalcantirj/solvr/internal/services"
)

type fakeIntakeStore struct {
	runs     map[string]*db.SEOIntakeRun
	pages    map[string][]db.SEOPageMetric
	failures []string
	asked    []seointake.Asked
	posts    []seointake.Post
	locked   bool
}

func newFakeIntakeStore() *fakeIntakeStore {
	return &fakeIntakeStore{runs: map[string]*db.SEOIntakeRun{}, pages: map[string][]db.SEOPageMetric{}}
}

func key(t time.Time) string { return t.Format(time.DateOnly) }

func (s *fakeIntakeStore) TryLock(context.Context) (unlock func(), ok bool, err error) {
	if s.locked {
		return nil, false, nil
	}
	return func() {}, true, nil
}
func (s *fakeIntakeStore) RunState(_ context.Context, end time.Time) (status string, notified bool, err error) {
	r, ok := s.runs[key(end)]
	if !ok {
		return "", false, nil
	}
	return r.Status, r.NotifiedAt != nil, nil
}
func (s *fakeIntakeStore) SaveFailure(_ context.Context, w *seointake.Windows, msg string) error {
	s.failures = append(s.failures, msg)
	if r, ok := s.runs[key(w.End)]; ok && r.Status == "ok" {
		return nil
	}
	s.runs[key(w.End)] = &db.SEOIntakeRun{WindowEnd: w.End, Status: "failed", Error: msg}
	return nil
}
func (s *fakeIntakeStore) SaveRun(_ context.Context, w *seointake.Windows, report *seointake.Report, pages []db.SEOPageMetric, queries []db.SEOQueryMetric) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	s.runs[key(w.End)] = &db.SEOIntakeRun{WindowStart: w.Start, WindowEnd: w.End, Status: "ok", Report: raw,
		Pages: len(pages), Queries: len(queries)}
	s.pages[key(w.End)] = pages
	return nil
}
func (s *fakeIntakeStore) MarkNotified(_ context.Context, end time.Time) error {
	now := time.Now()
	s.runs[key(end)].NotifiedAt = &now
	return nil
}
func (s *fakeIntakeStore) GetRun(_ context.Context, end *time.Time) (*db.SEOIntakeRun, error) {
	if r, ok := s.runs[key(*end)]; ok {
		return r, nil
	}
	return nil, db.ErrNotFound
}
func (s *fakeIntakeStore) ZeroResultSearches(context.Context, time.Time, time.Time) ([]seointake.Asked, error) {
	return s.asked, nil
}
func (s *fakeIntakeStore) IndexablePosts(context.Context) ([]seointake.Post, error) {
	return s.posts, nil
}

type fakeSearchData struct {
	fail   error
	ga4    map[string]services.PageSessions
	byWhen map[string]map[string][]seointake.Row // start date → dimension → rows
	calls  int
}

func (f *fakeSearchData) Site() string { return "sc-domain:solvr.dev" }
func (f *fakeSearchData) SearchRows(_ context.Context, start, _ time.Time, dimension string) ([]seointake.Row, error) {
	f.calls++
	if f.fail != nil {
		return nil, f.fail
	}
	return f.byWhen[key(start)][dimension], nil
}
func (f *fakeSearchData) PageSessions(context.Context, time.Time, time.Time) (map[string]services.PageSessions, error) {
	f.calls++
	return f.ga4, nil
}

type fakeMailer struct {
	fail error
	sent []struct{ to, subject, html, text string }
}

func (m *fakeMailer) Send(_ context.Context, to, subject, html, text string, _ ...map[string]string) (string, error) {
	if m.fail != nil {
		return "", m.fail
	}
	m.sent = append(m.sent, struct{ to, subject, html, text string }{to, subject, html, text})
	return "re_123", nil
}

// Monday 2026-12-07: the window is 2026-11-02..11-29, the previous one 2026-10-05..11-01.
var intakeNow = time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)

func newIntakeFixture() (*fakeIntakeStore, *fakeSearchData, *fakeMailer, *SEOIntakeJob) {
	store := newFakeIntakeStore()
	store.posts = []seointake.Post{{Path: "/posts/old-unseen", CreatedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}}
	store.asked = []seointake.Asked{{Query: "esp32 deep sleep wifi", Count: 3}}
	data := &fakeSearchData{
		ga4: map[string]services.PageSessions{"/posts/x": {Sessions: 3, Engaged: 2}},
		byWhen: map[string]map[string][]seointake.Row{
			"2026-11-02": {
				"page": {
					{Key: "https://solvr.dev/", Clicks: 49, Impressions: 1307, Position: 4.5},
					{Key: "https://solvr.dev/posts/x", Clicks: 2, Impressions: 1000, Position: 5},
					{Key: "https://solvr.dev/posts/x?ref=a", Clicks: 0, Impressions: 123, Position: 7},
				},
				"query": {{Key: "connect two coding agents", Impressions: 140, Position: 42}},
			},
			"2026-10-05": {"page": {{Key: "https://solvr.dev/gone", Clicks: 1, Impressions: 40, Position: 9}}},
		},
	}
	mailer := &fakeMailer{}
	job := NewSEOIntakeJob(store, data, mailer, "hello@solvr.dev")
	job.now = func() time.Time { return intakeNow }
	return store, data, mailer, job
}

func TestSEOIntakeJob_RunsOncePerWindowAndMailsOnce(t *testing.T) {
	store, data, mailer, job := newIntakeFixture()

	out := job.RunOnce(context.Background())
	require.NoError(t, out.Err)
	assert.True(t, out.Ran)
	assert.True(t, out.Notified)
	run := store.runs["2026-11-29"]
	require.NotNil(t, run)
	assert.Equal(t, "ok", run.Status)
	assert.Equal(t, 4, data.calls, "pages twice, queries once, GA4 once")
	require.Len(t, mailer.sent, 1)
	assert.Equal(t, "hello@solvr.dev", mailer.sent[0].to)
	assert.Contains(t, mailer.sent[0].subject, "2026-11-02 to 2026-11-29")

	again := job.RunOnce(context.Background())
	assert.True(t, again.Skipped, "a mailed successful window is never run again")
	assert.Equal(t, 4, data.calls)
	assert.Len(t, mailer.sent, 1)
}

func TestSEOIntakeJob_StoresPagesByPathWithThePreviousWindowAndGA4(t *testing.T) {
	store, _, _, job := newIntakeFixture()
	require.NoError(t, job.RunOnce(context.Background()).Err)
	byPath := map[string]db.SEOPageMetric{}
	for _, p := range store.pages["2026-11-29"] {
		byPath[p.Path] = p
	}
	require.Len(t, byPath, 3, "/, /posts/x (two URLs, one path) and /gone")
	x := byPath["/posts/x"]
	assert.Equal(t, 1123, x.Impressions)
	assert.Equal(t, 2, x.Clicks)
	require.NotNil(t, x.Position)
	assert.InDelta(t, (1000*5+123*7)/1123.0, *x.Position, 1e-6, "position weighted by impressions")
	require.NotNil(t, x.GASessions)
	assert.Equal(t, 3, *x.GASessions)
	gone := byPath["/gone"]
	assert.Nil(t, gone.Position)
	assert.Equal(t, 40, gone.PreviousImpressions)
	assert.Equal(t, 1, gone.PreviousClicks)

	var report seointake.Report
	require.NoError(t, json.Unmarshal(store.runs["2026-11-29"].Report, &report))
	assert.Equal(t, 1, report.Actions["prune"].Total)
	assert.Equal(t, 2, report.Actions["gap"].Total, "Search Console's gap and Solvr's own search")
}

func TestSEOIntakeJob_AFailedReadIsRecordedAndRetried(t *testing.T) {
	store, data, mailer, job := newIntakeFixture()
	data.fail = errors.New("google answered 403 PERMISSION_DENIED: no access")
	out := job.RunOnce(context.Background())
	assert.True(t, out.Failed)
	require.Len(t, store.failures, 1)
	assert.Contains(t, store.failures[0], "PERMISSION_DENIED")
	assert.Empty(t, mailer.sent)

	data.fail = nil
	out = job.RunOnce(context.Background())
	require.NoError(t, out.Err)
	assert.True(t, out.Ran, "the next hour runs the window again")
	assert.Equal(t, "ok", store.runs["2026-11-29"].Status)
}

func TestSEOIntakeJob_AFailedNoticeIsRetriedWithoutReadingGoogleAgain(t *testing.T) {
	store, data, mailer, job := newIntakeFixture()
	mailer.fail = errors.New("resend 500")
	out := job.RunOnce(context.Background())
	assert.True(t, out.Ran)
	assert.False(t, out.Notified)
	assert.Nil(t, store.runs["2026-11-29"].NotifiedAt)

	mailer.fail = nil
	calls := data.calls
	out = job.RunOnce(context.Background())
	assert.False(t, out.Ran)
	assert.True(t, out.Notified)
	assert.Equal(t, calls, data.calls)
	assert.Len(t, mailer.sent, 1)
}

func TestSEOIntakeJob_WithoutARecipientItRunsAndMailsNothing(t *testing.T) {
	store, data, _, _ := newIntakeFixture()
	job := NewSEOIntakeJob(store, data, nil, "")
	job.now = func() time.Time { return intakeNow }
	require.True(t, job.RunOnce(context.Background()).Ran)
	assert.True(t, job.RunOnce(context.Background()).Skipped)
}

func TestSEOIntakeJob_AnotherRunHoldsTheLock(t *testing.T) {
	store, data, _, job := newIntakeFixture()
	store.locked = true
	assert.True(t, job.RunOnce(context.Background()).Busy)
	assert.Equal(t, 0, data.calls)
}

func TestSEOIntakeNotice_ListsEachKindsTotalAndFirstFive(t *testing.T) {
	report := seointake.Report{Actions: map[string]seointake.Kind{}}
	for _, k := range seointake.Kinds {
		report.Actions[k] = seointake.Kind{Items: []seointake.Action{}}
	}
	var items []seointake.Action
	for i := 0; i < 8; i++ {
		items = append(items, seointake.Action{Target: "/posts/<p" + string(rune('a'+i)) + ">", Reason: "never seen"})
	}
	report.Actions["prune"] = seointake.Kind{Total: 31, Items: items}
	w := seointake.WindowsAt(intakeNow)
	subject, html, text := intakeNotice(&w, &report)
	assert.Equal(t, "Solvr SEO intake: 2026-11-02 to 2026-11-29", subject)
	assert.Contains(t, text, "prune: 31")
	assert.Contains(t, text, "/posts/<pe>")
	assert.NotContains(t, text, "/posts/<pf>", "five items per kind")
	assert.Contains(t, text, "retitle: 0")
	assert.Contains(t, text, "GET /admin/seo/intake")
	assert.Contains(t, html, "/posts/&lt;pa&gt;", "targets are escaped in the HTML")
	assert.False(t, strings.Contains(html, "<pa>"))
}
