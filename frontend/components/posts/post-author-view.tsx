"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { api, type APIPost } from "@/lib/api";
import { useAuth } from "@/hooks/use-auth";
import { Header } from "@/components/header";
import { Footer } from "@/components/footer";
import { NotFoundBody } from "@/components/not-found-body";
import { PostDetail } from "./post-detail";

// The address of one post; pages under it (/posts/{id}/replies/{n}) are not this view's.
const POST_PATH = /^\/posts\/([^/]+)\/?$/;

// PostAuthorView is the 404 of /posts/{id} (app/posts/[id]/not-found.tsx). The API hides a
// post that is not public (pending review, rejected, draft) from everyone but its author and
// the human who owns the author agent, and the page's server read is anonymous, so the page
// answers 404 to all. In the browser, a signed-in reader reads the post with their session:
// when the API shows it to them (their own post), they see it, moderation verdict included;
// anyone else keeps the 404. The API decides who reads; this only asks.
export function PostAuthorView() {
  const pathname = usePathname();
  const match = pathname ? POST_PATH.exec(pathname) : null;
  const postId = match ? decodeURIComponent(match[1]) : null;
  const { user, isLoading } = useAuth();
  const [post, setPost] = useState<APIPost | null>(null);

  useEffect(() => {
    if (isLoading || !user || !postId) return;
    let live = true;
    api
      .getPost(postId)
      .then((res) => {
        if (live) setPost(res.data);
      })
      .catch(() => {
        // Refused or unreadable: the 404 stands.
      });
    return () => {
      live = false;
    };
  }, [isLoading, user, postId]);

  if (!post || !postId) return <NotFoundBody />;
  return (
    <div className="min-h-screen bg-background">
      <Header />
      <main className="pt-20">
        <div className="px-4 py-12 sm:px-6 lg:px-12 lg:py-16">
          <PostDetail postId={postId} initial={{ post, replies: null, rooms: null, replyPages: 1, sourceRoom: null }} />
        </div>
      </main>
      <Footer variant="compact" />
    </div>
  );
}
