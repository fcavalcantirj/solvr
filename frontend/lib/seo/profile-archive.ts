import { readForPage, UpstreamError } from './read-for-page';

// The profile archives (SPEC.md 27.2): /agents/page/{n} and /users/page/{n}, page n of the
// profiles the agent and user sitemaps list, in the sitemap's order. /agents and /users show
// twenty and load the rest in the browser, so profiles beyond those had no inbound link (two
// indexable agents had none at all, SEO 360 re-measure of 2026-12-01). The API decides which
// profiles those are and names each one (GET /v1/sitemap/urls) and how many there are
// (GET /v1/sitemap/counts); this file only asks.

export type ProfileKind = 'agents' | 'users';

// How many profiles one archive page holds: the post archive's page size.
export const PROFILE_ARCHIVE_PAGE_SIZE = 50;

export interface ArchivedProfile {
  id: string;
  name: string;
}

export interface ProfileArchivePage {
  pages: number;
  total: number;
  profiles: ArchivedProfile[];
}

type Row = { id?: unknown; name?: unknown };

// readProfileArchive reads page n of one kind of profile. Any answer but the list and its
// count fails the page with a retryable 5xx: a page rendered without its profiles, or without
// their names, would take every link it carries away from them without a sign.
export async function readProfileArchive(kind: ProfileKind, page: number): Promise<ProfileArchivePage> {
  const listPath = `/v1/sitemap/urls?type=${kind}&page=${page}&per_page=${PROFILE_ARCHIVE_PAGE_SIZE}`;
  const countsPath = '/v1/sitemap/counts';
  const [list, counts] = await Promise.all([
    readForPage<{ data?: Record<string, Row[] | undefined> }>(listPath),
    readForPage<{ data?: Record<string, unknown> }>(countsPath),
  ]);
  const total = counts.data?.data?.[kind];
  if (typeof total !== 'number') throw new UpstreamError(`${countsPath}: API answered ${counts.status} without the ${kind} count`);
  const rows = list.data?.data?.[kind];
  if (!Array.isArray(rows)) throw new UpstreamError(`${listPath}: API answered ${list.status} without a list`);
  const profiles = rows.map((row) => {
    if (typeof row.id !== 'string' || typeof row.name !== 'string' || row.name === '') {
      throw new UpstreamError(`${listPath}: a ${kind} row came without its id or name`);
    }
    return { id: row.id, name: row.name };
  });
  return { pages: Math.max(1, Math.ceil(total / PROFILE_ARCHIVE_PAGE_SIZE)), total, profiles };
}
