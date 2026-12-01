// @vitest-environment node
import { describe, it, expect, vi, afterEach } from 'vitest';
import { POST, runtime } from './route';

// SPEC.md 27.6, field Core Web Vitals: POST /api/vitals forwards one metric a browser measured
// on a page it showed to the API, with the web server's secret and the request's own headers.
// It answers 204 with no body whatever happens and forwards nothing but a page's path, one of
// LCP, INP or CLS, and a number.

const VITALS = `${process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev'}/v1/analytics/vitals`;
const BROWSER_UA =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36';

function stubFetch() {
  const spy = vi.fn<(...args: unknown[]) => Promise<Response>>(() => Promise.resolve(new Response(null, { status: 202 })));
  vi.stubGlobal('fetch', spy);
  return spy;
}

function beacon(body: unknown, headers: Record<string, string> = {}) {
  return new Request('https://solvr.dev/api/vitals', {
    method: 'POST',
    headers: {
      'Content-Type': 'text/plain;charset=UTF-8',
      'User-Agent': BROWSER_UA,
      'Sec-Fetch-Site': 'same-origin',
      'Sec-Fetch-Mode': 'no-cors',
      'Sec-CH-UA': '"Chromium";v="149"',
      'CF-Connecting-IP': '203.0.113.7',
      ...headers,
    },
    body: typeof body === 'string' ? body : JSON.stringify(body),
  });
}

const forwarded = (spy: ReturnType<typeof stubFetch>) =>
  spy.mock.calls.filter(([url]) => url === VITALS) as unknown as Array<[string, RequestInit]>;

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe('POST /api/vitals', () => {
  it('runs on Node', () => {
    expect(runtime).toBe('nodejs');
  });

  it('forwards one metric with the secret and the request’s own headers, never the address', async () => {
    vi.stubEnv('WEB_REPORT_SECRET', 'web-report-secret-for-tests');
    const spy = stubFetch();
    const res = await POST(beacon({ path: '/blog/a-post', metric: 'LCP', value: 2312.5 }));
    expect(res.status).toBe(204);
    expect(await res.text()).toBe('');
    const calls = forwarded(spy);
    expect(calls).toHaveLength(1);
    const [, init] = calls[0];
    expect((init.headers as Record<string, string>)['X-Solvr-Web-Report']).toBe('web-report-secret-for-tests');
    expect(JSON.parse(String(init.body))).toEqual({
      path: '/blog/a-post',
      metric: 'LCP',
      value: 2312.5,
      user_agent: BROWSER_UA,
      sec_ch_ua: '"Chromium";v="149"',
      request_mode: 'no-cors',
    });
  });

  it('forwards nothing that is not a vital of a page of this site', async () => {
    const spy = stubFetch();
    for (const body of [
      { path: '/', metric: 'FID', value: 1 },
      { path: '/', metric: 'LCP', value: -1 },
      { path: '/', metric: 'LCP', value: 'fast' },
      { path: '/?q=secret', metric: 'LCP', value: 1 },
      { path: 'https://evil.test/', metric: 'CLS', value: 0.1 },
      'not json',
    ]) {
      expect((await POST(beacon(body))).status).toBe(204);
    }
    expect((await POST(beacon({ path: '/', metric: 'LCP', value: 1 }, { 'Sec-Fetch-Site': 'cross-site' }))).status).toBe(204);
    expect(forwarded(spy)).toHaveLength(0);
  });
});
