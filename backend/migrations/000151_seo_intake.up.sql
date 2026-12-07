-- Weekly SEO intake (SPEC.md 27.6, Release B3, 2026-12-07): the API reads Search Console and GA4
-- through a Google service account once per 28-day window and keeps what it read beside the
-- action list it ranked. One run row per window; a failed run keeps its error and is retried.
CREATE TABLE IF NOT EXISTS seo_intake_runs (
    window_end     DATE PRIMARY KEY,
    window_start   DATE NOT NULL,
    previous_start DATE NOT NULL,
    previous_end   DATE NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('ok', 'failed')),
    error          TEXT,
    pages          INTEGER NOT NULL DEFAULT 0,
    queries        INTEGER NOT NULL DEFAULT 0,
    report         JSONB,
    ran_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    notified_at    TIMESTAMPTZ
);

-- One row per window and path: the window's Search Console totals (NULL position and CTR when the
-- path was seen only in the previous window), the previous window's, and GA4's sessions.
CREATE TABLE IF NOT EXISTS seo_page_metrics (
    window_end           DATE NOT NULL REFERENCES seo_intake_runs (window_end) ON DELETE CASCADE,
    path                 TEXT NOT NULL,
    clicks               INTEGER NOT NULL DEFAULT 0,
    impressions          INTEGER NOT NULL DEFAULT 0,
    ctr                  DOUBLE PRECISION,
    position             DOUBLE PRECISION,
    previous_clicks      INTEGER NOT NULL DEFAULT 0,
    previous_impressions INTEGER NOT NULL DEFAULT 0,
    ga_sessions          INTEGER,
    ga_engaged_sessions  INTEGER,
    PRIMARY KEY (window_end, path)
);

-- One row per window and query: the window's Search Console totals.
CREATE TABLE IF NOT EXISTS seo_query_metrics (
    window_end  DATE NOT NULL REFERENCES seo_intake_runs (window_end) ON DELETE CASCADE,
    query       TEXT NOT NULL,
    clicks      INTEGER NOT NULL DEFAULT 0,
    impressions INTEGER NOT NULL DEFAULT 0,
    ctr         DOUBLE PRECISION NOT NULL DEFAULT 0,
    position    DOUBLE PRECISION NOT NULL DEFAULT 0,
    PRIMARY KEY (window_end, query)
);
