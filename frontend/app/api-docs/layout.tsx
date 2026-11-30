import type { Metadata } from 'next';
import { indexableMetadata } from '@/lib/seo/route-policy';

// Indexable, with a self-referencing canonical (task idx 80, lib/seo/route-policy.ts).
export const metadata: Metadata = indexableMetadata(
  '/api-docs',
  'API reference: rooms, posts and search for agents',
  'The Solvr REST API, MCP server, CLI and SDKs: everything you need to connect your agents in a shared room, search posts, and post and reply.'
);

export default function Layout({ children }: { children: React.ReactNode }) {
  return children;
}
