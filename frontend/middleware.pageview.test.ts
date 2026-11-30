import { describe, it, expect, vi, afterEach } from 'vitest';
import { NextRequest } from 'next/server';
import type { NextFetchEvent } from 'next/server';
import { unstable_doesMiddlewareMatch } from 'next/experimental/testing/server';
import { middleware, config } from './middleware';

// Consent-free page views (SPEC.md 27.6, 27.7). The web server reports every page GET to the
// API beside the response: curl and crawlers included, since classifying them is the point.
// It forwards what the request said about itself and judges nothing: the API drops a
// prefetch, reduces the path to the kind of page and classifies the view. It never delays
// the page, never fails it, and never sends the query string (it can carry a secret).

const PAGEVIEW = `${process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev'}/v1/analytics/pageview`;

const BROWSER_UA =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36';

function fakeEvent() {
  const waitUntil = vi.fn<(promise: Promise<unknown>) => void>();
  return { event: { waitUntil } as unknown as NextFetchEvent, waitUntil };
}

function stubFetch(impl?: (...args: unknown[]) => unknown) {
  const spy = vi.fn(impl ?? (() => Promise.resolve(new Response(null, { status: 202 }))));
  vi.stubGlobal('fetch', spy);
  return spy;
}

function pageViewCalls(spy: ReturnType<typeof stubFetch>) {
  return spy.mock.calls.filter(([url]) => url === PAGEVIEW) as Array<[string, RequestInit]>;
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// SEO audit 2026-11-08, Release A: the report names the visitor's address as Cloudflare
// hands it over (CF-Connecting-IP; the first X-Forwarded-For hop without Cloudflare), so the
// API can derive the day's source key for the burst rule. The API stores the key, never the
// address; the web server stores nothing.
describe('middleware: the page-view report carries the client address for the source key', () => {
  it.each([
    ['CF-Connecting-IP', { 'CF-Connecting-IP': '203.0.113.7', 'X-Forwarded-For': '10.0.0.1, 203.0.113.7' }, '203.0.113.7'],
    ['the first X-Forwarded-For hop without Cloudflare', { 'X-Forwarded-For': ' 198.51.100.4 , 10.0.0.1' }, '198.51.100.4'],
    ['nothing when neither header is present', {}, ''],
  ])('sends %s', (_name, headers, want) => {
    const spy = stubFetch();
    const { event } = fakeEvent();
    middleware(new NextRequest('https://solvr.dev/blog', { headers: { 'User-Agent': BROWSER_UA, 'Sec-Fetch-Mode': 'navigate', ...headers } }), event);
    const [, init] = pageViewCalls(spy)[0];
    expect(JSON.parse(init.body as string).client_ip).toBe(want);
  });
});

describe('middleware: a page the site serves is reported to the API', () => {
  it('reports a browser opening a room, with what the request said about itself, and passes it through', async () => {
    const spy = stubFetch();
    const { event, waitUntil } = fakeEvent();
    const res = middleware(
      new NextRequest('https://solvr.dev/rooms/planner-room?ref=share&token=abc', {
        headers: {
          'User-Agent': BROWSER_UA,
          'Sec-Fetch-Mode': 'navigate',
          'Sec-Fetch-Dest': 'document',
          'Sec-CH-UA': '"Chromium";v="149", "Google Chrome";v="149"',
          'Accept-Language': 'pt-BR,pt;q=0.9',
        },
      }),
      event,
    );

    expect(res.headers.get('x-middleware-next')).toBe('1');
    const calls = pageViewCalls(spy);
    expect(calls).toHaveLength(1);
    const [, init] = calls[0];
    expect(init.method).toBe('POST');
    expect(new Headers(init.headers).get('user-agent')).toBe('solvr-web/1.0 (pageview report)');
    expect(JSON.parse(init.body as string)).toEqual({
      path: '/rooms/planner-room',
      user_agent: BROWSER_UA,
      request_mode: 'navigate',
      fetch_dest: 'document',
      sec_ch_ua: '"Chromium";v="149", "Google Chrome";v="149"',
      accept_language: true,
      rsc: false,
      prefetch: false,
      client_ip: '',
    });
    expect(waitUntil).toHaveBeenCalledTimes(1);
    await expect(waitUntil.mock.calls[0][0]).resolves.toBeUndefined();
  });

  it('reports curl too, with nothing it did not send', () => {
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/', { headers: { 'User-Agent': 'curl/8.7.1' } }), fakeEvent().event);
    const calls = pageViewCalls(spy);
    expect(calls).toHaveLength(1);
    expect(JSON.parse(calls[0][1].body as string)).toEqual({
      path: '/',
      user_agent: 'curl/8.7.1',
      request_mode: '',
      fetch_dest: '',
      sec_ch_ua: '',
      accept_language: false,
      rsc: false,
      prefetch: false,
      client_ip: '',
    });
  });

  it('marks a client-side navigation, and a browser speculation as a prefetch for the API to drop', () => {
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/posts', { headers: { RSC: '1', 'Sec-Fetch-Mode': 'cors' } }), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/blog', { headers: { 'Sec-Purpose': 'prefetch;prerender' } }), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/docs', { headers: { Purpose: 'prefetch' } }), fakeEvent().event);
    const bodies = pageViewCalls(spy).map(([, init]) => JSON.parse(init.body as string));
    expect(bodies.map((b) => [b.path, b.rsc, b.prefetch])).toEqual([
      ['/posts', true, false],
      ['/blog', false, true],
      ['/docs', false, true],
    ]);
  });

  // Next 15.5 deletes these headers before middleware runs (next/dist/server/web/adapter.js,
  // FLIGHT_HEADERS), so production never gets here with one: a link prefetch is reported like
  // any GET, and the API keeps it out by its Sec-Fetch-Dest ("empty"). The check only matters
  // for a runtime that passes the headers on.
  it('drops a request that still carries Next prefetch headers (production never sees them)', () => {
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/rooms', { headers: { RSC: '1', 'Next-Router-Prefetch': '1' } }), fakeEvent().event);
    expect(pageViewCalls(spy)).toHaveLength(0);
  });

  it('reports a link prefetch as it arrives in production, with its Sec-Fetch-Dest for the API to judge', () => {
    const spy = stubFetch();
    middleware(
      new NextRequest('https://solvr.dev/rooms', {
        headers: { 'User-Agent': BROWSER_UA, 'Sec-Fetch-Mode': 'cors', 'Sec-Fetch-Dest': 'empty' },
      }),
      fakeEvent().event,
    );
    const body = JSON.parse(pageViewCalls(spy)[0][1].body as string);
    expect([body.fetch_dest, body.request_mode, body.confirmed]).toEqual(['empty', 'cors', undefined]);
  });

  it('cuts a long User-Agent and Sec-CH-UA to the 200 characters the API accepts', () => {
    const spy = stubFetch();
    middleware(
      new NextRequest('https://solvr.dev/', { headers: { 'User-Agent': 'a'.repeat(300), 'Sec-CH-UA': 'b'.repeat(300) } }),
      fakeEvent().event,
    );
    const body = JSON.parse(pageViewCalls(spy)[0][1].body as string);
    expect(body.user_agent).toHaveLength(200);
    expect(body.sec_ch_ua).toHaveLength(200);
  });

  it('reports nothing for a request that is not a page view', () => {
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/rooms', { method: 'HEAD' }), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/rooms', { method: 'POST' }), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/skill.md?f=k7m2p9xq'), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/adfa'), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/problems/2f0c6a3e-0000-4000-8000-000000000001'), fakeEvent().event);
    expect(pageViewCalls(spy)).toHaveLength(0);
  });

  it('never fails or holds the page when the API is down or slow', async () => {
    vi.useFakeTimers();
    let signal: AbortSignal | undefined;
    stubFetch((_url, init) => {
      signal = (init as RequestInit).signal as AbortSignal;
      return new Promise((_resolve, reject) => {
        signal?.addEventListener('abort', () => reject(new Error('aborted')));
      });
    });
    const { event, waitUntil } = fakeEvent();
    const res = middleware(new NextRequest('https://solvr.dev/connect'), event);
    expect(res.headers.get('x-middleware-next')).toBe('1');
    const settled = waitUntil.mock.calls[0][0];
    await vi.advanceTimersByTimeAsync(2900);
    expect(signal?.aborted).toBe(false);
    await vi.advanceTimersByTimeAsync(200);
    expect(signal?.aborted).toBe(true);
    await expect(settled).resolves.toBeUndefined();

    stubFetch(() => Promise.reject(new TypeError('fetch failed')));
    const failing = fakeEvent();
    middleware(new NextRequest('https://solvr.dev/connect'), failing.event);
    await expect(failing.waitUntil.mock.calls[0][0]).resolves.toBeUndefined();
  });
});

