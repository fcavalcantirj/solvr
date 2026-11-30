import type { APIStatusData } from '@/lib/api-types';
import { serverFetch } from '@/lib/server-fetch';

// GET /v1/status, read on the server for /status's first HTML (SEO 360 of 2026-11-30: the
// page served a loading skeleton). The API decides every figure; this file only asks.
//
// It never throws and never hangs: a refused, unreachable, slow or malformed answer is null,
// and the page then reads the status in the browser, as it always did.

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'https://api.solvr.dev';

// How long the page waits for the API before rendering without the status.
const STATUS_TIMEOUT_MS = 5000;

export async function getInitialStatus(): Promise<APIStatusData | null> {
  try {
    const res = await serverFetch(`${API_BASE_URL}/v1/status`, {
      cache: 'no-store',
      signal: AbortSignal.timeout(STATUS_TIMEOUT_MS),
    });
    if (!res.ok) return null;
    const body = (await res.json()) as { data?: APIStatusData } | null;
    return body?.data?.overall_status && body.data.summary ? body.data : null;
  } catch {
    return null;
  }
}
