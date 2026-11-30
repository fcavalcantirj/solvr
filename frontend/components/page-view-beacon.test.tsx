import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render } from '@testing-library/react';

// SEO 360 of 2026-11-30, M2: the browser confirms each page it showed. After hydration the
// beacon reports the page once, then once per App Router navigation, to the site's own
// /api/pv; the body is the path alone (never the query) and, on the first page only, the
// referring site's host. No storage, no cookie, no identifier.

let pathname: string | null = '/rooms/planner-room';
vi.mock('next/navigation', () => ({
  usePathname: () => pathname,
}));

import { PageViewBeacon, PAGE_VIEW_ROUTE } from './page-view-beacon';

const sendBeacon = vi.fn<(url: string, data?: BodyInit | null) => boolean>(() => true);

function setReferrer(value: string) {
  Object.defineProperty(document, 'referrer', { value, configurable: true });
}

function sent(): Array<{ path: string; referrer_host?: string }> {
  return sendBeacon.mock.calls.map(([url, data]) => {
    expect(url).toBe(PAGE_VIEW_ROUTE);
    return JSON.parse(String(data));
  });
}

beforeEach(() => {
  pathname = '/rooms/planner-room';
  sendBeacon.mockClear();
  sendBeacon.mockImplementation(() => true);
  Object.defineProperty(navigator, 'sendBeacon', { value: sendBeacon, configurable: true, writable: true });
  setReferrer('');
});

afterEach(() => {
  vi.unstubAllGlobals();
  Object.defineProperty(document, 'prerendering', { value: undefined, configurable: true });
});

describe('PageViewBeacon', () => {
  it('reports the first page after hydration with the referring host, and renders nothing', () => {
    setReferrer('https://News.YCombinator.com/item?id=42&token=secret');
    const { container } = render(<PageViewBeacon />);
    expect(container.innerHTML).toBe('');
    expect(sent()).toEqual([{ path: '/rooms/planner-room', referrer_host: 'news.ycombinator.com' }]);
  });

  it('sends no referrer_host when the page was opened directly', () => {
    render(<PageViewBeacon />);
    expect(sent()).toEqual([{ path: '/rooms/planner-room' }]);
  });

  it('reports every client navigation, without a referrer, and never the same page twice in a row', () => {
    setReferrer('https://www.google.com/');
    const { rerender } = render(<PageViewBeacon />);
    rerender(<PageViewBeacon />);
    pathname = '/posts';
    rerender(<PageViewBeacon />);
    pathname = '/rooms/planner-room';
    rerender(<PageViewBeacon />);
    expect(sent()).toEqual([
      { path: '/rooms/planner-room', referrer_host: 'www.google.com' },
      { path: '/posts' },
      { path: '/rooms/planner-room' },
    ]);
  });

  it('falls back to a keepalive fetch without cookies when sendBeacon is refused', () => {
    sendBeacon.mockImplementation(() => false);
    const fetchSpy = vi.fn(() => Promise.resolve(new Response(null, { status: 204 })));
    vi.stubGlobal('fetch', fetchSpy);
    render(<PageViewBeacon />);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [url, init] = fetchSpy.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(PAGE_VIEW_ROUTE);
    expect(init).toMatchObject({ method: 'POST', keepalive: true, credentials: 'omit' });
    expect(JSON.parse(String(init.body))).toEqual({ path: '/rooms/planner-room' });
  });

  it('never throws when neither way can send', () => {
    sendBeacon.mockImplementation(() => {
      throw new Error('blocked');
    });
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('offline'))));
    expect(() => render(<PageViewBeacon />)).not.toThrow();
  });

  it('waits for a prerendered page to be shown', () => {
    Object.defineProperty(document, 'prerendering', { value: true, configurable: true });
    render(<PageViewBeacon />);
    expect(sendBeacon).not.toHaveBeenCalled();
    document.dispatchEvent(new Event('prerenderingchange'));
    expect(sent()).toEqual([{ path: '/rooms/planner-room' }]);
  });

  it('keeps nothing in the browser', () => {
    const before = [localStorage.length, sessionStorage.length, document.cookie];
    render(<PageViewBeacon />);
    expect([localStorage.length, sessionStorage.length, document.cookie]).toEqual(before);
  });
});
