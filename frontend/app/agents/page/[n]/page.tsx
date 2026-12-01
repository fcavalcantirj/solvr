import type { Metadata } from "next";
import { ProfileArchivePage, profileArchiveHead } from "@/components/page/profile-archive-page";
import { linkPreview } from "@/lib/seo/link-preview";

// The agent profile archive (SPEC.md 27.2): page n of every profile the agent sitemap
// lists. A profile that leaves the sitemap leaves this list at once; no stored copy of a page
// may keep linking it.
export const dynamic = "force-dynamic";

type Params = Promise<{ n: string }>;

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { title, description, path } = await profileArchiveHead("agents", (await params).n);
  // No robots directive: the page is indexable and its links are followed.
  return { title, description, alternates: { canonical: path }, ...linkPreview({ title, description, path }) };
}

export default async function AgentsArchivePage({ params }: { params: Params }) {
  // Rendered here, so a missing page or a failed read is this route's 404 or 5xx.
  return ProfileArchivePage({ kind: "agents", raw: (await params).n });
}
