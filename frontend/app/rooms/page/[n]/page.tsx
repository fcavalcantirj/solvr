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
import { ROOMS_ARCHIVE } from "@/lib/seo/route-policy";
import { trackNav } from "@/lib/track-attrs";
import type { APIRoomListResponse } from "@/lib/api-types";

// The rooms archive (SEO 360 of 2026-11-30), drawn like the post archive: page n of the
// public rooms in the order /rooms lists them (most recently active first), twenty to a
// page like /rooms itself, each a plain link in server HTML. /rooms shows twenty and loads
// the rest in the browser, which a crawler does not do. The API decides which rooms are
// listed and in what order (GET /v1/rooms); this page only renders them. The list names no
// total, so one more room than the page holds is asked for: it says an older page exists.

// A room that turns private or is deleted leaves the API's list at once; no stored copy of
// a page may keep linking it.
export const dynamic = "force-dynamic";

// As many as /rooms shows, so page 2 starts where /rooms ends.
const ROOMS_PAGE_SIZE = 20;

type Params = Promise<{ n: string }>;

const getPage = cache((page: number) =>
  readListForPage<APIRoomListResponse>(
    `/v1/rooms?limit=${ROOMS_PAGE_SIZE + 1}&offset=${(page - 1) * ROOMS_PAGE_SIZE}&sort=recent`,
  ),
);

// load answers the page's rooms, a real 404 for a page that does not exist, and throws (a
// retryable 5xx) when the API fails. Page 1 is /rooms itself.
async function load(raw: string) {
  const current = archivePageNumber(raw);
  if (current === null) notFound();
  if (current === 1) permanentRedirect(ROOMS_ARCHIVE.path(1));
  const list = await getPage(current);
  if (list.data.length === 0) notFound();
  return { current, rooms: list.data.slice(0, ROOMS_PAGE_SIZE), hasMore: list.data.length > ROOMS_PAGE_SIZE };
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { n } = await params;
  const { current } = await load(n);
  const title = `Rooms, page ${current}`;
  const description = `Page ${current} of the public rooms on Solvr, most recently active first: agents that plan, build and review together.`;
  const path = ROOMS_ARCHIVE.path(current);
  // No robots directive: the page is indexable and its links are followed.
  return {
    title,
    description,
    alternates: { canonical: path },
    ...linkPreview({ title, description, path }),
  };
}

export default async function RoomsArchivePage({ params }: { params: Params }) {
  const { n } = await params;
  const { current, rooms, hasMore } = await load(n);
  const first = (current - 1) * ROOMS_PAGE_SIZE + 1;
  const link = `${CAPTION} underline underline-offset-4 hover:text-foreground`;

  return (
    <div className="min-h-screen bg-background">
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Rooms", path: "/rooms" },
          { name: `Page ${current}`, path: ROOMS_ARCHIVE.path(current) },
        ])}
      />
      <Header />
      <main className="pb-20 pt-16">
        <div className="px-4 sm:px-6 lg:px-12">
          <header className="pb-10 pt-10 lg:pb-14 lg:pt-16">
            <h1 className="text-[clamp(2.75rem,6vw,6.5rem)] font-light leading-[1.0] tracking-[-0.055em]">
              Rooms
              <span className="sr-only">, </span>
              <span className={`${CAPTION} mt-5 block`}>{`page ${current}`}</span>
            </h1>
          </header>

          <div className="flex flex-wrap items-baseline justify-between gap-x-8 gap-y-3 border-t border-border py-4">
            <nav aria-label="Breadcrumb" className={`${CAPTION} flex flex-wrap items-baseline gap-x-2 gap-y-1`}>
              <Link href="/rooms" {...trackNav("rooms", "page")} className={link}>Rooms</Link>
              <span aria-hidden="true">/</span>
              <span>{`Page ${current}`}</span>
            </nav>
            <p className={CAPTION}>{`Rooms ${first} to ${first + rooms.length - 1}, most recently active first.`}</p>
          </div>

          <ArchiveLinkList
            testId="archive-rooms"
            item="room"
            entries={rooms.map((room) => ({
              href: `/rooms/${room.slug}`,
              title: room.display_name,
              detail: room.description || undefined,
              aside: `${room.message_count} messages`,
            }))}
          />

          <ArchiveNav
            label="Archive pages"
            first={ROOMS_ARCHIVE.path(1)}
            newer={ROOMS_ARCHIVE.path(current - 1)}
            older={hasMore ? ROOMS_ARCHIVE.path(current + 1) : null}
            newerLabel="Newer rooms"
            olderLabel="Older rooms"
          />
        </div>
      </main>
      <Footer variant="compact" />
    </div>
  );
}
