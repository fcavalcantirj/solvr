import { describe, it, expect } from 'vitest';
import { parseHead, extractLinks, isNoindex, checkPage, relLink, messageAnchors, structuredProblems, legacyProblems } from './seo-verify.mjs';

const page = `<!DOCTYPE html><html><head>
<title>Kestrel build | Solvr</title>
<meta name="description" content="Plan &amp; ship"/>
<meta name="robots" content="noindex, follow"/>
<link rel="canonical" href="https://solvr.dev/rooms/kestrel"/>
<script type="application/ld+json">{"@type":"WebPage"}</script>
</head><body>
<a href="/rooms">Rooms</a><a href="/rooms/kestrel/history/1">History 1</a>
<a href="https://example.com/x">out</a><a href="//cdn.example.com">cdn</a><a href="/rooms">dup</a>
<script>document.write('<a href="/hidden">x</a>')</script>
</body></html>`;

describe('seo-verify', () => {
  it('reads title, description, robots, canonical and JSON-LD from server HTML', () => {
    const head = parseHead(page);
    expect(head.title).toBe('Kestrel build | Solvr');
    expect(head.description).toBe('Plan & ship');
    expect(head.robots).toBe('noindex, follow');
    expect(head.canonical).toBe('https://solvr.dev/rooms/kestrel');
    expect(head.jsonLd).toEqual(['{"@type":"WebPage"}']);
  });

  it('extracts only same-site anchors a crawler without JavaScript can follow', () => {
    expect(extractLinks(page)).toEqual(['/rooms', '/rooms/kestrel/history/1']);
  });

  it('recognizes noindex', () => {
    expect(isNoindex('noindex, follow')).toBe(true);
    expect(isNoindex('index, follow')).toBe(false);
    expect(isNoindex(undefined)).toBe(false);
  });

  it('checks an indexable page against its canonical and robots', () => {
    const ok = `<link rel="canonical" href="https://solvr.dev/posts"/>`;
    expect(checkPage('/posts', 'index', { status: 200, html: ok }, 'https://solvr.dev')).toEqual([]);
    expect(checkPage('/posts?utm_source=x', 'index', { status: 200, html: ok }, 'https://solvr.dev')).toEqual([]);
    expect(checkPage('/posts', 'index', { status: 200, html: page }, 'https://solvr.dev')).toHaveLength(2);
    expect(checkPage('/', 'index', { status: 200, html: `<link rel="canonical" href="https://solvr.dev"/>` }, 'https://solvr.dev')).toEqual([]);
  });

  it('checks a noindex page', () => {
    expect(checkPage('/login', 'noindex', { status: 200, html: page }, 'https://solvr.dev')).toEqual([]);
    expect(checkPage('/login', 'noindex', { status: 200, html: '<title>x</title>' }, 'https://solvr.dev')).toEqual([
      '/login: robots "(none)", want noindex',
    ]);
  });
});

describe('seo-verify crawl helpers', () => {
  const page = `<a href="/rooms/x/history/1" rel="prev">Earlier</a><a rel="next" href="/rooms/x/history/3">Later</a>
<li id="message-101"></li><li id="message-102"></li><div id="messages-103"></div>`;

  it('finds the prev and next links', () => {
    expect(relLink(page, 'prev')).toBe('/rooms/x/history/1');
    expect(relLink(page, 'next')).toBe('/rooms/x/history/3');
    expect(relLink('<a href="/x">x</a>', 'next')).toBeUndefined();
  });

  it('counts rendered transcript messages', () => {
    expect(messageAnchors(page)).toEqual([101, 102]);
  });
});

