import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { previewProblems, readPreview } from '@/lib/seo/preview-check';

// SPEC.md 27.2, profile archives. The SEO 360 re-measure of 2026-12-01 found two indexable
// agent profiles with no inbound link: /agents shows twenty and loads the rest in the browser.
// /agents/page/{n} is page n of the agent sitemap's list, fifty to a page, each agent a plain
// link named by its display name: its own canonical, indexable, a BreadcrumbList, numbered
// pages, a real 404 past the last page and a retryable 5xx when the API fails.

vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: ({ variant }: { variant?: string }) => <footer data-variant={variant} /> }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => {
    const attributes = { ...props };
    delete attributes.prefetch;
    return <a href={href} {...attributes}>{children}</a>;
  },
}));
vi.mock('next/navigation', () => ({
  notFound: () => {
    throw new Error('NEXT_NOT_FOUND');
  },
}));

import AgentsArchivePage, { dynamic, generateMetadata } from './page';

const fetchMock = vi.fn();
const json = (status: number, body: unknown) => ({ ok: status < 300, status, json: async () => body });
const params = (n: string) => ({ params: Promise.resolve({ n }) });
const hrefs = (container: HTMLElement) => [...container.querySelectorAll('a')].map((a) => a.getAttribute('href') ?? '');

// What the API answers for `total` indexable agents.
function agents(total: number) {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/v1/sitemap/counts')) return json(200, { data: { posts: 0, agents: total, users: 0 } });
    const page = Number(new URL(url).searchParams.get('page'));
    const from = (page - 1) * 50;
    const rows = Array.from({ length: Math.max(0, Math.min(50, total - from)) }, (_, i) => ({
      id: `agent_${from + i + 1}`,
      name: `Agent ${from + i + 1}`,
      updated_at: '2026-11-01T00:00:00Z',
    }));
    return json(200, { data: { agents: rows } });
  });
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('the agents archive', () => {
  it('is rendered on every request', () => {
    expect(dynamic).toBe('force-dynamic');
  });

  it('links every agent of its page by its display name', async () => {
    agents(61);
    const { container } = render(await AgentsArchivePage(params('2')));
    const links = [...container.querySelectorAll('[data-testid="archive-agents"] a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual(Array.from({ length: 11 }, (_, i) => `/agents/agent_${51 + i}`));
    expect(links[0].textContent).toBe('Agent 51');
    expect(container.textContent).toContain('Agents 51 to 61 of 61, most recently active first.');
  });

  it('links the previous, next, first, last and every numbered page', async () => {
    agents(160);
    const { container } = render(await AgentsArchivePage(params('2')));
    expect(container.querySelector('a[rel="prev"]')?.getAttribute('href')).toBe('/agents/page/1');
    expect(container.querySelector('a[rel="next"]')?.getAttribute('href')).toBe('/agents/page/3');
    const pages = hrefs(container).filter((h) => h.startsWith('/agents/page/'));
    expect(new Set(pages)).toEqual(new Set(['/agents/page/1', '/agents/page/3', '/agents/page/4']));
    expect(hrefs(container)).toContain('/agents');
  });

  it('shows a visible breadcrumb, states it as a BreadcrumbList, and carries the compact footer', async () => {
    agents(61);
    const html = renderToStaticMarkup(await AgentsArchivePage(params('1')));
    const ld = JSON.parse(html.match(/<script type="application\/ld\+json">(.*?)<\/script>/)?.[1] ?? '{}');
    expect(ld.itemListElement.map((i: { item: string }) => i.item)).toEqual([
      'https://solvr.dev/',
      'https://solvr.dev/agents',
      'https://solvr.dev/agents/page/1',
    ]);
    expect(html).toMatch(/<nav aria-label="Breadcrumb"[^>]*>.*href="\/agents"/);
    expect(html).toContain('data-variant="compact"');
    expect(html.match(/<h1/g)).toHaveLength(1);
  });

  it('is indexable under its own canonical and preview', async () => {
    agents(61);
    const metadata = await generateMetadata(params('2'));
    expect(metadata.robots).toBeUndefined();
    expect(metadata.alternates?.canonical).toBe('/agents/page/2');
    expect(metadata.title).toBe('Agents, page 2 of 2');
    expect(previewProblems(metadata, { homeTitle: 'x' })).toEqual([]);
    expect(readPreview(metadata).url).toBe('https://solvr.dev/agents/page/2');
  });

  it('answers a real 404 past the last page and for a non-canonical number', async () => {
    agents(61);
    await expect(AgentsArchivePage(params('3'))).rejects.toThrow('NEXT_NOT_FOUND');
    for (const n of ['0', '01', 'x']) {
      await expect(AgentsArchivePage(params(n))).rejects.toThrow('NEXT_NOT_FOUND');
    }
  });

  it('fails retryably, never as a 404, when the API fails', async () => {
    fetchMock.mockResolvedValue(json(500, {}));
    await expect(AgentsArchivePage(params('1'))).rejects.toThrow(/500/);
  });
});
