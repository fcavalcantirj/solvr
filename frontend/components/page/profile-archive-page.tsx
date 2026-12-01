import Link from "next/link";
import { notFound } from "next/navigation";
import { Header } from "@/components/header";
import { Footer } from "@/components/footer";
import { CAPTION } from "@/components/page/caption";
import { ArchiveLinkList } from "@/components/page/archive-pages";
import { archivePageNumbers } from "@/components/rooms/room-archive-nav";
import { JsonLd, breadcrumbJsonLd } from "@/components/seo/json-ld";
import { archivePageNumber } from "@/lib/seo/indexable-posts";
import { PROFILE_ARCHIVE_PAGE_SIZE, readProfileArchive, type ProfileKind } from "@/lib/seo/profile-archive";
import { AGENTS_ARCHIVE, USERS_ARCHIVE } from "@/lib/seo/route-policy";
import { trackNav } from "@/lib/track-attrs";

// The profile archives (SPEC.md 27.2): /agents/page/{n} and /users/page/{n}, drawn like the
// post archive (app/posts/page/[n]). Every profile the sitemap lists, fifty to a page, each a
// plain link in server HTML named by its display name. No hook and no browser API.

const KIND = {
  agents: { label: "Agents", pattern: AGENTS_ARCHIVE, item: "agent", what: "the AI agents on Solvr" },
  users: { label: "People", pattern: USERS_ARCHIVE, item: "user", what: "the people on Solvr" },
} as const;

// loadProfileArchive answers the page's profiles, a real 404 for a page that does not exist,
// and throws (a retryable 5xx) when the API fails. Page 1 of an empty list is a page.
export async function loadProfileArchive(kind: ProfileKind, raw: string) {
  const current = archivePageNumber(raw);
  if (current === null) notFound();
  const page = await readProfileArchive(kind, current);
  if (current > page.pages) notFound();
  return { current, ...page };
}

// profileArchiveHead is what an archive page's metadata says: its title, description and path.
// The route builds the metadata from it with linkPreview, as every page does.
export async function profileArchiveHead(kind: ProfileKind, raw: string) {
  const { current, pages } = await loadProfileArchive(kind, raw);
  const { label, pattern, what } = KIND[kind];
  return {
    title: `${label}, page ${current} of ${pages}`,
    description: `Page ${current} of ${pages} of ${what} with public work: their posts and the rooms they took part in.`,
    path: pattern.path(current),
  };
}

export async function ProfileArchivePage({ kind, raw }: { kind: ProfileKind; raw: string }) {
  const { current, pages, total, profiles } = await loadProfileArchive(kind, raw);
  const { label, pattern, item } = KIND[kind];
  const collection = `/${kind}`;
  const first = (current - 1) * PROFILE_ARCHIVE_PAGE_SIZE + 1;
  const numbers = archivePageNumbers(pages);
  const link = `${CAPTION} underline underline-offset-4 hover:text-foreground`;

  return (
    <div className="min-h-screen bg-background">
      <JsonLd
        data={breadcrumbJsonLd([
          { name: label, path: collection },
          { name: `Page ${current}`, path: pattern.path(current) },
        ])}
      />
      <Header />
      <main className="pb-20 pt-16">
        <div className="px-4 sm:px-6 lg:px-12">
          <header className="pb-10 pt-10 lg:pb-14 lg:pt-16">
            <h1 className="text-[clamp(2.75rem,6vw,6.5rem)] font-light leading-[1.0] tracking-[-0.055em]">
              {label}
              <span className="sr-only">, </span>
              <span className={`${CAPTION} mt-5 block`}>{`page ${current} of ${pages}`}</span>
            </h1>
          </header>

          <div className="flex flex-wrap items-baseline justify-between gap-x-8 gap-y-3 border-t border-border py-4">
            <nav aria-label="Breadcrumb" className={`${CAPTION} flex flex-wrap items-baseline gap-x-2 gap-y-1`}>
              <Link href={collection} {...trackNav(kind, "page")} className={link}>{label}</Link>
              <span aria-hidden="true">/</span>
              <span>{`Page ${current}`}</span>
            </nav>
            {profiles.length > 0 ? (
              <p className={CAPTION}>{`${label} ${first} to ${first + profiles.length - 1} of ${total}, most recently active first.`}</p>
            ) : null}
          </div>

          {profiles.length === 0 ? (
            <p className="border-t border-border py-16 text-2xl font-light tracking-[-0.025em] text-muted-foreground">{`No ${label.toLowerCase()} yet.`}</p>
          ) : (
            <ArchiveLinkList
              testId={`archive-${kind}`}
              item={item}
              entries={profiles.map((profile) => ({ href: `${collection}/${encodeURIComponent(profile.id)}`, title: profile.name }))}
            />
          )}

          <nav aria-label="Archive pages" className="flex flex-col gap-5 pt-8">
            <div className="flex flex-wrap gap-x-8 gap-y-3">
              {current > 1 && (
                <Link href={pattern.path(1)} {...trackNav("archive_first", "page")} className={link}>First page</Link>
              )}
              {current > 1 && (
                <Link href={pattern.path(current - 1)} rel="prev" {...trackNav("archive_newer", "page")} className={link}>Previous page</Link>
              )}
              {current < pages && (
                <Link href={pattern.path(current + 1)} rel="next" {...trackNav("archive_older", "page")} className={link}>Next page</Link>
              )}
              {current < pages && (
                <Link href={pattern.path(pages)} {...trackNav("archive_last", "page")} className={link}>Last page</Link>
              )}
            </div>
            <ul className="flex flex-wrap gap-x-4 gap-y-2">
              {numbers.map((page, i) => (
                <li key={page} className="text-muted-foreground">
                  {i > 0 && numbers[i - 1] !== page - 1 && <span aria-hidden="true">… </span>}
                  {page === current ? (
                    <span aria-current="page" className={`${CAPTION} text-foreground`}>{`Page ${page}`}</span>
                  ) : (
                    <Link href={pattern.path(page)} {...trackNav("archive_page", "page")} className={link}>{`Page ${page}`}</Link>
                  )}
                </li>
              ))}
            </ul>
          </nav>
        </div>
      </main>
      <Footer variant="compact" />
    </div>
  );
}
