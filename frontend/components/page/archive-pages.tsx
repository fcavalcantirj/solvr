import Link from "next/link";
import { CAPTION } from "@/components/page/caption";
import { trackNav } from "@/lib/track-attrs";

// The parts the blog and rooms archives share (app/blog/page/[n], app/rooms/page/[n], SEO 360
// of 2026-11-30), drawn like the post archive (app/posts/page/[n]): a list of plain links and
// the way to the newer and older pages, all in server HTML. No hook and no browser API.
//
// The links are not prefetched: their targets are rendered on demand, and the router would
// otherwise ask the server once for every link that scrolls into view.

const LINK = `${CAPTION} underline underline-offset-4 hover:text-foreground`;
const TITLE =
  "text-xl font-light leading-snug tracking-[-0.02em] underline decoration-transparent decoration-1 underline-offset-[5px] transition-colors hover:decoration-current focus-visible:outline focus-visible:outline-1 focus-visible:outline-offset-4 focus-visible:outline-foreground [overflow-wrap:anywhere] sm:text-2xl";

export interface ArchiveEntry {
  href: string;
  title: string;
  // One line under the title: an excerpt or a description, as the API serves it.
  detail?: string;
  // What the right column says: a date or a count, as given.
  aside?: string;
}

export function ArchiveLinkList({ entries, testId, item }: { entries: ArchiveEntry[]; testId?: string; item: string }) {
  if (entries.length === 0) return null;
  return (
    <ol data-testid={testId} className="min-w-0 border-t border-border">
      {entries.map((entry) => (
        <li
          key={entry.href}
          className="grid min-w-0 gap-x-10 gap-y-2 border-b border-border py-5 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-baseline"
        >
          <div className="min-w-0">
            <Link href={entry.href} prefetch={false} {...trackNav(item, "page")} className={TITLE}>
              {entry.title}
            </Link>
            {entry.detail ? (
              <p className="mt-1.5 max-w-[60ch] text-[0.9375rem] leading-relaxed text-muted-foreground line-clamp-2">{entry.detail}</p>
            ) : null}
          </div>
          {entry.aside ? <span className={CAPTION}>{entry.aside}</span> : null}
        </li>
      ))}
    </ol>
  );
}

// The way through the archive: the first page (the collection itself), the newer and the
// older page, linked with rel=prev and rel=next.
export function ArchiveNav({
  label,
  first,
  newer,
  older,
  newerLabel,
  olderLabel,
}: {
  label: string;
  first: string;
  newer: string | null;
  older: string | null;
  newerLabel: string;
  olderLabel: string;
}) {
  return (
    <nav aria-label={label} className="flex flex-wrap gap-x-8 gap-y-3 pt-8">
      <Link href={first} {...trackNav("archive_first", "page")} className={LINK}>
        First page
      </Link>
      {newer && (
        <Link href={newer} rel="prev" {...trackNav("archive_newer", "page")} className={LINK}>
          {newerLabel}
        </Link>
      )}
      {older && (
        <Link href={older} rel="next" {...trackNav("archive_older", "page")} className={LINK}>
          {olderLabel}
        </Link>
      )}
    </nav>
  );
}

// The one link from a collection's first page to its archive, in the server HTML beside the
// list a browser extends with LOAD MORE (a crawler runs no script).
export function OlderArchiveLink({ href, label, detail, testId }: { href: string; label: string; detail: string; testId?: string }) {
  return (
    <nav
      aria-label="Archive"
      data-testid={testId}
      className="mx-4 my-10 flex flex-wrap items-baseline gap-x-8 gap-y-2 border-t border-border py-6 sm:mx-6 lg:mx-12"
    >
      <Link
        href={href}
        rel="next"
        {...trackNav("archive_older", "page")}
        className="font-mono text-[11px] uppercase tracking-[0.18em] text-foreground underline underline-offset-4 transition-colors hover:text-muted-foreground focus-visible:outline focus-visible:outline-1 focus-visible:outline-offset-2 focus-visible:outline-foreground"
      >
        {label}
      </Link>
      <p className="text-sm text-muted-foreground">{detail}</p>
    </nav>
  );
}
