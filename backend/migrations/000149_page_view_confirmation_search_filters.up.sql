-- 360 audit 2026-11-30 (SPEC.md 27.6). Every statement is idempotent: production applies this
-- file through the admin query route.
--
-- 1. page_view_events.js_confirmed: the row is the web server's beacon for a page a browser
--    actually rendered (report "confirmed": true), not a page the web server served.
ALTER TABLE page_view_events ADD COLUMN IF NOT EXISTS js_confirmed BOOLEAN NOT NULL DEFAULT false;

-- 2. page_view_events.referrer_host: the host the visitor came from (never a URL), lowercase,
--    at most 255 characters of [a-z0-9.-]; anything else the API stores as NULL.
ALTER TABLE page_view_events ADD COLUMN IF NOT EXISTS referrer_host TEXT;

-- 3. page_view_events.ua_family: derived by the API from the user agent (traffic.UAFamily), never
--    taken from the client: a declared bot's token, headless, a browser family, or client.
ALTER TABLE page_view_events ADD COLUMN IF NOT EXISTS ua_family TEXT;

-- 4. search_queries.filters: the filter values the search request gave (strings, each at most
--    200 characters), NULL when it gave none. A zero-result search the caller narrowed is not a
--    content gap, and the zero-result figures leave it out.
ALTER TABLE search_queries ADD COLUMN IF NOT EXISTS filters JSONB;

-- counted_search_queries (000146) is SELECT * of search_queries, expanded when it was created:
-- it is created again so it carries filters (a new column only appends, which CREATE OR REPLACE
-- allows).
CREATE OR REPLACE VIEW counted_search_queries AS
    SELECT * FROM search_queries WHERE traffic_class NOT IN ('crawler', 'automation') AND entry IS DISTINCT FROM 'link';
