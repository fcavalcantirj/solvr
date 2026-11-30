import { referrerHost, reportPageView } from '@/lib/pageview-report';

// POST /api/pv: a page the browser confirmed it showed (SPEC.md 27.6, 27.7), sent by
// components/page-view-beacon.tsx after hydration and on every client navigation. The body
// is {path, referrer_host?}; everything else is the request's own: its User-Agent, Sec-Fetch
// and Sec-CH-UA headers, whether it named a language, and the visitor's address for the day's
// source key. It goes to the API as a confirmed view, through the same report the middleware
// sends for a page it served (lib/pageview-report.ts). No cookie is read or set and nothing is
// stored here.
//
// The answer is always 204 with no body: the beacon reads nothing, and a refused or failed
// report must not tell a caller anything.

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';

// The longest path the API accepts, in bytes.
const PATH_MAX_BYTES = 512;
// More than any real {path, referrer_host} body; a longer one is not read.
const BODY_MAX_BYTES = 2048;

function noContent(): Response {
  return new Response(null, { status: 204 });
}

// validPath is a page's path alone: it starts with one '/', holds no query or fragment, and
// fits the API's limit.
function validPath(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.startsWith('/') &&
    !value.startsWith('//') &&
    !/[?#\s]/.test(value) &&
    new TextEncoder().encode(value).length <= PATH_MAX_BYTES
  );
}

export async function POST(request: Request): Promise<Response> {
  // A beacon another site's page sends is not a view of this one.
  const site = request.headers.get('sec-fetch-site');
  if (site && site !== 'same-origin') return noContent();

  let body: { path?: unknown; referrer_host?: unknown };
  try {
    const text = await request.text();
    if (text.length > BODY_MAX_BYTES) return noContent();
    body = JSON.parse(text);
  } catch {
    return noContent();
  }
  if (!body || typeof body !== 'object' || !validPath(body.path)) return noContent();

  // The browser sends a host name. It is kept only when it reads back as exactly one host name
  // (no scheme, user, port, path or query), lowercase, the way the middleware reads a Referer.
  const sent = typeof body.referrer_host === 'string' ? body.referrer_host.toLowerCase() : '';
  const host = sent ? referrerHost(`https://${sent}/`) : undefined;
  const referrer = host === sent ? host : undefined;

  await reportPageView(request.headers, body.path, { confirmed: true, referrer_host: referrer });
  return noContent();
}
