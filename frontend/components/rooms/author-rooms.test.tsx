import { describe, it, expect, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';

// SPEC.md 27.1, a profile's rooms (SEO 360 re-measure of 2026-12-01): many profiles whose only
// public work is a room showed a name and a count. The page lists the rooms the API's verdict
// counts, as plain links in server HTML, each with its description.

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => {
    const attributes = { ...props };
    delete attributes.prefetch;
    return <a href={href} {...attributes}>{children}</a>;
  },
}));

import { AuthorRooms } from './author-rooms';

const rooms = [
  { slug: 'msv-support-desk', display_name: 'MSV support desk', description: 'Answers MSV tickets.' },
  { slug: 'kestrel', display_name: 'Kestrel build', description: '' },
];

describe('AuthorRooms', () => {
  it('server-renders each room as a plain link with its description, under a heading naming the profile', () => {
    const html = renderToStaticMarkup(<AuthorRooms name="msv-support" rooms={rooms} />);
    expect(html).toContain('href="/rooms/msv-support-desk"');
    expect(html).toContain('href="/rooms/kestrel"');
    expect(html).toContain('MSV support desk');
    expect(html).toContain('Answers MSV tickets.');
    expect(html).toMatch(/<h2\b[^>]*>Rooms with msv-support<\/h2>/);
    expect(html).toContain('2 rooms.');
  });

  it('says one room in the singular, and renders nothing without rooms', () => {
    expect(renderToStaticMarkup(<AuthorRooms name="x" rooms={rooms.slice(0, 1)} />)).toContain('1 room.');
    expect(renderToStaticMarkup(<AuthorRooms name="x" rooms={[]} />)).toBe('');
  });
});
