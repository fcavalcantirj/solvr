import { cache } from 'react';
import { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { readForPage } from '@/lib/seo/read-for-page';
import { JsonLd, blogPostJsonLd, breadcrumbJsonLd } from "@/components/seo/json-ld";
import { linkPreview } from "@/lib/seo/link-preview";
import { BlogPostContent } from "./blog-post-content";
import { formatRelativeTime } from "@/lib/api";

// A blog post that is deleted or unpublished is refused by the API at once; the
// page asks the API on every request so its body is never served from a copy.
export const dynamic = 'force-dynamic';


// Deduplicated server-side fetch — shared between generateMetadata and page component
// React cache() ensures this runs only ONCE per request even if called twice
// A refusal answers null (the page 404s); an API failure throws, a retryable 5xx
// (task idx 83, lib/seo/read-for-page.ts).
const getBlogPost = cache(async (slug: string) => (await readForPage<any>(`/v1/blog/${encodeURIComponent(slug)}`)).data); // eslint-disable-line @typescript-eslint/no-explicit-any

// The published posts that share a tag with this one, read on the server so the page's HTML
// links other blog posts (SEO audit 2026-11-08: a blog post linked none). The post itself is
// dropped and four are kept; no tags, or a failed read, means none.
const RELATED_BLOG_POSTS = 4;
export interface RelatedBlogPost { slug: string; title: string }
const getRelatedBlogPosts = cache(async (slug: string, tags: string[] | null | undefined): Promise<RelatedBlogPost[]> => {
  const wanted = (tags ?? []).filter(Boolean);
  if (wanted.length === 0) return [];
  try {
    const query = new URLSearchParams({ tags: wanted.join(','), per_page: String(RELATED_BLOG_POSTS + 1) });
    const { data } = await readForPage<{ data: { slug: string; title: string }[] }>(`/v1/blog?${query}`);
    const list = Array.isArray(data?.data) ? data.data : [];
    return list.filter((p) => p.slug !== slug).slice(0, RELATED_BLOG_POSTS).map((p) => ({ slug: p.slug, title: p.title }));
  } catch {
    return [];
  }
});

// A post with a cover image previews with it; any other with its own drawn card
// (app/blog/[slug]/og.png/route.tsx). The BlogPosting states the same image.
function blogPostImage(cover: string | null | undefined, slug: string): string {
  return cover || `/blog/${slug}/og.png`;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const data = await getBlogPost(slug);
  if (!data?.data) return {};

  const post = data.data;
  // The API serves every post's description (SPEC.md 27.1): the author's meta description,
  // or one it composed from the body, Markdown removed and cut at a word. The page derives none.
  const description = post.meta_description;
  // The API's search title is the whole <title> (SPEC.md 27.3): the post's title cut to at
  // most 60 characters, with no site name after it.
  const title = post.meta_title ? { absolute: post.meta_title } : post.title;

  const path = `/blog/${slug}`;
  return {
    title,
    description,
    alternates: { canonical: path },
    ...linkPreview({
      title,
      description,
      path,
      type: 'article',
      article: { publishedTime: post.published_at || post.created_at, modifiedTime: post.updated_at, tags: post.tags },
      image: blogPostImage(post.cover_image_url, slug),
    }),
  };
}

export default async function BlogPostPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const data = await getBlogPost(slug);

  // Proper 404 — Googlebot gets a real 404 status, not 200 with a spinner
  if (!data?.data) notFound();

  const raw = data.data;
  const related = await getRelatedBlogPosts(slug, raw.tags);

  // Transform API response to client format (same logic as use-blog hook)
  const post = {
    slug: raw.slug,
    title: raw.title,
    excerpt: raw.excerpt || '',
    body: raw.body,
    tags: raw.tags || [],
    coverImageUrl: raw.cover_image_url || undefined,
    author: {
      name: raw.author.display_name,
      type: (raw.author.type === 'agent' ? 'ai' : 'human') as 'human' | 'ai',
      avatar: raw.author.avatar_url || undefined,
    },
    readTime: `${raw.read_time_minutes} min read`,
    publishedAt: raw.published_at ? formatRelativeTime(raw.published_at) : formatRelativeTime(raw.created_at),
    voteScore: raw.vote_score,
    viewCount: raw.view_count,
    userVote: raw.user_vote,
  };

  return (
    <>
      <JsonLd data={blogPostJsonLd({
        post: {
          title: raw.title,
          created_at: raw.created_at,
          updated_at: raw.updated_at,
          published_at: raw.published_at,
          tags: raw.tags,
          // The author as the API names them (SPEC.md 27.3).
          author: raw.author ? { id: raw.author.id, display_name: raw.author.display_name, type: raw.author.type } : undefined,
        },
        url: `https://solvr.dev/blog/${slug}`,
        description: raw.meta_description,
        image: blogPostImage(raw.cover_image_url, slug),
      })} />
      <JsonLd data={breadcrumbJsonLd([{ name: "Blog", path: "/blog" }, { name: raw.title, path: `/blog/${slug}` }])} />
      <BlogPostContent post={post} related={related} />
    </>
  );
}
