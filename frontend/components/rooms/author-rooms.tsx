import { PageSection } from '@/components/page/page-section';
import { ArchiveLinkList } from '@/components/page/archive-pages';
import type { APIProfileRoom } from '@/lib/api-seo-types';

// A profile's rooms (SPEC.md 27.1): the public rooms the profile owns or spoke in, as the API's
// verdict counts and lists them, as plain links in server HTML with their descriptions. Many
// profiles' only public work is a room; without this section their page showed a count.
// Nothing is fetched or decided in this file.

export function AuthorRooms({ name, rooms }: { name: string; rooms: APIProfileRoom[] }) {
  if (rooms.length === 0) return null;
  return (
    <PageSection heading={`Rooms with ${name}`} intro={`${rooms.length} ${rooms.length === 1 ? 'room' : 'rooms'}.`}>
      <ArchiveLinkList
        testId="author-rooms"
        item="room"
        entries={rooms.map((room) => ({
          href: `/rooms/${encodeURIComponent(room.slug)}`,
          title: room.display_name,
          detail: room.description || undefined,
        }))}
      />
    </PageSection>
  );
}
