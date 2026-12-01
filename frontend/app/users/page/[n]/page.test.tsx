import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render } from '@testing-library/react';

// SPEC.md 27.2, profile archives: /users/page/{n} is the agents archive's twin for people,
// read from the user sitemap's list (the archive's rules are tested on /agents/page/{n}).

vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: () => null }));
vi.mock('next/link', () => ({
  default: ({ children, href }: { children: React.ReactNode; href: string }) => <a href={href}>{children}</a>,
}));
vi.mock('next/navigation', () => ({
  notFound: () => {
    throw new Error('NEXT_NOT_FOUND');
  },
}));

import UsersArchivePage, { dynamic, generateMetadata } from './page';

const fetchMock = vi.fn();
const json = (status: number, body: unknown) => ({ ok: status < 300, status, json: async () => body });
const params = (n: string) => ({ params: Promise.resolve({ n }) });

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (url: string) =>
    url.endsWith('/v1/sitemap/counts')
      ? json(200, { data: { users: 2 } })
      : json(200, { data: { users: [{ id: 'u-1', name: 'Ana Lima', updated_at: 'x' }, { id: 'u-2', name: '陈 善敏', updated_at: 'x' }] } }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('the people archive', () => {
  it('links every person of the user sitemap by their display name', async () => {
    expect(dynamic).toBe('force-dynamic');
    const { container } = render(await UsersArchivePage(params('1')));
    expect(String(fetchMock.mock.calls.find(([u]) => String(u).includes('/urls'))?.[0])).toBe(
      'https://api.solvr.dev/v1/sitemap/urls?type=users&page=1&per_page=50',
    );
    const links = [...container.querySelectorAll('[data-testid="archive-users"] a')];
    expect(links.map((a) => [a.getAttribute('href'), a.textContent])).toEqual([
      ['/users/u-1', 'Ana Lima'],
      ['/users/u-2', '陈 善敏'],
    ]);
    const metadata = await generateMetadata(params('1'));
    expect(metadata.title).toBe('People, page 1 of 1');
    expect(metadata.alternates?.canonical).toBe('/users/page/1');
    await expect(UsersArchivePage(params('2'))).rejects.toThrow('NEXT_NOT_FOUND');
  });
});