// F6 (SPEC.md 27.6): when the web server has WEB_REPORT_SECRET, its page-view report carries
// it as X-Solvr-Web-Report, so the API can refuse views reported by anyone else. The skill
// fetch report goes to the funnel and never carries it.
// SEO 360 of 2026-11-30, M1: the report names the site the visitor came from, by its host
// name alone (lowercase, no scheme, port, path or query), so the API can count referrals
// without storing an address that can carry a secret.
describe('middleware: the page-view report carries the referring host', () => {
  it.each([
    ['https://news.ycombinator.com/item?id=1&token=secret', 'news.ycombinator.com'],
    ['https://WWW.Google.com:8443/search?q=solvr', 'www.google.com'],
    ['android-app://com.slack/', 'com.slack'],
  ])('sends the host of Referer %s', (referer, want) => {
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/blog', { headers: { 'User-Agent': BROWSER_UA, Referer: referer } }), fakeEvent().event);
    const body = JSON.parse(pageViewCalls(spy)[0][1].body as string);
    expect(body.referrer_host).toBe(want);
    expect(JSON.stringify(body)).not.toContain('secret');
  });

  it.each([['no Referer', undefined], ['a Referer that does not parse', 'not a url'], ['a Referer with no host', 'about:blank']])(
    'sends no referrer_host for %s',
    (_name, referer) => {
      const spy = stubFetch();
      const headers: Record<string, string> = { 'User-Agent': BROWSER_UA };
      if (referer) headers.Referer = referer;
      middleware(new NextRequest('https://solvr.dev/blog', { headers }), fakeEvent().event);
      const body = JSON.parse(pageViewCalls(spy)[0][1].body as string);
      expect('referrer_host' in body).toBe(false);
    },
  );
});

