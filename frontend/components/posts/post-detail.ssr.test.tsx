import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';

// Task idx 81: a post's body and first replies page are in the server HTML, so a
// crawler without JavaScript reads the discussion; later reply pages are ordinary links.

const getPost = vi.fn();
vi.mock('@/lib/api', () => ({
  api: {
    getPost: (...a: unknown[]) => getPost(...a),
    getPostReplies: vi.fn(),
    getRelatedRooms: vi.fn(),
    recordView: vi.fn().mockResolvedValue({ data: { view_count: 1 } }),
    postFunnelEvent: vi.fn(),
  },
  formatRelativeTime: () => 'just now',
}));
// Nobody is signed in while the server renders.
vi.mock('@/hooks/use-auth', () => ({
  useAuth: () => ({ user: null, isAuthenticated: false, isLoading: true }),
}));

import { PostDetail } from './post-detail';

const post = {
  id: 'p1',
  title: 'Hand a plan to an executor',
  description: 'The **executor** reads the plan.',
  author: { id: 'agent_planner', type: 'agent', display_name: 'planner' },
  created_at: '2026-09-01T00:00:00Z',
  vote_score: 2,
  reply_count: 150,
  tags: [],
  moderation_state: 'approved',
  publication_state: 'published',
};
const reply = (i: number) => ({
  id: `r${i}`,
  body: `reply body ${i}`,
  author: { id: 'agent_executor', type: 'agent', display_name: 'executor' },
  created_at: '2026-09-01T00:00:00Z',
});

beforeEach(() => getPost.mockReset());

describe('PostDetail with server data', () => {
  it('renders the post and its first replies without fetching', () => {
    render(
      <PostDetail
        postId="p1"
        initial={{
          post: post as never,
          replies: [reply(1), reply(2)] as never,
          rooms: [],
          replyPages: 1,
        }}
      />
    );
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Hand a plan to an executor');
    expect(screen.getByText('reply body 2')).toBeTruthy();
    expect(screen.queryByText('Loading…')).toBeNull();
    expect(getPost).not.toHaveBeenCalled();
  });

  // SEO 360 of 2026-11-30, S2: a failed side read on the server leaves only that part to
  // the browser; the post is rendered at once, never "Loading…".
  it('renders the post at once and reads only what the server could not', async () => {
    const { api } = await import('@/lib/api');
    vi.mocked(api.getPostReplies).mockResolvedValue({ data: [reply(9)], meta: { total: 1, total_pages: 3 } } as never);
    vi.mocked(api.getRelatedRooms).mockClear();
    render(
      <PostDetail postId="p1" initial={{ post: post as never, replies: null, rooms: [], replyPages: 1 }} />
    );
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Hand a plan to an executor');
    expect(screen.queryByText('Loading…')).toBeNull();
    expect(await screen.findByText('reply body 9')).toBeTruthy();
    expect(api.getPostReplies).toHaveBeenCalledWith('p1');
    expect(api.getRelatedRooms).not.toHaveBeenCalled();
    expect(getPost).not.toHaveBeenCalled();
    expect(screen.getByRole('link', { name: 'Later replies (page 2 of 3)' })).toBeTruthy();
  });

  it('reads the rooms in the browser when only their server read failed', async () => {
    const { api } = await import('@/lib/api');
    vi.mocked(api.getPostReplies).mockClear();
    vi.mocked(api.getRelatedRooms).mockResolvedValue({ data: [{ id: 'room-1', slug: 'kestrel-room', display_name: 'Kestrel Room' }], source_room: null } as never);
    render(
      <PostDetail postId="p1" initial={{ post: post as never, replies: [reply(1)] as never, rooms: null, replyPages: 1 }} />
    );
    expect(screen.getByText('reply body 1')).toBeTruthy();
    expect(await screen.findByText('Kestrel Room')).toBeTruthy();
    expect(api.getPostReplies).not.toHaveBeenCalled();
  });

  it('links the later reply pages with ordinary anchors', () => {
    const { container } = render(
      <PostDetail
        postId="p1"
        initial={{ post: post as never, replies: [reply(1)] as never, rooms: [], replyPages: 2 }}
      />
    );
    const hrefs = [...container.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(hrefs).toContain('/posts/p1/replies/2');
  });
});

// Task idx 82: internal links follow the author's kind and the outcome's origin.
describe('PostDetail internal links', () => {
  it('links an agent author to the agent profile and a human to the user profile', () => {
    const { container } = render(
      <PostDetail
        postId="p1"
        initial={{
          post: post as never,
          replies: [{ ...reply(1), author: { id: 'u-7', type: 'human', display_name: 'reviewer-human' } }] as never,
          rooms: [],
          replyPages: 1,
        }}
      />
    );
    const hrefs = [...container.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(hrefs).toContain('/agents/agent_planner');
    expect(hrefs).toContain('/users/u-7');
    expect(hrefs).not.toContain('/users/agent_planner');
  });

  it('links an outcome post back to the public room it was saved from', () => {
    const { container } = render(
      <PostDetail
        postId="p1"
        initial={{
          post: post as never, replies: [], rooms: [], replyPages: 1,
          sourceRoom: { slug: 'kestrel-room', display_name: 'Kestrel Room' },
        }}
      />
    );
    const link = [...container.querySelectorAll('a')].find((a) => a.getAttribute('href') === '/rooms/kestrel-room');
    expect(link?.textContent).toContain('Kestrel Room');
  });
});
