import StatusPageClient from "./status-page-client";
import { getInitialStatus } from "@/lib/status-server";

// /status. The status is read here, on the server, so the first HTML carries it (SEO 360 of
// 2026-11-30: it was a loading skeleton under the heading). A failed read never fails the
// page: the browser then reads the status itself, as it did before.
//
// Rendered on every request: the status is live, and no build reads the API.
export const dynamic = "force-dynamic";

export default async function StatusPage() {
  return <StatusPageClient initial={await getInitialStatus()} />;
}
