// @vitest-environment node
import { describe, it, expect, vi, afterEach } from 'vitest';
import { POST, runtime } from './route';

// SEO 360 of 2026-11-30, M2: POST /api/pv turns the browser's confirmation that it showed a
// page into a confirmed page-view report, built exactly as the middleware builds its own
// (lib/pageview-report.ts): the request's own headers, the visitor's address, the web
// server's secret. It answers 204 with no body whatever happens, and forwards nothing that is
// not a page's path and a host name.

const PAGEVIEW = `${process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev'}/v1/analytics/pageview`;

const BROWSER_UA =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36';

function stubFetch(impl?: (...args: unknown[]) => unknown) {
  const spy = vi.fn(impl ?? (() => Promise.resolve(new Response(null, { status: 202 }))));
  vi.stubGlobal('fetch', spy);
  return spy;
}

function beacon(body: unknown, headers: Record<string, string> = {}) {
  return new Request('https://solvr.dev/api/pv', {
    method: 'POST',
    headers: {
      'Content-Type': 'text/plain;charset=UTF-8',
      'User-Agent': BROWSER_UA,
      'Sec-Fetch-Site': 'same-origin',
      'Sec-Fetch-Mode': 'no-cors',
      'Sec-Fetch-Dest': 'empty',
      'Sec-CH-UA': '"Chromium";v="149"',
      'Accept-Language': 'en',
      'CF-Connecting-IP': '203.0.113.7',
      ...headers,
    },
    body: typeof body === 'string' ? body : JSON.stringify(body),
  });
}

function reports(spy: ReturnType<typeof stubFetch>) {
  return spy.mock.calls.filter(([url]) => url === PAGEVIEW) as Array<[string, RequestInit]>;
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe('POST /api/pv', () => {
  it('runs on Node', () => {
    expect(runtime).toBe('nodejs');
  });

  it('forwards a confirmed view with the request’s own headers, the address and the secret, and answers 204', async () => {
    vi.stubEnv('WEB_REPORT_SECRET', 'web-report-secret-for-tests');
    const spy = stubFetch();
    const res = await POST(beacon({ path: '/rooms/planner-room', referrer_host: 'news.ycombinator.com' }));

    expect(res.status).toBe(204);
    expect(await res.text()).toBe('');
    const calls = reports(spy);
    expect(calls).toHaveLength(1);
    const [, init] = calls[0];
    const headers = new Headers(init.headers);
    expect(headers.get('user-agent')).toBe('solvr-web/1.0 (pageview report)');
    expect(headers.get('x-solvr-web-report')).toBe('web-report-secret-for-tests');
    expect(JSON.parse(init.body as string)).toEqual({
      path: '/rooms/planner-room',
      user_agent: BROWSER_UA,
      request_mode: 'no-cors',
      fetch_dest: 'empty',
      sec_ch_ua: '"Chromium";v="149"',
      accept_language: true,
      rsc: false,
      prefetch: false,
      client_ip: '203.0.113.7',
      referrer_host: 'news.ycombinator.com',
      confirmed: true,
    });
  });

  it('sends no referrer_host on a client navigation', async () => {
    const spy = stubFetch();
    await POST(beacon({ path: '/posts' }));
    const body = JSON.parse(reports(spy)[0][1].body as string);
    expect('referrer_host' in body).toBe(false);
    expect(body.confirmed).toBe(true);
  });

  it('keeps only a bare host name, lowercase', async () => {
    const spy = stubFetch();
    for (const sent of ['WWW.Google.COM', 'evil.example/path?token=x', 'user@evil.example', 'evil.example:8080', 'https://evil.example', 42, '']) {
      await POST(beacon({ path: '/', referrer_host: sent }));
    }
    const hosts = reports(spy).map(([, init]) => JSON.parse(init.body as string).referrer_host);
    expect(hosts).toEqual(['www.google.com', undefined, undefined, undefined, undefined, undefined, undefined]);
  });

  it.each([
    ['no path', {}],
    ['a path that is not a string', { path: 7 }],
    ['a relative path', { path: 'rooms' }],
    ['a protocol-relative address', { path: '//evil.example/x' }],
    ['a path with a query', { path: '/claim?token=secret' }],
    ['a path with a fragment', { path: '/claim#token' }],
    ['a path longer than 512 bytes', { path: '/' + 'é'.repeat(256) }],
  ])('forwards nothing for %s, and still answers 204', async (_name, body) => {
    const spy = stubFetch();
    const res = await POST(beacon(body));
    expect(res.status).toBe(204);
    expect(spy).not.toHaveBeenCalled();
  });

  it('accepts a path of exactly 512 bytes', async () => {
    const spy = stubFetch();
    await POST(beacon({ path: '/' + 'a'.repeat(511) }));
    expect(reports(spy)).toHaveLength(1);
  });

  it('forwards nothing for a body that is not JSON or is too long', async () => {
    const spy = stubFetch();
    expect((await POST(beacon('not json'))).status).toBe(204);
    expect((await POST(beacon(JSON.stringify({ path: '/', pad: 'x'.repeat(3000) })))).status).toBe(204);
    expect(spy).not.toHaveBeenCalled();
  });

  it('forwards nothing for a beacon another site sent', async () => {
    const spy = stubFetch();
    const res = await POST(beacon({ path: '/' }, { 'Sec-Fetch-Site': 'cross-site' }));
    expect(res.status).toBe(204);
    expect(spy).not.toHaveBeenCalled();
  });

  it('answers 204 when the API fails or is unreachable', async () => {
    stubFetch(() => Promise.resolve(new Response('{"error":"boom"}', { status: 500 })));
    expect((await POST(beacon({ path: '/' }))).status).toBe(204);
    stubFetch(() => Promise.reject(new TypeError('fetch failed')));
    expect((await POST(beacon({ path: '/' }))).status).toBe(204);
  });

  it('sets no cookie', async () => {
    stubFetch();
    const res = await POST(beacon({ path: '/' }, { Cookie: '_ga=GA1.1.1' }));
    expect(res.headers.get('set-cookie')).toBeNull();
  });
});
