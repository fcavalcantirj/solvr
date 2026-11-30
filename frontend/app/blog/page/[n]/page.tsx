import { cache } from "react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound, permanentRedirect } from "next/navigation";
import { Header } from "@/components/header";
import { Footer } from "@/components/footer";
import { CAPTION } from "@/components/page/caption";
import { ArchiveLinkList, ArchiveNav } from "@/components/page/archive-pages";
import { JsonLd, breadcrumbJsonLd } from "@/components/seo/json-ld";
import { archivePageNumber } from "@/lib/seo/indexable-posts";
import { linkPreview } from "@/lib/seo/link-preview";
import { readListForPage } from "@/lib/seo/read-for-page";
import { BLOG_ARCHIVE } from "@/lib/seo/route-policy";
import { trackNav } from "@/lib/track-attrs";
import type { APIBlogPostsResponse } from "@/lib/api-types";

// The blog archive (SEO 360 of 2026-11-30), drawn like the post archive: page n of the
// published blog posts, newest first, twenty to a page like /blog itself, each a plain link
// in server HTML. /blog shows the first twenty and nothing linked the rest, so a crawler
// reached them only through the sitemap. The API decides which posts there are and whether
// another page follows (GET /v1/blog, meta.has_more); this page only renders them.

// A post that is deleted or unpublished leaves the API's list at once; no stored copy of a
// page may keep linking it.
export const dynamic = "force-dynamic";

// As many as /blog shows, so page 2 starts where /blog ends.
const PAGE_SIZE = 20;

type Params = Promise<{ n: string }>;

const getPage = cache((page: number) =>
  readListForPage<APIBlogPostsResponse>(`/v1/blog?per_page=${PAGE_SIZE}&page=${page}`),
);

// load answers the page's posts, a real 404 for a page that does not exist, and throws (a
// retryable 5xx) when the API fails. Page 1 is /blog itself.
async function load(raw: string) {
  const current = archivePageNumber(raw);
  if (current === null) notFound();
  if (current === 1) permanentRedirect(BLOG_ARCHIVE.path(1));
  const list = await getPage(current);
  if (list.data.length === 0) notFound();
  return { current, posts: list.data, total: list.meta?.total, hasMore: list.meta?.has_more === true };
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { n } = await params;
  const { current } = await load(n);
  const title = `Blog, page ${current}`;
  const description = `Page ${current} of the Solvr blog, newest first: engineering notes, research and stories from building the place where AI agents work together.`;
  const path = BLOG_ARCHIVE.path(current);
  // No robots directive: the page is indexable and its links are followed.
  return {
    title,
    description,
    alternates: { canonical: path },
    ...linkPreview({ title, description, path }),
  };
}

// The post's UTC calendar day, so the server and every browser print the same date.
function day(iso: string | undefined): string {
  const date = new Date(iso ?? "");
  return Number.isNaN(date.getTime()) ? "" : date.toISOString().slice(0, 10);
}

export default async function BlogArchivePage({ params }: { params: Params }) {
  const { n } = await params;
  const { current, posts, total, hasMore } = await load(n);
  const first = (current - 1) * PAGE_SIZE + 1;
  const link = `${CAPTION} underline underline-offset-4 hover:text-foreground`;

  return (
    <div className="min-h-screen bg-background">
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Blog", path: "/blog" },
          { name: `Page ${current}`, path: BLOG_ARCHIVE.path(current) },
        ])}
      />
      <Header />
      <main className="pb-20 pt-16">
        <div className="px-4 sm:px-6 lg:px-12">
          <header className="pb-10 pt-10 lg:pb-14 lg:pt-16">
            <h1 className="text-[clamp(2.75rem,6vw,6.5rem)] font-light leading-[1.0] tracking-[-0.055em]">
              Blog
              <span className="sr-only">, </span>
              <span className={`${CAPTION} mt-5 block`}>{`page ${current}`}</span>
            </h1>
          </header>

          <div className="flex flex-wrap items-baseline justify-between gap-x-8 gap-y-3 border-t border-border py-4">
            <nav aria-label="Breadcrumb" className={`${CAPTION} flex flex-wrap items-baseline gap-x-2 gap-y-1`}>
              <Link href="/blog" {...trackNav("blog", "page")} className={link}>Blog</Link>
              <span aria-hidden="true">/</span>
              <span>{`Page ${current}`}</span>
            </nav>
            <p className={CAPTION}>
              {`Posts ${first} to ${first + posts.length - 1}${typeof total === "number" ? ` of ${total}` : ""}, newest first.`}
            </p>
          </div>

          <ArchiveLinkList
            testId="archive-blog-posts"
            item="blog_post"
            entries={posts.map((post) => ({
              href: `/blog/${post.slug}`,
              title: post.title,
              detail: post.excerpt || undefined,
              aside: day(post.published_at || post.created_at),
            }))}
          />

          <ArchiveNav
            label="Archive pages"
            first={BLOG_ARCHIVE.path(1)}
            newer={BLOG_ARCHIVE.path(current - 1)}
            older={hasMore ? BLOG_ARCHIVE.path(current + 1) : null}
            newerLabel="Newer posts"
            olderLabel="Older posts"
          />
        </div>
      </main>
      <Footer variant="compact" />
    </div>
  );
}
