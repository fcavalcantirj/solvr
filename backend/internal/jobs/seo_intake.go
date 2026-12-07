package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/seointake"
	"github.com/fcavalcantirj/solvr/internal/services"
)

// The weekly SEO intake (SPEC.md 27.6, Release B3). Every hour it works out the window due (28
// days ending on the last Sunday at least three days ago); a window with a successful run is
// never read again. A run reads Search Console and GA4 through the service account, Solvr's own
// zero-result searches and its indexable posts, stores what it read and the ranked action list,
// then mails the list once. A failed read is recorded with its error and retried the next hour;
// a failed mail is retried without reading Google again.

// DefaultSEOIntakeInterval is how often the job checks for a window due.
const DefaultSEOIntakeInterval = time.Hour

// noticeItems is how many items of each kind the notice lists.
const noticeItems = 5

// SEOIntakeStore is the intake's storage (db.SEOIntakeRepository).
type SEOIntakeStore interface {
	TryLock(ctx context.Context) (unlock func(), ok bool, err error)
	RunState(ctx context.Context, windowEnd time.Time) (status string, notified bool, err error)
	SaveFailure(ctx context.Context, w *seointake.Windows, message string) error
	SaveRun(ctx context.Context, w *seointake.Windows, report *seointake.Report, pages []db.SEOPageMetric, queries []db.SEOQueryMetric) error
	MarkNotified(ctx context.Context, windowEnd time.Time) error
	GetRun(ctx context.Context, windowEnd *time.Time) (*db.SEOIntakeRun, error)
	ZeroResultSearches(ctx context.Context, start, end time.Time) ([]seointake.Asked, error)
	IndexablePosts(ctx context.Context) ([]seointake.Post, error)
}

// SearchDataSource reads Google (services.GoogleSearchData).
type SearchDataSource interface {
	Site() string
	SearchRows(ctx context.Context, start, end time.Time, dimension string) ([]seointake.Row, error)
	PageSessions(ctx context.Context, start, end time.Time) (map[string]services.PageSessions, error)
}

// IntakeMailer sends the notice (the transactional sender, handlers.EmailSender).
type IntakeMailer interface {
	Send(ctx context.Context, to, subject, htmlBody, textBody string, headers ...map[string]string) (string, error)
}

// SEOIntakeJob runs the weekly intake.
type SEOIntakeJob struct {
	now      func() time.Time
	store    SEOIntakeStore
	google   SearchDataSource
	mailer   IntakeMailer
	notifyTo string
}

// NewSEOIntakeJob creates the job. Without a mailer or a recipient it sends no notice.
func NewSEOIntakeJob(store SEOIntakeStore, google SearchDataSource, mailer IntakeMailer, notifyTo string) *SEOIntakeJob {
	if notifyTo == "" {
		mailer = nil
	}
	return &SEOIntakeJob{now: time.Now, store: store, google: google, mailer: mailer, notifyTo: notifyTo}
}

// SendsNotice says whether the job mails the list.
func (j *SEOIntakeJob) SendsNotice() bool { return j.mailer != nil }

// SEOIntakeOutcome is what one check did.
type SEOIntakeOutcome struct {
	Err      error
	Skipped  bool // the window was done
	Busy     bool // another run holds the lock
	Ran      bool // Google was read and the run stored
	Failed   bool // the read failed and was recorded
	Notified bool // the notice was sent
}

