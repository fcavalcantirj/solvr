"use client";

import { useReportWebVitals } from "next/web-vitals";
import { sendToSite } from "./page-view-beacon";

// Field Core Web Vitals (SPEC.md 27.6): mounted once in the root layout, it hands each page's
// LCP, INP and CLS, as the browser measured them, to the site's own POST /api/vitals
// (app/api/vitals/route.ts), which forwards them to the API. The body is the page's path (never
// its query string) and the number. No cookie, no storage, no identifier, no consent needed.

export const WEB_VITALS_ROUTE = "/api/vitals";

const METRICS = new Set(["LCP", "INP", "CLS"]);

export function WebVitalsBeacon() {
  useReportWebVitals((metric) => {
    if (!METRICS.has(metric.name)) return;
    // The page-view beacon's transport: sendBeacon, else a keepalive fetch, never throwing.
    sendToSite(WEB_VITALS_ROUTE, { path: window.location.pathname, metric: metric.name, value: metric.value });
  });
  return null;
}