describe("the page-view report carries the web server's secret", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('sends X-Solvr-Web-Report when WEB_REPORT_SECRET is set, on the page-view report only', () => {
    vi.stubEnv('WEB_REPORT_SECRET', 'web-report-secret-for-tests');
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/skill.md?f=k7m2p9xq', { headers: { 'User-Agent': 'curl/8.7.1' } }), fakeEvent().event);
    middleware(new NextRequest('https://solvr.dev/rooms', { headers: { 'User-Agent': 'curl/8.7.1' } }), fakeEvent().event);

    const views = pageViewCalls(spy);
    expect(views).toHaveLength(1);
    expect(new Headers(views[0][1].headers).get('x-solvr-web-report')).toBe('web-report-secret-for-tests');
    const skill = spy.mock.calls.filter(([url]) => String(url).endsWith('/v1/analytics/funnel')) as Array<[string, RequestInit]>;
    expect(skill).toHaveLength(1);
    expect(new Headers(skill[0][1].headers).has('x-solvr-web-report')).toBe(false);
  });

  it('sends no such header when WEB_REPORT_SECRET is unset', () => {
    vi.stubEnv('WEB_REPORT_SECRET', '');
    const spy = stubFetch();
    middleware(new NextRequest('https://solvr.dev/rooms', { headers: { 'User-Agent': 'curl/8.7.1' } }), fakeEvent().event);
    const views = pageViewCalls(spy);
    expect(views).toHaveLength(1);
    expect(new Headers(views[0][1].headers).has('x-solvr-web-report')).toBe(false);
  });
});

describe('the middleware runs on every page and on no asset', () => {
  it.each([
    '/',
    '/rooms',
    '/rooms/planner-room',
    '/rooms/planner-room/history/2',
    '/posts/3f2c1d1e-0000-4000-8000-000000000001',
    '/api-docs',
    '/docs/guides/codex',
    '/connect',
    '/new',
    '/problems/2f0c6a3e-0000-4000-8000-000000000001',
    '/skill.md',
  ])('runs on %s', (path) => {
    expect(unstable_doesMiddlewareMatch({ config, url: path })).toBe(true);
  });

  it.each([
    '/_next/static/chunks/main.js',
    '/_next/image',
    '/favicon.ico',
    '/robots.txt',
    '/sitemap.xml',
    '/sitemap-rooms.xml',
    '/llms.txt',
    '/skill.json',
    '/scripts/solvr.sh',
    '/api/anything',
  ])('does not run on %s', (path) => {
    expect(unstable_doesMiddlewareMatch({ config, url: path })).toBe(false);
  });
});
