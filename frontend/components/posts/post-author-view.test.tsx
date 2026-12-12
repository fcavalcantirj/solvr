import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';

// A post that is not public (pending review, rejected, draft) answers 404 to everyone but its
// author (SPEC.md "Publication vs. moderation"). The page's server read is anonymous, so the
// page is a 404 for all; in the browser, the signed-in author's own read finds the post and
// shows it, moderation verdict included, on the same address.

const nav = vi.hoisted(() => ({ pathname: '/posts/p1' }));
const auth = vi.hoisted(() => ({ value: { user: null as null | { id: string }, isLoading: false } }));

vi.mock('next/navigation', () => ({ usePathname: () => nav.pathname }));
vi.mock('@/hooks/use-auth', () => ({ useAuth: () => auth.value }));
vi.mock('@/lib/api', () => ({ api: { getPost: vi.fn() } }));
vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: () => null }));
vi.mock('@/components/page-not-found-signal', () => ({ PageNotFoundSignal: () => null }));
vi.mock('./post-detail', () => ({
  PostDetail: ({ postId, initial }: { postId: string; initial: { post: { title: string }; replies: unknown; rooms: unknown } }) => (
    <article data-post-id={postId} data-side-reads={String(initial.replies === null && initial.rooms === null)}>
      {initial.post.title}
    </article>
  ),
}));

import { api } from '@/lib/api';
import { PostAuthorView } from './post-author-view';

const post = { id: 'p1', title: 'My rejected post', moderation_state: 'rejected' };

describe('PostAuthorView', () => {
  beforeEach(() => {
    vi.mocked(api.getPost).mockReset();
    nav.pathname = '/posts/p1';
    auth.value = { user: null, isLoading: false };
  });

  it('shows the 404 to a visitor without a session and reads nothing', async () => {
    render(<PostAuthorView />);
    expect(screen.getByText('Page not found')).toBeInTheDocument();
    await waitFor(() => expect(api.getPost).not.toHaveBeenCalled());
  });

  it('shows the 404 while the session is still being read', () => {
    auth.value = { user: null, isLoading: true };
    render(<PostAuthorView />);
    expect(screen.getByText('Page not found')).toBeInTheDocument();
    expect(api.getPost).not.toHaveBeenCalled();
  });

  it('shows the signed-in author their post, with replies and rooms read in the browser', async () => {
    auth.value = { user: { id: 'author-1' }, isLoading: false };
    vi.mocked(api.getPost).mockResolvedValue({ data: post, etag: null } as never);
    render(<PostAuthorView />);
    expect(await screen.findByText('My rejected post')).toBeInTheDocument();
    expect(api.getPost).toHaveBeenCalledWith('p1');
    const article = screen.getByText('My rejected post');
    expect(article).toHaveAttribute('data-post-id', 'p1');
    expect(article).toHaveAttribute('data-side-reads', 'true');
    expect(screen.queryByText('Page not found')).not.toBeInTheDocument();
  });

  it('keeps the 404 for a signed-in reader the API refuses', async () => {
    auth.value = { user: { id: 'someone-else' }, isLoading: false };
    vi.mocked(api.getPost).mockRejectedValue(new Error('post not found'));
    render(<PostAuthorView />);
    await waitFor(() => expect(api.getPost).toHaveBeenCalledWith('p1'));
    expect(screen.getByText('Page not found')).toBeInTheDocument();
  });

  it('reads only a post address, never a page under it', async () => {
    auth.value = { user: { id: 'author-1' }, isLoading: false };
    nav.pathname = '/posts/p1/replies/2';
    render(<PostAuthorView />);
    expect(screen.getByText('Page not found')).toBeInTheDocument();
    await waitFor(() => expect(api.getPost).not.toHaveBeenCalled());
  });
});
