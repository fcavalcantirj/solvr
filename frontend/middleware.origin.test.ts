import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest';
import { NextRequest } from 'next/server';
import type { NextFetchEvent } from 'next/server';
import { middleware } from './middleware';

// SEO 360 of 2026-11-30, S9: the origin answered the whole site with 200 under its hosting
// panel's address, a second copy of every page. The hosts to move are configuration
// (ORIGIN_ALIAS_HOSTS, exact names): a request under one of them moves permanently to the same
// path and query on solvr.dev; every other host, the site's own and a local server included,
// is never redirected, and with the setting unset nothing is.

function fakeEvent() {
  const waitUntil = vi.fn<(promise: Promise<unknown>) => void>();
  return { event: { waitUntil } as unknown as NextFetchEvent, waitUntil };
}

beforeEach(() => {
  vi.stubEnv('ORIGIN_ALIAS_HOSTS', ' solvr-web.k3x9.easypanel.host , other-alias.example.net');
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe('middleware: an alias host of the origin moves to solvr.dev', () => {
  it.each([
    ['https://solvr-web.k3x9.easypanel.host/posts/abc?ref=hn', 'https://solvr.dev/posts/abc?ref=hn'],
    ['https://solvr-web.k3x9.easypanel.host/', 'https://solvr.dev/'],
    ['https://SOLVR-WEB.K3X9.EASYPANEL.HOST/blog', 'https://solvr.dev/blog'],
    ['http://solvr-web.k3x9.easypanel.host:3000/rooms/planner-room', 'https://solvr.dev/rooms/planner-room'],
    ['https://solvr-web.k3x9.easypanel.host/skill.md?f=k7m2p9xq', 'https://solvr.dev/skill.md?f=k7m2p9xq'],
    ['https://solvr-web.k3x9.easypanel.host/problems/abc', 'https://solvr.dev/problems/abc'],
  ])('answers %s with a 308 to %s', (from, to) => {
    const res = middleware(new NextRequest(from), fakeEvent().event);
    expect(res.status).toBe(308);
    expect(res.headers.get('location')).toBe(to);
  });

  it('reads the Host header the proxy forwards', () => {
    const res = middleware(
      new NextRequest('http://0.0.0.0:3000/connect', { headers: { Host: 'solvr-web.k3x9.easypanel.host' } }),
      fakeEvent().event,
    );
    expect(res.status).toBe(308);
    expect(res.headers.get('location')).toBe('https://solvr.dev/connect');
  });

  it('reports no page view and no skill fetch for a redirected request', () => {
    const spy = vi.fn(() => Promise.resolve(new Response(null, { status: 202 })));
    vi.stubGlobal('fetch', spy);
    const { event, waitUntil } = fakeEvent();
    middleware(new NextRequest('https://solvr-web.k3x9.easypanel.host/skill.md?f=k7m2p9xq'), event);
    middleware(new NextRequest('https://solvr-web.k3x9.easypanel.host/rooms'), event);
    expect(spy).not.toHaveBeenCalled();
    expect(waitUntil).not.toHaveBeenCalled();
  });

  it.each([
    'https://solvr.dev/posts',
    'https://www.solvr.dev/posts',
    'http://localhost:3000/posts',
    'http://127.0.0.1:3400/posts',
    'https://easypanel.host.example.com/posts',
    'https://noteasypanel.host/posts',
    'https://another-web.k3x9.easypanel.host/posts',
  ])('never redirects %s', (url) => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(null, { status: 202 }))));
    const res = middleware(new NextRequest(url), fakeEvent().event);
    expect(res.status).not.toBe(308);
    expect(res.headers.get('x-middleware-next')).toBe('1');
  });

  it('redirects the second listed alias too', () => {
    const res = middleware(new NextRequest('https://other-alias.example.net/blog?x=1'), fakeEvent().event);
    expect(res.status).toBe(308);
    expect(res.headers.get('location')).toBe('https://solvr.dev/blog?x=1');
  });

  it('redirects nothing when ORIGIN_ALIAS_HOSTS is unset', () => {
    vi.stubEnv('ORIGIN_ALIAS_HOSTS', '');
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(null, { status: 202 }))));
    const res = middleware(new NextRequest('https://solvr-web.k3x9.easypanel.host/posts'), fakeEvent().event);
    expect(res.status).not.toBe(308);
  });
});
