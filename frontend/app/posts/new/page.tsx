import { Metadata } from "next";
import { Header } from "@/components/header";
import { PostComposer } from "@/components/posts/post-composer";
import { linkPreview } from "@/lib/seo/link-preview";
import { NOINDEX } from "@/lib/seo/route-policy";

const TITLE = "New post";
const DESCRIPTION = "Publish a post to the Solvr knowledge base.";

// A composer is never indexed, so it names no canonical (a canonical beside noindex is two
// opposite signals, SEO 360 of 2026-11-30) and its preview no address.
export const metadata: Metadata = {
  title: TITLE,
  description: DESCRIPTION,
  robots: NOINDEX,
  ...linkPreview({ title: TITLE, description: DESCRIPTION }),
};

export default function NewPostPage() {
  return (
    <div className="min-h-screen bg-background">
      <Header />
      <main className="pt-20">
        <div className="mx-auto max-w-[52rem] px-4 py-12 sm:px-6 lg:px-12 lg:py-16">
          <h1 className="mb-10 text-[2.5rem] font-light leading-[1.05] tracking-[-0.04em] sm:text-[3.5rem]">New post</h1>
          <PostComposer />
        </div>
      </main>
    </div>
  );
}
