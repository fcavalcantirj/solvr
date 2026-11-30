import { serverFetch } from '@/lib/server-fetch';

// The search activity /data shows under its statistics, read on the server for the page's
// first HTML (SEO 360 of 2026-11-30): GET /v1/data/trending, /breakdown and /categories for
// the default window, without automated searches, the same three reads the browser makes
// (app/data/data-page-client.tsx). The API decides every figure; this file only asks.
//
// It never throws and never hangs: a refused, unreachable, slow or malformed answer is null,
// and the page then reads the activity in the browser, as it always did.

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev';

// How long the page waits for the API before rendering without the activity.
const READ_TIMEOUT_MS = 5000;

export const DEFAULT_DATA_WINDOW = '7d';

export interface TrendingQuery {
  query: string;
  count: number;
}

export interface BreakdownData {
  total_searches: number;
  zero_result_rate: number;
  by_searcher_type: Record<string, number>;
  window?: string;
}

export interface CategoryData {
  category: string;
  search_count: number;
}

export interface SearchActivity {
  trending: TrendingQuery[];
  breakdown: BreakdownData;
  categories: CategoryData[];
}

async function read(path: string, signal: AbortSignal): Promise<{ data?: unknown } | null> {
  const res = await serverFetch(`${API_BASE_URL}${path}`, { cache: 'no-store', signal });
  if (!res.ok) return null;
  return (await res.json()) as { data?: unknown } | null;
}

export async function getInitialSearchActivity(): Promise<SearchActivity | null> {
  const query = `window=${DEFAULT_DATA_WINDOW}`;
  try {
    const signal = AbortSignal.timeout(READ_TIMEOUT_MS);
    const [trend, breakdown, categories] = await Promise.all([
      read(`/v1/data/trending?${query}`, signal),
      read(`/v1/data/breakdown?${query}`, signal),
      read(`/v1/data/categories?${query}`, signal),
    ]);
    const trending = (trend?.data as { trending?: unknown } | undefined)?.trending;
    const byType = breakdown?.data as BreakdownData | undefined;
    const cats = (categories?.data as { categories?: unknown } | undefined)?.categories;
    if (!Array.isArray(trending) || !byType || typeof byType.total_searches !== 'number' || !Array.isArray(cats)) {
      return null;
    }
    return { trending: trending as TrendingQuery[], breakdown: byType, categories: cats as CategoryData[] };
  } catch {
    return null;
  }
}
