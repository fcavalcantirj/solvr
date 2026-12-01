import { isWebVitalMetric, reportWebVital } from '@/lib/web-vitals-report';

// POST /api/vitals: one Core Web Vital a browser measured on a page it showed (SPEC.md 27.6),
// sent by components/web-vitals-beacon.tsx. The body is {path, metric, value}; the rest is the
// request's own headers. It goes to the API with the web server's secret (lib/web-vitals-report.ts).
// No cookie is read or set and nothing is stored here. The answer is always 204 with no body.

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';

// The longest path the API accepts, in bytes.
const PATH_MAX_BYTES = 512;
// More than any real {path, metric, value} body; a longer one is not read.
const BODY_MAX_BYTES = 1024;

function noContent(): Response {
  return new Response(null, { status: 204 });
}

// A page's path alone: one leading '/', no query or fragment, within the API's limit.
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
  // A beacon another site's page sends measures no page of this one.
  const site = request.headers.get('sec-fetch-site');
  if (site && site !== 'same-origin') return noContent();

  let body: { path?: unknown; metric?: unknown; value?: unknown };
  try {
    const text = await request.text();
    if (text.length > BODY_MAX_BYTES) return noContent();
    body = JSON.parse(text);
  } catch {
    return noContent();
  }
  if (!body || typeof body !== 'object' || !validPath(body.path) || !isWebVitalMetric(body.metric)) return noContent();
  if (typeof body.value !== 'number' || !Number.isFinite(body.value) || body.value < 0) return noContent();

  await reportWebVital(request.headers, body.path, body.metric, body.value);
  return noContent();
}
