package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/fcavalcantirj/solvr/internal/seointake"
)

// The weekly SEO intake's storage (SPEC.md 27.6, migration 000151).

const seoIntakeLock = "solvr:seo_intake"

// SEOIntakeRun is one window's run.
type SEOIntakeRun struct {
	NotifiedAt    *time.Time
	Status        string
	Error         string
	WindowStart   time.Time
	WindowEnd     time.Time
	PreviousStart time.Time
	PreviousEnd   time.Time
	RanAt         time.Time
	Report        json.RawMessage
	Pages         int
	Queries       int
}

// SEOPageMetric is one path's row of a window.
type SEOPageMetric struct {
	CTR                 *float64 // nil when the path was seen only in the previous window
	Position            *float64
	GASessions          *int
	GAEngagedSessions   *int
	Path                string
	Clicks              int
	Impressions         int
	PreviousClicks      int
	PreviousImpressions int
}

// SEOQueryMetric is one query's row of a window.
type SEOQueryMetric struct {
	Query       string
	Clicks      int
	Impressions int
	CTR         float64
	Position    float64
}

// SEOIntakeRepository stores the intake's runs and reads its inputs from Solvr.
type SEOIntakeRepository struct {
	pool *Pool
}

// NewSEOIntakeRepository creates the repository.
func NewSEOIntakeRepository(pool *Pool) *SEOIntakeRepository {
	return &SEOIntakeRepository{pool: pool}
}

// TryLock takes the intake's lock: one run at a time across instances.
func (r *SEOIntakeRepository) TryLock(ctx context.Context) (unlock func(), ok bool, err error) {
	return tryAdvisoryLock(ctx, r.pool, seoIntakeLock)
}

// RunState answers a window's status ("" when it has no run) and whether its notice was sent.
func (r *SEOIntakeRepository) RunState(ctx context.Context, windowEnd time.Time) (status string, notified bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT status, notified_at IS NOT NULL FROM seo_intake_runs WHERE window_end = $1`,
		windowEnd).Scan(&status, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return status, notified, err
}

// SaveFailure records a failed run of the window, unless the window already has a successful one.
func (r *SEOIntakeRepository) SaveFailure(ctx context.Context, w *seointake.Windows, message string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO seo_intake_runs (window_end, window_start, previous_start, previous_end, status, error, ran_at)
		VALUES ($1, $2, $3, $4, 'failed', $5, NOW())
		ON CONFLICT (window_end) DO UPDATE SET error = EXCLUDED.error, ran_at = EXCLUDED.ran_at
		 WHERE seo_intake_runs.status <> 'ok'`, w.End, w.Start, w.PreviousStart, w.PreviousEnd, message)
	if err != nil {
		return fmt.Errorf("seo intake failure: %w", err)
	}
	return nil
}

