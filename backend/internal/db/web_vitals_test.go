package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fcavalcantirj/solvr/internal/traffic"
)

// SPEC.md 27.6, field Core Web Vitals: each sample is stored with its page kind, metric, value,
// class and browser family; the report is the 75th percentile and the share of good, needs
// improvement and poor samples per kind of page and metric, over human samples in a window,
// under Google's published thresholds.
func TestWebVitals_RecordAndReportTheSeventyFifthPercentile(t *testing.T) {
	pool, _ := newMigratedScratchDatabase(t)
	ctx := context.Background()
	repo := NewWebVitalsRepository(pool)
	human := TrafficLabel{Class: traffic.Human}
	bot := TrafficLabel{Class: traffic.Crawler}

	for _, v := range []float64{1000, 2000, 2400, 3000} { // p75 2550; 3 good, 1 needs improvement
		require.NoError(t, repo.Record(ctx, &WebVitalSample{ContentGroup: "post", Metric: "LCP", Value: v, Label: human, UAFamily: "chrome"}))
	}
	require.NoError(t, repo.Record(ctx, &WebVitalSample{ContentGroup: "post", Metric: "LCP", Value: 9000, Label: bot}))
	require.NoError(t, repo.Record(ctx, &WebVitalSample{ContentGroup: "blog", Metric: "CLS", Value: 0.3, Label: human}))
	require.NoError(t, repo.Record(ctx, &WebVitalSample{ContentGroup: "blog", Metric: "INP", Value: 120, Label: human}))
	_, err := pool.Exec(ctx, `INSERT INTO web_vital_samples (content_group, metric, value, traffic_class, occurred_at)
		VALUES ('post', 'LCP', 99999, 'human', NOW() - INTERVAL '40 days')`)
	require.NoError(t, err)

	rows, err := repo.Report(ctx, time.Now().Add(-28*24*time.Hour))
	require.NoError(t, err)
	byKey := map[string]WebVitalRow{}
	for _, r := range rows {
		byKey[r.ContentGroup+"/"+r.Metric] = r
	}
	require.Len(t, byKey, 3, "%+v", rows)
	lcp := byKey["post/LCP"]
	assert.Equal(t, 4, lcp.Samples, "the crawler's sample and the one outside the window are left out")
	assert.InDelta(t, 2550, lcp.P75, 0.001)
	assert.Equal(t, 3, lcp.Good)
	assert.Equal(t, 1, lcp.NeedsImprovement)
	assert.Equal(t, 0, lcp.Poor)
	assert.Equal(t, 1, byKey["blog/CLS"].Poor, "CLS 0.3 is poor (> 0.25)")
	assert.Equal(t, 1, byKey["blog/INP"].Good, "INP 120 ms is good (<= 200)")

	assert.Error(t, repo.Record(ctx, &WebVitalSample{ContentGroup: "post", Metric: "FID", Value: 1, Label: human}), "the table takes LCP, INP and CLS only")
}
