-- Field Core Web Vitals (SPEC.md 27.6, SEO 360 re-measure of 2026-12-01): the site had lab
-- numbers only, measured on a loaded machine, and no field data (Chrome's report has none at this
-- traffic). The browser beacon reports each page's LCP, INP and CLS once, through the site's web
-- server, like a confirmed page view. Stored: the kind of page, the metric, its value, the view's
-- class and browser family, and the time. No path, address, user agent or cookie.
CREATE TABLE IF NOT EXISTS web_vital_samples (
    id            BIGSERIAL PRIMARY KEY,
    content_group TEXT NOT NULL,
    metric        TEXT NOT NULL CHECK (metric IN ('LCP', 'INP', 'CLS')),
    value         DOUBLE PRECISION NOT NULL CHECK (value >= 0),
    traffic_class TEXT NOT NULL,
    ua_family     TEXT,
    occurred_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_web_vital_samples_occurred_at ON web_vital_samples (occurred_at);
