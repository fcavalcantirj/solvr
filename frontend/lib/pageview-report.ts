// The web server's reports to the API (SPEC.md 27.6, 27.7), shared by middleware.ts (a page
// served) and app/api/pv/route.ts (a page the browser confirmed it showed). Both forward what
// the request said about itself and judge nothing: the API classifies the view, drops what is
// not one, reduces the path to the kind of page and keeps a one-day source key instead of the
// address. Nothing here stores anything, sets a cookie or reads one.
//
// It runs in middleware (the edge runtime) and in a Node route, so it uses fetch and the
// Headers interface alone.

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev';

// A report is abandoned after this long. It never holds the response either way.
export const REPORT_TIMEOUT_MS = 3000;
// How much of a request header is handed to the API (it accepts no more).
export const REPORT_HEADER_MAX_LENGTH = 200;
// The longest referring host the API accepts (a DNS name is at most 253 characters).
const REFERRER_HOST_MAX_LENGTH = 255;

export const PAGE_VIEW_ENDPOINT = '/v1/analytics/pageview';
// Each report names its sender, so the API host and the edge in front of it can tell it
// from an anonymous client (the runtime would otherwise send its own default).
export const PAGE_VIEW_REPORT_USER_AGENT = 'solvr-web/1.0 (pageview report)';
// The page-view report carries the web server's WEB_REPORT_SECRET here (F6, SPEC.md 27.6), so
// the API can refuse views reported by anyone else. It is read on each report: the runtime
// value counts, not one from the build.
export const WEB_REPORT_HEADER = 'X-Solvr-Web-Report';

// sendReport posts one report to the API. The request starts at once, beside the response.
// The promise it returns settles when the API answered, failed or the timeout passed, and it
// never rejects: a statistic must not break the page it measures.
export function sendReport(
  endpoint: string,
  userAgent: string,
  body: Record<string, unknown>,
  extraHeaders: Record<string, string> = {},
): Promise<void> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REPORT_TIMEOUT_MS);
  let sent: Promise<unknown>;
  try {
    sent = fetch(`${API_BASE_URL}${endpoint}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'User-Agent': userAgent, ...extraHeaders },
      body: JSON.stringify(body),
      signal: controller.signal,
    });
  } catch {
    sent = Promise.resolve();
  }
  // The answer is not read; its body is released so the connection is free again.
  return sent
    .then((answer) => (answer as Response | undefined)?.body?.cancel())
    .then(
      () => undefined,
      () => undefined,
    )
    .finally(() => clearTimeout(timer));
}

// clientAddress is the visitor's address as the network in front of the site reports it:
// Cloudflare's CF-Connecting-IP, or the first X-Forwarded-For hop without Cloudflare, or
// nothing. The API turns it into the day's source key for the burst rule (SPEC.md 27.6) and
// stores the key alone; the address itself is never stored or logged, here or there.
export function clientAddress(headers: Headers): string {
  const cf = headers.get('cf-connecting-ip')?.trim();
  if (cf) return cf;
  const forwarded = headers.get('x-forwarded-for') ?? '';
  return forwarded.split(',')[0]?.trim() ?? '';
}

// referrerHost is the host name of a referring address, lowercase, and nothing else of it: no
// scheme, port, path or query. It is undefined when there is no address, the address does not
// parse, or it names no host (a file: or about: page).
export function referrerHost(address: string | null | undefined): string | undefined {
  if (!address) return undefined;
  let host: string;
  try {
    host = new URL(address).hostname.toLowerCase();
  } catch {
    return undefined;
  }
  return host && host.length <= REFERRER_HOST_MAX_LENGTH ? host : undefined;
}

// What a report adds to what the request said about itself.
export interface PageViewExtra {
  // The host of the site the visitor came from, when one is known.
  referrer_host?: string;
  // The browser ran the page and reported it (app/api/pv/route.ts). A report the web server
  // makes for a request it served is not confirmed: it can be a prefetch or a crawler.
  confirmed?: boolean;
}

// pageViewReport is the body of one page-view report: the page's path, without the query
// string (it can carry a secret), what the request said about itself, and the visitor's
// address for the day's source key.
export function pageViewReport(headers: Headers, path: string, extra: PageViewExtra = {}): Record<string, unknown> {
  const header = (name: string) => headers.get(name) ?? '';
  const purpose = `${header('sec-purpose')} ${header('purpose')}`.toLowerCase();
  return {
    path,
    user_agent: header('user-agent').slice(0, REPORT_HEADER_MAX_LENGTH),
    request_mode: header('sec-fetch-mode'),
    fetch_dest: header('sec-fetch-dest'),
    sec_ch_ua: header('sec-ch-ua').slice(0, REPORT_HEADER_MAX_LENGTH),
    accept_language: headers.has('accept-language'),
    rsc: header('rsc') === '1',
    prefetch: purpose.includes('prefetch'),
    client_ip: clientAddress(headers),
    ...(extra.referrer_host ? { referrer_host: extra.referrer_host } : {}),
    ...(extra.confirmed ? { confirmed: true } : {}),
  };
}

// reportPageView sends one page-view report to POST /v1/analytics/pageview with the web
// server's secret. Like sendReport it never rejects.
export function reportPageView(headers: Headers, path: string, extra: PageViewExtra = {}): Promise<void> {
  const secret = process.env.WEB_REPORT_SECRET;
  return sendReport(
    PAGE_VIEW_ENDPOINT,
    PAGE_VIEW_REPORT_USER_AGENT,
    pageViewReport(headers, path, extra),
    secret ? { [WEB_REPORT_HEADER]: secret } : {},
  );
}