describe('seo-verify structured data', () => {
  const ok = `<title>Kestrel Room | Solvr</title><script type="application/ld+json">{"@type":"WebPage","url":"https://solvr.dev/rooms/k","datePublished":"2026-01-01T00:00:00Z"}</script>`;

  it('accepts truthful structured data and a single-brand title', () => {
    expect(structuredProblems('/rooms/k', ok, 'https://solvr.dev')).toEqual({ problems: [], types: ['WebPage'] });
  });

  it('flags a doubled brand, a foreign URL, a bad date and unparseable JSON', () => {
    const bad = `<title>Rooms - Solvr | Solvr</title>
<script type="application/ld+json">{"@type":"WebPage","url":"http://evil.example/x","dateModified":"yesterday"}</script>
<script type="application/ld+json">{oops</script>`;
    const { problems } = structuredProblems('/rooms', bad, 'https://solvr.dev');
    expect(problems).toHaveLength(4);
  });

  // SEO 360 of 2026-11-30: post, room and blog post titles are absolute by design (the API's
  // title, no site name), so they may name Solvr once or not at all; every other page's
  // title still names it exactly once.
  it('accepts an absolute content title without the brand, and still flags a doubled one', () => {
    const ld = `<script type="application/ld+json">{"@type":"BlogPosting","url":"https://solvr.dev/blog/x"}</script>`;
    for (const path of ['/posts/3f2c1d1e-0000-4000-8000-000000000001', '/rooms/kestrel-room', '/blog/your-own-agent']) {
      expect(structuredProblems(path, `<title>Your own coding agent</title>${ld}`, 'https://solvr.dev').problems, path).toEqual([]);
      expect(structuredProblems(path, `<title>Solvr on Solvr</title>${ld}`, 'https://solvr.dev').problems, path).toHaveLength(1);
    }
    for (const path of ['/posts', '/rooms', '/blog', '/posts/page/2', '/blog/page/2', '/docs/guides/codex']) {
      expect(structuredProblems(path, `<title>Codex</title>`, 'https://solvr.dev').problems, path).toHaveLength(1);
    }
  });

  it('accepts the types added on 2026-11-30 and an image or sameAs off the site', () => {
    const html = `<title>Connect | Solvr</title>
<script type="application/ld+json">{"@type":"SoftwareApplication","url":"https://solvr.dev/connect","offers":{"@type":"Offer","price":"0"}}</script>
<script type="application/ld+json">{"@type":"ItemList","itemListElement":[{"@type":"ListItem","position":1,"url":"https://solvr.dev/docs/guides/codex"}]}</script>
<script type="application/ld+json">{"@type":"TechArticle","url":"https://solvr.dev/docs/guides/codex","mainEntityOfPage":{"@id":"https://solvr.dev/docs/guides/codex"}}</script>
<script type="application/ld+json">{"@type":"Organization","url":"https://solvr.dev/","sameAs":["https://github.com/fcavalcantirj/solvr"]}</script>
<script type="application/ld+json">{"@type":"BlogPosting","url":"https://solvr.dev/blog/x","image":"https://api.solvr.dev/v1/blog/x/cover.jpg"}</script>`;
    expect(structuredProblems('/connect', html, 'https://solvr.dev')).toEqual({
      problems: [],
      types: ['SoftwareApplication', 'ItemList', 'TechArticle', 'Organization', 'BlogPosting'],
    });
  });

  it('flags an unknown type and an image that is not an absolute https address', () => {
    const html = `<title>X | Solvr</title>
<script type="application/ld+json">{"@type":"Recipe","url":"https://solvr.dev/x"}</script>
<script type="application/ld+json">{"@type":"BlogPosting","url":"https://solvr.dev/blog/x","image":"/blog/x/og.png"}</script>`;
    expect(structuredProblems('/x', html, 'https://solvr.dev').problems).toHaveLength(2);
  });
});

describe('seo-verify legacy', () => {
  const id = '2f0c6a3e-0000-4000-8000-000000000001';
  it('accepts one 308 to the same post, then 200 or 404', () => {
    expect(legacyProblems(`/problems/${id}`, { status: 308, location: `http://h/posts/${id}` }, { status: 200 })).toEqual([]);
    expect(legacyProblems(`/ideas/${id}`, { status: 308, location: `/posts/${id}` }, { status: 404 })).toEqual([]);
  });

  it('flags a temporary redirect, a homepage redirect and a chain', () => {
    expect(legacyProblems(`/ideas/${id}`, { status: 302, location: `/posts/${id}` }, { status: 200 })).toHaveLength(1);
    expect(legacyProblems(`/ideas/${id}`, { status: 308, location: '/' }, { status: 200 })).toHaveLength(1);
    expect(legacyProblems(`/ideas/${id}`, { status: 308, location: `/posts/${id}` }, { status: 308 })).toHaveLength(1);
  });
});
