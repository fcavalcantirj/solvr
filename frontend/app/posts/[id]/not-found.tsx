import { PostAuthorView } from '@/components/posts/post-author-view';

// The 404 of a post the API does not show to an anonymous reader: absent, deleted, family-only,
// or not public (pending review, rejected, draft). It answers 404 to all; in the browser, the
// signed-in author of a post that is not public sees it here (components/posts/post-author-view.tsx).
export default function PostNotFound() {
  return <PostAuthorView />;
}
