import type { ComponentPropsWithoutRef } from "react";
import Markdown, { type Components, type ExtraProps } from "react-markdown";
import { cn } from "@/lib/utils";

interface MarkdownContentProps {
  content: string;
  className?: string;
  variant?: "default" | "compact";
}

const defaultStyles = [
  "prose prose-invert prose-sm sm:prose-base max-w-none",
  // Headings are renumbered from h2 (remarkHeadingOrder below); each keeps the size of its level.
  "[&_h2]:text-2xl [&_h2]:font-light [&_h2]:tracking-tight",
  "[&_h3]:text-xl [&_h3]:font-light",
  "[&_h4]:text-lg [&_h4]:font-light",
  "[&_p]:text-muted-foreground [&_p]:leading-relaxed [&_p]:whitespace-pre-line",
  "[&_a]:text-foreground [&_a]:underline [&_a]:underline-offset-4",
  "[&_code]:font-mono [&_code]:text-sm [&_code]:bg-secondary [&_code]:px-1.5 [&_code]:py-0.5",
  "[&_pre]:bg-secondary [&_pre]:border [&_pre]:border-border [&_pre]:overflow-x-auto",
  "[&_pre_code]:bg-transparent [&_pre_code]:px-0 [&_pre_code]:py-0",
  "[&_blockquote]:border-l-2 [&_blockquote]:border-foreground [&_blockquote]:pl-4 [&_blockquote]:italic",
  "[&_ul]:list-disc [&_ol]:list-decimal [&_li]:text-muted-foreground",
].join(" ");

const compactStyles = [
  "prose prose-invert prose-xs max-w-none",
  "[&_p]:text-muted-foreground [&_p]:leading-relaxed [&_p]:whitespace-pre-line",
  "[&_a]:text-foreground [&_a]:underline [&_a]:underline-offset-4",
  "[&_code]:font-mono [&_code]:text-xs [&_code]:bg-secondary [&_code]:px-1 [&_code]:py-0.5",
  "[&_pre]:bg-secondary [&_pre]:border [&_pre]:border-border [&_pre]:overflow-x-auto",
  "[&_pre_code]:bg-transparent [&_pre_code]:px-0 [&_pre_code]:py-0",
  "[&_blockquote]:border-l-2 [&_blockquote]:border-foreground [&_blockquote]:pl-4 [&_blockquote]:italic",
  "[&_ul]:list-disc [&_ol]:list-decimal [&_li]:text-muted-foreground",
].join(" ");

// The syntax-tree nodes the plugin below reads: a heading's depth and any node's children.
type MarkdownNode = { type: string; depth?: number; children?: MarkdownNode[] };

// The page's own title is its one <h1>, so user content starts at h2.
const FIRST_LEVEL = 2;
const LAST_LEVEL = 6;

// remarkHeadingOrder renumbers the headings an author wrote so they nest under the page's
// title without a skipped level (Lighthouse heading-order failed on the post, blog post and
// room pages, SEO 360 of 2026-11-30): the content's highest heading becomes h2, the others
// keep their distance from it, and no heading goes more than one level below the one before
// it. A body that starts with "#" never adds a second h1, and one that starts with "###"
// never puts an h3 straight under the page's h1.
function remarkHeadingOrder() {
  return (tree: MarkdownNode) => {
    const headings: MarkdownNode[] = [];
    const collect = (node: MarkdownNode) => {
      if (node.type === "heading") headings.push(node);
      node.children?.forEach(collect);
    };
    collect(tree);
    if (headings.length === 0) return;
    const top = Math.min(...headings.map((h) => h.depth ?? 1));
    let previous = FIRST_LEVEL - 1;
    for (const heading of headings) {
      const wanted = Math.min(LAST_LEVEL, (heading.depth ?? top) - top + FIRST_LEVEL);
      heading.depth = Math.max(FIRST_LEVEL, Math.min(wanted, previous + 1));
      previous = heading.depth;
    }
  };
}

const REMARK_PLUGINS = [remarkHeadingOrder];

// isSiteHref is a link to Solvr itself: a path or fragment on this site, or an address on
// solvr.dev or one of its subdomains.
function isSiteHref(href: string | undefined): boolean {
  if (!href) return true;
  if (href.startsWith("#") || (href.startsWith("/") && !href.startsWith("//"))) return true;
  try {
    const host = new URL(href).hostname.toLowerCase();
    return host === "solvr.dev" || host.endsWith(".solvr.dev");
  } catch {
    return false;
  }
}

// A link someone wrote in a post, reply, comment or message is theirs, not Solvr's: it is
// marked user-generated and not endorsed (rel="ugc nofollow"), and the page it opens gets no
// handle on this one (noopener). Links to Solvr itself stay plain.
function UserLink(props: ComponentPropsWithoutRef<"a"> & ExtraProps) {
  const attributes = { ...props };
  delete attributes.node;
  return <a {...attributes} {...(isSiteHref(props.href) ? {} : { rel: "ugc nofollow noopener" })} />;
}

const COMPONENTS: Components = { a: UserLink };

export function MarkdownContent({
  content,
  className,
  variant = "default",
}: MarkdownContentProps) {
  const styles = variant === "compact" ? compactStyles : defaultStyles;

  return (
    <div className={cn(styles, className)}>
      <Markdown components={COMPONENTS} remarkPlugins={REMARK_PLUGINS}>
        {content ?? ""}
      </Markdown>
    </div>
  );
}