// RunOnce does what the window due needs.
func (j *SEOIntakeJob) RunOnce(ctx context.Context) SEOIntakeOutcome {
	windows := seointake.WindowsAt(j.now())
	w := &windows
	if done, err := j.done(ctx, w); err != nil || done {
		return SEOIntakeOutcome{Skipped: done, Err: err}
	}
	unlock, ok, err := j.store.TryLock(ctx)
	if err != nil {
		return SEOIntakeOutcome{Err: err}
	}
	if !ok {
		return SEOIntakeOutcome{Busy: true}
	}
	defer unlock()
	status, notified, err := j.store.RunState(ctx, w.End)
	if err != nil {
		return SEOIntakeOutcome{Err: err}
	}
	var out SEOIntakeOutcome
	if status != "ok" {
		report, pages, queries, err := j.collect(ctx, w)
		if err == nil {
			err = j.store.SaveRun(ctx, w, &report, pages, queries)
		}
		if err != nil {
			if saveErr := j.store.SaveFailure(ctx, w, err.Error()); saveErr != nil {
				slog.Error("seo intake: failure not recorded", "window_end", w.End.Format(time.DateOnly), "error", saveErr)
			}
			return SEOIntakeOutcome{Failed: true, Err: err}
		}
		out.Ran = true
	}
	if j.mailer != nil && !notified {
		out.Notified, out.Err = j.notify(ctx, w)
	}
	return out
}

// done is true when the window's run succeeded and its notice, if any is due, went out.
func (j *SEOIntakeJob) done(ctx context.Context, w *seointake.Windows) (bool, error) {
	status, notified, err := j.store.RunState(ctx, w.End)
	if err != nil {
		return false, err
	}
	return status == "ok" && (notified || j.mailer == nil), nil
}

// pagesByPath folds Search Console's page URLs onto their paths: clicks and impressions add up,
// position is weighted by impressions.
func pagesByPath(rows []seointake.Row) []seointake.Row {
	index := map[string]int{}
	var out []seointake.Row
	for _, r := range rows {
		path := seointake.PathOf(r.Key)
		i, ok := index[path]
		if !ok {
			index[path] = len(out)
			out = append(out, seointake.Row{Key: path, Clicks: r.Clicks, Impressions: r.Impressions, Position: r.Position})
			continue
		}
		cur := &out[i]
		if total := cur.Impressions + r.Impressions; total > 0 {
			cur.Position = (cur.Position*cur.Impressions + r.Position*r.Impressions) / total
		}
		cur.Clicks += r.Clicks
		cur.Impressions += r.Impressions
	}
	return out
}

func (j *SEOIntakeJob) collect(ctx context.Context, w *seointake.Windows) (seointake.Report, []db.SEOPageMetric, []db.SEOQueryMetric, error) {
	var none seointake.Report
	current, err := j.google.SearchRows(ctx, w.Start, w.End, "page")
	if err != nil {
		return none, nil, nil, err
	}
	previous, err := j.google.SearchRows(ctx, w.PreviousStart, w.PreviousEnd, "page")
	if err != nil {
		return none, nil, nil, err
	}
	queries, err := j.google.SearchRows(ctx, w.Start, w.End, "query")
	if err != nil {
		return none, nil, nil, err
	}
	sessions, err := j.google.PageSessions(ctx, w.Start, w.End)
	if err != nil {
		return none, nil, nil, err
	}
	asked, err := j.store.ZeroResultSearches(ctx, w.Start, w.End)
	if err != nil {
		return none, nil, nil, err
	}
	posts, err := j.store.IndexablePosts(ctx)
	if err != nil {
		return none, nil, nil, err
	}
	current, previous = pagesByPath(current), pagesByPath(previous)
	report := seointake.Build(&seointake.Input{
		BrandTerm: seointake.BrandTerm(j.google.Site()), WindowEnd: w.End, PreviousStart: w.PreviousStart,
		Pages: current, PreviousPages: previous, Queries: queries, ZeroResultSearches: asked, Posts: posts,
	})
	return report, pageMetrics(current, previous, sessions), queryMetrics(queries), nil
}

func pageMetrics(current, previous []seointake.Row, sessions map[string]services.PageSessions) []db.SEOPageMetric {
	index := map[string]int{}
	var out []db.SEOPageMetric
	for _, r := range current {
		ctr, pos := 0.0, r.Position
		if r.Impressions > 0 {
			ctr = r.Clicks / r.Impressions
		}
		index[r.Key] = len(out)
		out = append(out, db.SEOPageMetric{Path: r.Key, Clicks: int(r.Clicks), Impressions: int(r.Impressions), CTR: &ctr, Position: &pos})
	}
	for _, r := range previous {
		i, ok := index[r.Key]
		if !ok {
			index[r.Key] = len(out)
			out = append(out, db.SEOPageMetric{Path: r.Key})
			i = len(out) - 1
		}
		out[i].PreviousClicks, out[i].PreviousImpressions = int(r.Clicks), int(r.Impressions)
	}
	for i := range out {
		if s, ok := sessions[out[i].Path]; ok {
			n, e := s.Sessions, s.Engaged
			out[i].GASessions, out[i].GAEngagedSessions = &n, &e
		}
	}
	return out
}

