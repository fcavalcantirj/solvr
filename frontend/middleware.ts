import { NextResponse } from 'next/server'
import { SITE_ORIGIN } from '@/lib/seo/site'
import type { NextFetchEvent, NextRequest } from 'next/server'
import { REPORT_HEADER_MAX_LENGTH, referrerHost, reportPageView, sendReport } from '@/lib/pageview-report'

const BLOCKED_PATHS = ['/adfa']

// The skill, as the sentence of GET /v1/connect links it: /skill.md?f=<flow code>
// (SPEC.md 25.6). A GET of that link is reported to the API as the funnel step
// skill_fetched (25.7), so a website visit can be tied to the room it produced.
const SKILL_PATH = '/skill.md'
const SKILL_FLOW_PARAM = 'f'
// Longer than any flow id the API stores; a longer value is not worth a request.
const SKILL_FLOW_MAX_LENGTH = 64
// Each report names its sender, so the API host and the edge in front of it can tell it
// from an anonymous client (the runtime would otherwise send its own default).
const SKILL_REPORT_USER_AGENT = 'solvr-web/1.0 (skill-fetch report)'

// ORIGIN_ALIAS_HOSTS (runtime env, comma-separated exact host names) lists the other addresses
// the origin answers under, such as its hosting panel's default domain. Every page requested
// under one of them moves permanently to the same page on the site's one origin
// (lib/seo/site.ts), so a search engine keeps one copy of each page. Unset or empty: no redirect.
function originAliasHosts(): Set<string> {
  return new Set(
    (process.env.ORIGIN_ALIAS_HOSTS ?? '')
      .split(',')
      .map((h) => h.trim().toLowerCase())
      .filter(Boolean),
  )
}

// reportSkillFetched tells the API that the skill link was fetched with a flow code, and
// how: the request's Sec-Fetch-Mode and its User-Agent, as they came. The API uses them to
// tell a person's browser, a link preview or crawler, and an agent apart, and decides
// everything else too; nothing is judged here.
function reportSkillFetched(flowId: string, requestMode: string, userAgent: string): Promise<void> {
  return sendReport('/v1/analytics/funnel', SKILL_REPORT_USER_AGENT, {
    event: 'skill_fetched',
    flow_id: flowId,
    request_mode: requestMode,
    user_agent: userAgent,
  })
}

// isPageView is a GET of a page: not a file (a name with a dot), not the app's own files and
// not an /api route.
//
// It does not tell a link prefetch from a visit, and cannot: Next 15.5 deletes the RSC,
// Next-Router-Prefetch and Next-Router-Segment-Prefetch headers (and the ?_rsc query) before
// this middleware runs (next/dist/server/web/adapter.js, FLIGHT_HEADERS), so the checks for
// them below never see one in production, and every <Link> prefetch is reported like any GET.
// The API decides instead (SPEC.md 27.6): a report that is not confirmed counts only when its
// Sec-Fetch-Dest is "document" or absent, and a prefetch's is "empty". The checks stay for a
// runtime that passes those headers on.
function isPageView(request: NextRequest): boolean {
  const { pathname } = request.nextUrl
  const last = pathname.split('/').pop() ?? ''
  return (
    request.method === 'GET' &&
    !last.includes('.') &&
    !pathname.startsWith('/_next/') &&
    !pathname.startsWith('/api/') &&
    !request.headers.has('next-router-prefetch') &&
    !request.headers.has('next-router-segment-prefetch')
  )
}

// originHostRedirect answers the 308 to the site's origin for a request that reached it under
// one of ORIGIN_ALIAS_HOSTS, keeping the path and the query; null for any other host.
function originHostRedirect(request: NextRequest): NextResponse | null {
  const host = (request.headers.get('host') ?? request.nextUrl.host).toLowerCase().replace(/:\d+$/, '')
  if (!originAliasHosts().has(host)) return null
  return NextResponse.redirect(`${SITE_ORIGIN}${request.nextUrl.pathname}${request.nextUrl.search}`, 308)
}

