-- The view selects filters, so it goes first and comes back without it.
DROP VIEW IF EXISTS counted_search_queries;
ALTER TABLE search_queries DROP COLUMN IF EXISTS filters;
CREATE OR REPLACE VIEW counted_search_queries AS
    SELECT * FROM search_queries WHERE traffic_class NOT IN ('crawler', 'automation') AND entry IS DISTINCT FROM 'link';
ALTER TABLE page_view_events DROP COLUMN IF EXISTS ua_family;
ALTER TABLE page_view_events DROP COLUMN IF EXISTS referrer_host;
ALTER TABLE page_view_events DROP COLUMN IF EXISTS js_confirmed;
