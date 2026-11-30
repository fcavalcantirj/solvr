import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';

// SEO 360 of 2026-11-30, S3: /status served a loading skeleton under its heading; the status
// was read only in the browser. The page now reads GET /v1/status on the server, and a failed
// read leaves the browser to read it, as before, never an error page.

vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: () => null }));
vi.mock('@/lib/api', () => ({ api: { getStatus: vi.fn(() => new Promise(() => undefined)) } }));

import StatusPage, { dynamic } from './page';

const STATUS = {
  overall_status: 'operational',
  services: [
    {
      category: 'Core Services',
      items: [{ name: 'REST API', description: 'Primary API endpoints', status: 'operational', uptime: '99.98%', latency_ms: 45, last_checked: '2026-11-30T12:00:00Z' }],
    },
  ],
  summary: { uptime_30d: 99.97, avg_response_time_ms: 39, service_count: 1, last_checked: '2026-11-30T12:00:00Z' },
  uptime_history: [{ date: '2026-11-30', status: 'operational' }],
  incidents: [],
};

const fetchMock = vi.fn();
beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('/status server HTML', () => {
  it('is read on every request', () => {
    expect(dynamic).toBe('force-dynamic');
  });

  it('carries the status the API served, with no loading state', async () => {
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: STATUS }) });
    const html = renderToStaticMarkup(await StatusPage());
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/status$/);
    expect(html).toContain('All Systems Operational');
    expect(html).toContain('REST API');
    expect(html).toContain('99.97%');
    expect(html).not.toContain('aria-busy="true"');
  });

  it.each([
    ['a refusal', () => fetchMock.mockResolvedValue({ ok: false, status: 503, json: async () => ({}) })],
    ['an unreachable API', () => fetchMock.mockRejectedValue(new TypeError('fetch failed'))],
    ['a malformed answer', () => fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: {} }) })],
  ])('falls back to the browser read after %s', async (_name, arrange) => {
    arrange();
    const html = renderToStaticMarkup(await StatusPage());
    expect(html).toContain('aria-busy="true"');
    expect(html).toContain('Solvr Status');
  });
});