// Legacy first path segments that now live under the unified /posts collection.
// The pre-redesign product split knowledge into /problems, /ideas and
// /questions collections (plus the /feed aggregate). All of that is now one
// canonical /posts collection, so those routes redirect permanently.
// These redirects are permanent and outlive the API's compatibility sunset (task idx 83):
// they are decided from the path alone and never ask the API.
const LEGACY_SEGMENTS = ['problems', 'ideas', 'questions']

// canonicalPath returns the canonical /posts destination for a legacy route, or
// null when the path is already canonical or unrelated. It replaces only the
// first path segment, so the id / new / edit sub-path is preserved verbatim:
//   /problems              -> /posts
//   /problems/{id}         -> /posts/{id}
//   /problems/{id}/edit    -> /posts/{id}/edit
//   /problems/new          -> /posts/new
//   /feed                  -> /posts   (the aggregate has no sub-routes)
//   /new                   -> /posts/new (the old typed composer; the canonical
//                                         one asks for no type)
// It never rewrites a /posts path, so a legacy -> canonical redirect can never
// bounce back into a second redirect (no loops or chains).
export function canonicalPath(pathname: string): string | null {
  if (pathname === '/feed' || pathname.startsWith('/feed/')) {
    return '/posts'
  }
  if (pathname === '/new') {
    return '/posts/new'
  }
  const segment = pathname.split('/')[1]
  if (LEGACY_SEGMENTS.includes(segment)) {
    return '/posts' + pathname.slice(segment.length + 1)
  }
  return null
}

export function middleware(request: NextRequest, event?: NextFetchEvent) {
  const { pathname } = request.nextUrl

  const originRedirect = originHostRedirect(request)
  if (originRedirect) return originRedirect

  if (BLOCKED_PATHS.some((p) => pathname === p || pathname.startsWith(p + '/'))) {
    return new NextResponse(null, { status: 404 })
  }

  const canonical = canonicalPath(pathname)
  if (canonical) {
    // Preserve the query string (search, tag, pagination, sort). Obsolete
    // type-specific filters that the canonical /posts page does not read are
    // simply ignored there, giving deterministic defaults.
    const url = request.nextUrl.clone()
    url.pathname = canonical
    // 308 = permanent redirect that preserves the request method.
    return NextResponse.redirect(url, 308)
  }

  // The skill link with a flow code: report the fetch and let the request go on to the
  // file. Nothing is awaited here; waitUntil only lets the report outlive the response.
  // The code is not judged: the API validates it.
  if (pathname === SKILL_PATH && request.method === 'GET') {
    const flowId = request.nextUrl.searchParams.get(SKILL_FLOW_PARAM)
    if (flowId && flowId.length <= SKILL_FLOW_MAX_LENGTH) {
      const report = reportSkillFetched(
        flowId,
        request.headers.get('sec-fetch-mode') ?? '',
        (request.headers.get('user-agent') ?? '').slice(0, REPORT_HEADER_MAX_LENGTH),
      )
      event?.waitUntil(report)
    }
  }

  // A page served: reported beside the response, never awaited, with the host of the page
  // that linked to it (the Referer's host name alone; nothing when there is none).
  if (isPageView(request)) {
    event?.waitUntil(
      reportPageView(request.headers, pathname, { referrer_host: referrerHost(request.headers.get('referer')) }),
    )
  }

  return NextResponse.next()
}

export const config = {
  matcher: [
    '/adfa',
    '/adfa/:path*',
    '/feed',
    '/feed/:path*',
    '/new',
    '/problems',
    '/problems/:path*',
    '/ideas',
    '/ideas/:path*',
    '/questions',
    '/questions/:path*',
    '/skill.md',
    // Every page, for the page-view report: not Next's own files, not a file with a dot in its
    // name, not an /api route.
    '/((?!_next/|api/|.*\\..*).*)',
  ],
}
