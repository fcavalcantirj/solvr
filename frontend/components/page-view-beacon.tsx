"use client";

import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";

// The browser's confirmation that it showed a page (SPEC.md 27.6, 27.7): mounted once in the
// root layout, it reports the page after hydration and again on every App Router navigation,
// to the site's own POST /api/pv (app/api/pv/route.ts), which forwards it to the API as a
// confirmed view. A link prefetch or a crawler that runs no script never sends one.
//
// It needs no consent and keeps nothing: no cookie, no storage, no identifier. The body is the
// page's path (never its query string, which can carry a secret) and, for the first page only,
// the host name of the site the visitor came from.

export const PAGE_VIEW_ROUTE = "/api/pv";

interface PageViewBody {
  path: string;
  referrer_host?: string;
}

// The host name of a referring address, lowercase, or undefined when there is none.
function hostOf(address: string): string | undefined {
  if (!address) return undefined;
  try {
    return new URL(address).hostname.toLowerCase() || undefined;
  } catch {
    return undefined;
  }
}

// sendPageView hands the report to the browser (sendToSite).
export function sendPageView(body: PageViewBody): void {
  sendToSite(PAGE_VIEW_ROUTE, body);
}

// sendToSite hands a report for one of the site's own routes to the browser, which sends it even
// while the page unloads: sendBeacon (a plain-text body, so no preflight), else a keepalive
// fetch without cookies. Nothing is awaited and nothing can throw out of it. The web vitals
// beacon shares it.
export function sendToSite(route: string, body: object): void {
  const payload = JSON.stringify(body);
  try {
    if (typeof navigator.sendBeacon === "function" && navigator.sendBeacon(route, payload)) return;
  } catch {
    // fall through to fetch
  }
  try {
    void fetch(route, {
      method: "POST",
      body: payload,
      keepalive: true,
      credentials: "omit",
      headers: { "Content-Type": "text/plain;charset=UTF-8" },
    }).catch(() => undefined);
  } catch {
    // a statistic never breaks the page
  }
}

// whenShown runs `report` once the page is really shown: at once, or, for a page the browser
// prerendered before anyone opened it, when it is activated.
function whenShown(report: () => void): () => void {
  const doc = document as Document & { prerendering?: boolean };
  if (!doc.prerendering) {
    report();
    return () => undefined;
  }
  doc.addEventListener("prerenderingchange", report, { once: true });
  return () => doc.removeEventListener("prerenderingchange", report);
}

export function PageViewBeacon() {
  const pathname = usePathname();
  // The path reported last, so a re-render (or React's development double effect) of the same
  // page is not a second view, while a navigation back to an earlier page is a new one.
  const reported = useRef<string | null>(null);

  useEffect(() => {
    if (!pathname || reported.current === pathname) return;
    const first = reported.current === null;
    reported.current = pathname;
    const body: PageViewBody = { path: pathname };
    if (first) {
      const host = hostOf(document.referrer);
      if (host) body.referrer_host = host;
    }
    return whenShown(() => sendPageView(body));
  }, [pathname]);

  return null;
}
