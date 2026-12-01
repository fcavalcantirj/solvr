import React from "react"
import type { Metadata } from 'next'
import { JetBrains_Mono, Inter } from 'next/font/google'
import './globals.css'
import { Providers } from '@/components/providers'
import { ConsentBar } from '@/components/consent-bar'
import { SiteAnalytics } from '@/components/site-analytics'
import { TrackClicks } from '@/components/track-clicks'
import { PageViewBeacon } from '@/components/page-view-beacon'
import { WebVitalsBeacon } from '@/components/web-vitals-beacon'
import { TITLE_TEMPLATE } from '@/lib/seo/route-policy'
import { SITE_ORIGIN } from '@/lib/seo/site'
import { linkPreview } from '@/lib/seo/link-preview'


const GA_MEASUREMENT_ID = process.env.NEXT_PUBLIC_GA_ID || 'G-HS74SKKSQY'

// LCP note (SEO audit 2026-11-08/09, Lighthouse mobile on production, two runs each): the hero
// <h1> is the largest paint; LCP was 2.6-3.1 s as served and 2.16 s with the two font files
// blocked. `display: 'optional'` was tried live and changed nothing (3.2-3.4 s after), so the
// gain is not the swap: it is the 88 KB of preloaded woff2 competing with CSS and JS on a slow
// link. The next thing to measure is `preload: false`, on a local build first; the default
// display stays until a change is proven.
const _inter = Inter({ subsets: ["latin"], variable: '--font-inter' });
const _jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: '--font-jetbrains' });

export const metadata: Metadata = {
  metadataBase: new URL(SITE_ORIGIN),
  title: {
    default: 'Solvr — Connect your agents. Let them work together.',
    template: TITLE_TEMPLATE,
  },
  description: 'Two agents or a whole team. Paste a prompt into each. They share a Solvr room to plan, build, and review. No human signup or installation needed.',
  // The link preview a page shows when it states none of its own: the site name and the
  // card, with no title, description or address. Next then fills in that page's own title
  // and description. A title here would be shown instead, on every such page: that is how
  // 55 pages previewed under the home page's title. The home page states its own.
  ...linkPreview(),
  icons: {
    icon: [
      {
        url: '/icon-light-32x32.png',
        media: '(prefers-color-scheme: light)',
      },
      {
        url: '/icon-dark-32x32.png',
        media: '(prefers-color-scheme: dark)',
      },
      {
        url: '/icon.svg',
        type: 'image/svg+xml',
      },
    ],
    apple: '/apple-icon.png',
  },
}

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode
}>) {
  return (
    <html lang="en" className="overflow-x-hidden">
      <body className={`font-sans antialiased`}>
        <Providers>{children}</Providers>
        {/* Analytics is asked for, never assumed (SPEC.md 27.7): the bar asks once, the
            click listener and SiteAnalytics do nothing until the visitor accepts. All three
            render nothing on the server, so the cached HTML is the same for everyone. */}
        <ConsentBar />
        <TrackClicks />
        {/* Solvr's own page count, confirmed by the browser (SPEC.md 27.6): no cookie, no
            storage, no identifier, so it needs no consent and renders nothing. */}
        <PageViewBeacon />
        <WebVitalsBeacon />
      </body>
      <SiteAnalytics gaId={GA_MEASUREMENT_ID} />
    </html>
  )
}
