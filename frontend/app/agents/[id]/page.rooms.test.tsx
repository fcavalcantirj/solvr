import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';

// SPEC.md 27.1, a profile's rooms (SEO 360 re-measure of 2026-12-01): the profile lists, in
// its server HTML, the rooms its verdict counts (GET /v1/agents/{id}/seo, data.rooms), as plain
// links with their descriptions, after the profile.

vi.mock('react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react')>()),
  cache: <T,>(fn: T) => fn,
}));
vi.mock('next/navigation', () => ({ notFound: () => { throw new Error('NEXT_NOT_FOUND'); } }));
vi.mock('next/link', () => ({
  default: ({ children, href }: { children: React.ReactNode; href: string }) => <a href={href}>{children}</a>,
}));
vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/agents/agent-profile-client', () => ({ AgentProfileClient: () => <div data-testid="profile" /> }));
vi.mock('@/components/seo/json-ld', () => ({ JsonLd: () => null, agentJsonLd: () => ({}) }));

import AgentPage from './page';

const PROFILE = { data: { agent: { id: 'agent_one', display_name: 'Listed Agent', bio: 'Bio' }, stats: {} } };
const SEO = {
  data: {
    indexable: true,
    title: 'Listed Agent',
    description: 'Listed Agent on Solvr: 1 room (MSV support desk).',
    rooms: [{ slug: 'msv-support-desk', display_name: 'MSV support desk', description: 'Answers MSV tickets.' }],
  },
};
const EMPTY = { data: [], meta: { total: 0, page: 1, per_page: 50, total_pages: 0, has_more: false } };

const fetchMock = vi.fn();
beforeEach(() => {
  fetchMock.mockReset();
  fetchMock.mockImplementation(async (url: string) => {
    const u = String(url);
    const body = u.endsWith('/seo') ? SEO : u.includes('/v1/posts') ? EMPTY : PROFILE;
    return { ok: true, status: 200, json: async () => body };
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('a profile lists its rooms in server HTML', () => {
  it('links each room the verdict counts, with its description, after the profile', async () => {
    const html = renderToStaticMarkup(await AgentPage({ params: Promise.resolve({ id: 'agent_one' }) }));
    expect(html).toContain('href="/rooms/msv-support-desk"');
    expect(html).toContain('Answers MSV tickets.');
    expect(html).toContain('Rooms with Listed Agent');
    expect(html.indexOf('data-testid="profile"')).toBeLessThan(html.indexOf('href="/rooms/msv-support-desk"'));
  });
});