func queryMetrics(rows []seointake.Row) []db.SEOQueryMetric {
	out := make([]db.SEOQueryMetric, 0, len(rows))
	for _, r := range rows {
		ctr := 0.0
		if r.Impressions > 0 {
			ctr = r.Clicks / r.Impressions
		}
		out = append(out, db.SEOQueryMetric{Query: r.Key, Clicks: int(r.Clicks), Impressions: int(r.Impressions), CTR: ctr, Position: r.Position})
	}
	return out
}

func (j *SEOIntakeJob) notify(ctx context.Context, w *seointake.Windows) (bool, error) {
	run, err := j.store.GetRun(ctx, &w.End)
	if err != nil {
		return false, err
	}
	var report seointake.Report
	if jerr := json.Unmarshal(run.Report, &report); jerr != nil {
		return false, fmt.Errorf("seo intake report: %w", jerr)
	}
	subject, htmlBody, textBody := intakeNotice(w, &report)
	id, err := j.mailer.Send(ctx, j.notifyTo, subject, htmlBody, textBody)
	if err != nil {
		slog.Error("seo intake: notice not sent", "window_end", w.End.Format(time.DateOnly), "error", err)
		return false, nil
	}
	slog.Info("seo intake: notice sent", "window_end", w.End.Format(time.DateOnly), "provider_message_id", id)
	if markErr := j.store.MarkNotified(ctx, w.End); markErr != nil {
		return true, markErr
	}
	return true, nil
}

// intakeNotice writes the notice: each kind's total and its first five items.
func intakeNotice(w *seointake.Windows, report *seointake.Report) (subject, htmlBody, textBody string) {
	subject = fmt.Sprintf("Solvr SEO intake: %s to %s", w.Start.Format(time.DateOnly), w.End.Format(time.DateOnly))
	var text, page strings.Builder
	fmt.Fprintf(&text, "%s\n\n", subject)
	fmt.Fprintf(&page, "<p>%s</p>\n", html.EscapeString(subject))
	for _, kind := range seointake.Kinds {
		k := report.Actions[kind]
		fmt.Fprintf(&text, "%s: %d\n", kind, k.Total)
		fmt.Fprintf(&page, "<h3>%s: %d</h3>\n", kind, k.Total)
		if len(k.Items) == 0 {
			text.WriteString("\n")
			continue
		}
		page.WriteString("<ul>\n")
		for i, a := range k.Items {
			if i == noticeItems {
				break
			}
			fmt.Fprintf(&text, "- %s: %s\n", a.Target, a.Reason)
			fmt.Fprintf(&page, "<li><code>%s</code>: %s</li>\n", html.EscapeString(a.Target), html.EscapeString(a.Reason))
		}
		text.WriteString("\n")
		page.WriteString("</ul>\n")
	}
	text.WriteString("The whole list: GET /admin/seo/intake\n")
	page.WriteString("<p>The whole list: <code>GET /admin/seo/intake</code></p>\n")
	return subject, page.String(), text.String()
}

// RunScheduled checks now, then every interval, until ctx ends.
func (j *SEOIntakeJob) RunScheduled(ctx context.Context, interval time.Duration) {
	j.runLogged(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j.runLogged(ctx)
		}
	}
}

func (j *SEOIntakeJob) runLogged(ctx context.Context) {
	out := j.RunOnce(ctx)
	switch {
	case out.Failed:
		slog.Error("seo intake: run failed", "error", out.Err)
	case out.Err != nil:
		slog.Error("seo intake", "error", out.Err)
	case out.Ran:
		slog.Info("seo intake: run stored", "notified", out.Notified)
	}
}
