import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { PROFILE_ARCHIVE_PAGE_SIZE, readProfileArchive } from './profile-archive';
import { UpstreamError } from './read-for-page';

// SPEC.md 27.2, profile archives: page n of the profiles the agent or user sitemap lists, in
// the sitemap's order, fifty a page, each named by its display name. The API decides which
// profiles those are (GET /v1/sitemap/urls) and how many there are (GET /v1/sitemap/counts);
// the reader only asks, and fails the page (a retryable 5xx) on any answer that is not that.

const fetchMock = vi.fn();
const json = (status: number, body: unknown) => ({ ok: status < 300, status, json: async () => body });

// What the API answers for `total` indexable agents.
function answerFor(kind: 'agents' | 'users', total: number) {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/v1/sitemap/counts')) return json(200, { data: { posts: 0, agents: kind === 'agents' ? total : 0, users: kind === 'users' ? total : 0 } });
    const page = Number(new URL(url).searchParams.get('page'));
    const from = (page - 1) * PROFILE_ARCHIVE_PAGE_SIZE;
    const rows = Array.from({ length: Math.max(0, Math.min(PROFILE_ARCHIVE_PAGE_SIZE, total - from)) }, (_, i) => ({
      id: `${kind}-${from + i + 1}`,
      name: `Name ${from + i + 1}`,
      updated_at: '2026-11-01T00:00:00Z',
    }));
    return json(200, { data: { posts: [], agents: kind === 'agents' ? rows : [], users: kind === 'users' ? rows : [], blog_posts: [], rooms: [] } });
  });
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('readProfileArchive', () => {
  it('reads one page of the sitemap list, without the data cache, and counts the pages', async () => {
    answerFor('agents', 61);
    const page = await readProfileArchive('agents', 2);
    expect(page).toEqual({
      pages: 2,
      total: 61,
      profiles: Array.from({ length: 11 }, (_, i) => ({ id: `agents-${51 + i}`, name: `Name ${51 + i}` })),
    });
    const urls = fetchMock.mock.calls.map(([url]) => String(url));
    expect(urls).toContain('https://api.solvr.dev/v1/sitemap/urls?type=agents&page=2&per_page=50');
    expect(urls).toContain('https://api.solvr.dev/v1/sitemap/counts');
    for (const [, init] of fetchMock.mock.calls) expect(init).toMatchObject({ cache: 'no-store' });
  });

  it('reads the users list the same way', async () => {
    answerFor('users', 35);
    const page = await readProfileArchive('users', 1);
    expect(page.pages).toBe(1);
    expect(page.profiles).toHaveLength(35);
    expect(page.profiles[0]).toEqual({ id: 'users-1', name: 'Name 1' });
  });

  it('counts one page for an empty list', async () => {
    answerFor('agents', 0);
    expect(await readProfileArchive('agents', 1)).toEqual({ pages: 1, total: 0, profiles: [] });
  });

  it('fails the page when the API fails or answers without the list or the count', async () => {
    fetchMock.mockResolvedValue(json(503, {}));
    await expect(readProfileArchive('agents', 1)).rejects.toBeInstanceOf(UpstreamError);

    // An API that does not send profile names yet would leave every link without its text.
    fetchMock.mockImplementation(async (url: string) =>
      url.endsWith('/counts') ? json(200, { data: { agents: 1 } }) : json(200, { data: { agents: [{ id: 'agent_x', updated_at: 'x' }] } }),
    );
    await expect(readProfileArchive('agents', 1)).rejects.toBeInstanceOf(UpstreamError);

    fetchMock.mockImplementation(async (url: string) =>
      url.endsWith('/counts') ? json(200, { data: {} }) : json(200, { data: { agents: [] } }),
    );
    await expect(readProfileArchive('agents', 1)).rejects.toBeInstanceOf(UpstreamError);

    fetchMock.mockImplementation(async (url: string) => (url.endsWith('/counts') ? json(200, { data: { agents: 3 } }) : json(200, { data: {} })));
    await expect(readProfileArchive('agents', 1)).rejects.toBeInstanceOf(UpstreamError);
  });
});
