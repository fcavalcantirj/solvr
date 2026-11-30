import DataPageClient from "./data-page-client";
import { getInitialSearchActivity } from "@/lib/data-stats-server";
import { getInitialOverview } from "@/lib/overview-server";

// /data, the statistics page. Its figures are read here, on the server, so the first HTML
// carries them (SEO 360 of 2026-11-30: the page is in the sitemap hourly, and a crawler saw
// a heading and placeholders): the overview (GET /v1/overview) and the search activity of
// the default window. Either read may fail; the page then reads that part in the browser,
// as it did before, and never answers an error for it.
//
// Rendered on every request: the figures are live, and no build reads the API.
export const dynamic = "force-dynamic";

export default async function DataPage() {
  const [initial, initialOverview] = await Promise.all([getInitialSearchActivity(), getInitialOverview()]);
  return <DataPageClient initial={initial} initialOverview={initialOverview} />;
}
