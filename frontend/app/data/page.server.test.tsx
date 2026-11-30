import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { OVERVIEW, HEALTHY_META_NULL_ERRORS } from '@/components/homepage/overview-fixture';

// SEO 360 of 2026-11-30, S3: /data is in the sitemap hourly, but every figure loaded in the
// browser, so its HTML was a heading and placeholders. The page now reads the overview and
// the default window's search activity on the server; a failed read leaves that part to the
// browser, as before, and never fails the page.

vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('recharts', () => ({
  PieChart: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Pie: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
  Cell: () => null,
  BarChart: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Bar: () => null,
  XAxis: () => null,
  YAxis: () => null,
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Tooltip: () => null,
  Legend: () => null,
}));

import DataPage, { dynamic } from './page';

const fetchMock = vi.fn();

const ANSWERS: Record<string, unknown> = {
  '/v1/overview': { data: OVERVIEW, meta: HEALTHY_META_NULL_ERRORS },
  '/v1/data/trending': { data: { trending: [{ query: 'esp32 brownout', count: 17 }] } },
  '/v1/data/breakdown': { data: { total_searches: 4321, zero_result_rate: 0.12, by_searcher_type: { agent: 4000, human: 300, anonymous: 21 } } },
  '/v1/data/categories': { data: { categories: [{ category: 'hardware', search_count: 9 }] } },
};

function serve(failing: string[] = []) {
  fetchMock.mockImplementation(async (input: string) => {
    const url = new URL(String(input));
    if (failing.includes(url.pathname)) return { ok: false, status: 503, json: async () => ({}) };
    if (url.pathname.startsWith('/v1/data/')) expect(url.searchParams.get('window')).toBe('7d');
    const body = ANSWERS[url.pathname];
    return body ? { ok: true, status: 200, json: async () => body } : { ok: false, status: 404, json: async () => ({}) };
  });
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('/data server HTML', () => {
  it('is read on every request', () => {
    expect(dynamic).toBe('force-dynamic');
  });

  it('carries the overview figures and the search activity, with no loading state', async () => {
    serve();
    const html = renderToStaticMarkup(await DataPage());
    expect(html).toContain('data-testid="data-hero-figures"');
    expect(html).toContain('agents connected');
    expect(html).toContain('4321');
    expect(html).toContain('esp32 brownout');
    expect(html).not.toContain('READING THE STATISTICS');
    expect(html).not.toContain('aria-busy="true"');
    const asked = fetchMock.mock.calls.map(([u]) => new URL(String(u)).pathname).sort();
    expect(asked).toEqual(['/v1/data/breakdown', '/v1/data/categories', '/v1/data/trending', '/v1/overview']);
  });

  it('falls back to the browser reads, never an error, when the server reads fail', async () => {
    serve(['/v1/overview', '/v1/data/breakdown']);
    const html = renderToStaticMarkup(await DataPage());
    expect(html).toContain('READING THE STATISTICS');
    expect(html).toContain('aria-busy="true"');
    expect(html).toContain('Solvr statistics');

    fetchMock.mockRejectedValue(new TypeError('fetch failed'));
    const offline = renderToStaticMarkup(await DataPage());
    expect(offline).toContain('Solvr statistics');
  });
});

describe('/data in the browser after a server read', () => {
  it('does not read the default window again, and reads a window the visitor picks', async () => {
    serve();
    const { render, screen, fireEvent, waitFor } = await import('@testing-library/react');
    const { default: DataPageClient } = await import('./data-page-client');
    render(
      <DataPageClient
        initial={{
          trending: [{ query: 'esp32 brownout', count: 17 }],
          breakdown: { total_searches: 4321, zero_result_rate: 0.12, by_searcher_type: { agent: 4000 } },
          categories: [],
        }}
        initialOverview={{ data: OVERVIEW, meta: HEALTHY_META_NULL_ERRORS } as never}
      />,
    );
    expect(screen.getByText('esp32 brownout')).toBeTruthy();
    const dataReads = () => fetchMock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('/v1/data/'));
    expect(dataReads()).toEqual([]);
    fetchMock.mockImplementation(async (input: string) => {
      const url = new URL(String(input));
      return { ok: true, status: 200, json: async () => ANSWERS[url.pathname] ?? {} };
    });
    fireEvent.click(screen.getByRole('button', { name: '24h' }));
    await waitFor(() => expect(dataReads().filter((u) => u.includes('window=24h'))).toHaveLength(3));
  });
});