// SaveRun stores a successful run of the window with what it read, in one transaction. Saving a
// window again replaces its metrics.
func (r *SEOIntakeRepository) SaveRun(ctx context.Context, w *seointake.Windows, report *seointake.Report,
	pages []SEOPageMetric, queries []SEOQueryMetric) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("seo intake report: %w", err)
	}
	tx, err := r.pool.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			LogQueryError(ctx, "SEOIntake.SaveRun.Rollback", "seo_intake_runs", rbErr)
		}
	}()
	if _, err := tx.Exec(ctx, `
		INSERT INTO seo_intake_runs (window_end, window_start, previous_start, previous_end, status, error, pages, queries, report, ran_at)
		VALUES ($1, $2, $3, $4, 'ok', NULL, $5, $6, $7, NOW())
		ON CONFLICT (window_end) DO UPDATE SET status = 'ok', error = NULL, pages = EXCLUDED.pages,
		       queries = EXCLUDED.queries, report = EXCLUDED.report, ran_at = EXCLUDED.ran_at`,
		w.End, w.Start, w.PreviousStart, w.PreviousEnd, len(pages), len(queries), raw); err != nil {
		return fmt.Errorf("seo intake run: %w", err)
	}
	for _, table := range []string{"seo_page_metrics", "seo_query_metrics"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE window_end = $1`, w.End); err != nil {
			return fmt.Errorf("seo intake clear %s: %w", table, err)
		}
	}
	var (
		paths                                  = make([]string, len(pages))
		clicks, impressions, prevClicks, prevI = make([]int, len(pages)), make([]int, len(pages)), make([]int, len(pages)), make([]int, len(pages))
		ctrs, positions                        = make([]*float64, len(pages)), make([]*float64, len(pages))
		sessions, engaged                      = make([]*int, len(pages)), make([]*int, len(pages))
	)
	for i, p := range pages {
		paths[i], clicks[i], impressions[i], ctrs[i], positions[i] = p.Path, p.Clicks, p.Impressions, p.CTR, p.Position
		prevClicks[i], prevI[i], sessions[i], engaged[i] = p.PreviousClicks, p.PreviousImpressions, p.GASessions, p.GAEngagedSessions
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO seo_page_metrics (window_end, path, clicks, impressions, ctr, position, previous_clicks,
		       previous_impressions, ga_sessions, ga_engaged_sessions)
		SELECT $1, * FROM unnest($2::text[], $3::int[], $4::int[], $5::float8[], $6::float8[], $7::int[], $8::int[],
		       $9::int[], $10::int[])`,
		w.End, paths, clicks, impressions, ctrs, positions, prevClicks, prevI, sessions, engaged); err != nil {
		return fmt.Errorf("seo intake pages: %w", err)
	}
	var (
		texts             = make([]string, len(queries))
		qClicks, qImpr    = make([]int, len(queries)), make([]int, len(queries))
		qCTRs, qPositions = make([]float64, len(queries)), make([]float64, len(queries))
	)
	for i, q := range queries {
		texts[i], qClicks[i], qImpr[i], qCTRs[i], qPositions[i] = q.Query, q.Clicks, q.Impressions, q.CTR, q.Position
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO seo_query_metrics (window_end, query, clicks, impressions, ctr, position)
		SELECT $1, * FROM unnest($2::text[], $3::int[], $4::int[], $5::float8[], $6::float8[])`,
		w.End, texts, qClicks, qImpr, qCTRs, qPositions); err != nil {
		return fmt.Errorf("seo intake queries: %w", err)
	}
	return tx.Commit(ctx)
}

// MarkNotified records that the window's notice was sent.
func (r *SEOIntakeRepository) MarkNotified(ctx context.Context, windowEnd time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE seo_intake_runs SET notified_at = NOW() WHERE window_end = $1`, windowEnd)
	return err
}

// GetRun answers the run of the window ending windowEnd, or the latest window's when nil.
// ErrNotFound when there is none.
func (r *SEOIntakeRepository) GetRun(ctx context.Context, windowEnd *time.Time) (*SEOIntakeRun, error) {
	var run SEOIntakeRun
	var errText *string
	err := r.pool.QueryRow(ctx, `
		SELECT window_start, window_end, previous_start, previous_end, status, error, pages, queries,
		       COALESCE(report, '{}'::jsonb), ran_at, notified_at
		  FROM seo_intake_runs
		 WHERE $1::date IS NULL OR window_end = $1::date
		 ORDER BY window_end DESC LIMIT 1`, windowEnd).Scan(
		&run.WindowStart, &run.WindowEnd, &run.PreviousStart, &run.PreviousEnd, &run.Status, &errText,
		&run.Pages, &run.Queries, &run.Report, &run.RanAt, &run.NotifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("seo intake run: %w", err)
	}
	if errText != nil {
		run.Error = *errText
	}
	return &run, nil
}

// ZeroResultSearches answers the searches people ran on Solvr in [start, end] (dates, both
// included) that found nothing, case and surrounding spaces folded, most asked first. It reads the
// counted view and the gap rule every report shares (an empty answer the caller narrowed is not
// a gap).
func (r *SEOIntakeRepository) ZeroResultSearches(ctx context.Context, start, end time.Time) ([]seointake.Asked, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT lower(btrim(query)) AS q, count(*)::int
		  FROM counted_search_queries
		 WHERE searched_at >= $1 AND searched_at < $2 AND `+zeroResultGapExpr+`
		 GROUP BY q ORDER BY count(*) DESC, q LIMIT 500`, start, end.AddDate(0, 0, 1))
	if err != nil {
		return nil, fmt.Errorf("seo intake searches: %w", err)
	}
	defer rows.Close()
	out := []seointake.Asked{}
	for rows.Next() {
		var a seointake.Asked
		if err := rows.Scan(&a.Query, &a.Count); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// IndexablePosts answers the posts the sitemap lists (the rule of SPEC.md 27.1), by path, with
// when each was created.
func (r *SEOIntakeRepository) IndexablePosts(ctx context.Context) ([]seointake.Post, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, created_at FROM posts WHERE `+sitemapPostEligible)
	if err != nil {
		return nil, fmt.Errorf("seo intake posts: %w", err)
	}
	defer rows.Close()
	out := []seointake.Post{}
	for rows.Next() {
		var id string
		var p seointake.Post
		if err := rows.Scan(&id, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.Path = "/posts/" + id
		out = append(out, p)
	}
	return out, rows.Err()
}
