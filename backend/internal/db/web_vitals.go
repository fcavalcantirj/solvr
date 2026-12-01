package db

import (
	"context"
	"fmt"
	"time"
)

// Field Core Web Vitals (SPEC.md 27.6): one row per metric a browser reported for a page it
// showed (web_vital_samples, migration 000150), and the report the operator reads.

// The thresholds Google publishes for each metric (web.dev/articles/vitals): at or under the
// first a sample is good, over the second it is poor, in between it needs improvement. LCP and
// INP are milliseconds; CLS has no unit.
var webVitalThresholds = map[string][2]float64{
	"LCP": {2500, 4000},
	"INP": {200, 500},
	"CLS": {0.1, 0.25},
}

// WebVitalMetrics are the metrics web_vital_samples takes, in report order.
var WebVitalMetrics = []string{"LCP", "INP", "CLS"}

// WebVitalSample is one metric of one page a browser showed.
type WebVitalSample struct {
	ContentGroup string
	Metric       string
	Label        TrafficLabel
	// UAFamily is the family derived from the user agent (traffic.UAFamily); empty stores NULL.
	UAFamily string
	Value    float64
}

// WebVitalRow is one kind of page's one metric over a window.
type WebVitalRow struct {
	ContentGroup     string  `json:"content_group"`
	Metric           string  `json:"metric"`
	Samples          int     `json:"samples"`
	P75              float64 `json:"p75"`
	Good             int     `json:"good"`
	NeedsImprovement int     `json:"needs_improvement"`
	Poor             int     `json:"poor"`
}

// WebVitalsRepository writes and reports field vitals.
type WebVitalsRepository struct {
	pool *Pool
}

// NewWebVitalsRepository creates a WebVitalsRepository.
func NewWebVitalsRepository(pool *Pool) *WebVitalsRepository {
	return &WebVitalsRepository{pool: pool}
}

// Record stores one sample.
func (r *WebVitalsRepository) Record(ctx context.Context, s *WebVitalSample) error {
	class, _ := s.Label.columns()
	if _, err := r.pool.Exec(ctx, `
		INSERT INTO web_vital_samples (content_group, metric, value, traffic_class, ua_family)
		VALUES ($1, $2, $3, $4, $5)`,
		s.ContentGroup, s.Metric, s.Value, class, nilIfEmpty(s.UAFamily)); err != nil {
		LogQueryError(ctx, "WebVitals.Record", "web_vital_samples", err)
		return fmt.Errorf("record web vital: %w", err)
	}
	return nil
}

// Report is the 75th percentile and the good / needs improvement / poor counts of each kind of
// page's each metric, over human samples since since, by kind of page then metric.
func (r *WebVitalsRepository) Report(ctx context.Context, since time.Time) ([]WebVitalRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT content_group, metric, COUNT(*)::int,
		       percentile_cont(0.75) WITHIN GROUP (ORDER BY value),
		       COUNT(*) FILTER (WHERE value <= CASE metric WHEN 'LCP' THEN $2::float8 WHEN 'INP' THEN $4::float8 ELSE $6::float8 END)::int,
		       COUNT(*) FILTER (WHERE value >  CASE metric WHEN 'LCP' THEN $3::float8 WHEN 'INP' THEN $5::float8 ELSE $7::float8 END)::int
		FROM web_vital_samples
		WHERE occurred_at >= $1 AND traffic_class = 'human'
		GROUP BY content_group, metric
		ORDER BY content_group, array_position(ARRAY['LCP','INP','CLS'], metric)`,
		since,
		webVitalThresholds["LCP"][0], webVitalThresholds["LCP"][1],
		webVitalThresholds["INP"][0], webVitalThresholds["INP"][1],
		webVitalThresholds["CLS"][0], webVitalThresholds["CLS"][1])
	if err != nil {
		LogQueryError(ctx, "WebVitals.Report", "web_vital_samples", err)
		return nil, fmt.Errorf("web vitals report: %w", err)
	}
	defer rows.Close()
	out := []WebVitalRow{}
	for rows.Next() {
		var row WebVitalRow
		var poor int
		if err := rows.Scan(&row.ContentGroup, &row.Metric, &row.Samples, &row.P75, &row.Good, &poor); err != nil {
			return nil, fmt.Errorf("web vitals report: %w", err)
		}
		row.Poor = poor
		row.NeedsImprovement = row.Samples - row.Good - poor
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		LogQueryError(ctx, "WebVitals.Report", "web_vital_samples", err)
		return nil, fmt.Errorf("web vitals report: %w", err)
	}
	return out, nil
}
