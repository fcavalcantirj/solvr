import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render } from '@testing-library/react';

// SPEC.md 27.6, field Core Web Vitals: the browser sends each page's LCP, INP and CLS once, as
// {path, metric, value}, to the site's own /api/vitals; no other metric, no query string, no
// cookie or storage.

let report: ((metric: { name: string; value: number }) => void) | undefined;
vi.mock('next/web-vitals', () => ({
  useReportWebVitals: (cb: typeof report) => {
    report = cb;
  },
}));

import { WebVitalsBeacon, WEB_VITALS_ROUTE } from './web-vitals-beacon';

const sendBeacon = vi.fn<(...args: unknown[]) => boolean>(() => true);

beforeEach(() => {
  sendBeacon.mockClear();
  report = undefined;
  Object.defineProperty(navigator, 'sendBeacon', { value: sendBeacon, configurable: true });
  window.history.replaceState(null, '', '/posts/abc?q=secret#x');
});

describe('WebVitalsBeacon', () => {
  it('sends LCP, INP and CLS of the page, by its path alone, to /api/vitals', () => {
    render(<WebVitalsBeacon />);
    expect(WEB_VITALS_ROUTE).toBe('/api/vitals');
    for (const [name, value] of [['LCP', 2312.5], ['INP', 88], ['CLS', 0.02]] as const) report?.({ name, value });
    expect(sendBeacon).toHaveBeenCalledTimes(3);
    expect(sendBeacon.mock.calls.map(([url, body]) => [url, JSON.parse(String(body))])).toEqual([
      ['/api/vitals', { path: '/posts/abc', metric: 'LCP', value: 2312.5 }],
      ['/api/vitals', { path: '/posts/abc', metric: 'INP', value: 88 }],
      ['/api/vitals', { path: '/posts/abc', metric: 'CLS', value: 0.02 }],
    ]);
  });

  it('sends no other metric', () => {
    render(<WebVitalsBeacon />);
    for (const name of ['FCP', 'TTFB', 'Next.js-hydration']) report?.({ name, value: 1 });
    expect(sendBeacon).not.toHaveBeenCalled();
  });
});
