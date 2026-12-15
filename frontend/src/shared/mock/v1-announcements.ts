import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { fixtureId, nowIsoSeconds as now, pageOf } from "@/shared/mock/kit";
import {
  adminGuard,
  businessError,
  requireSession,
  sanitizeMarkdown,
  sha256Hex,
  successEnvelope,
  versionMismatch,
  world,
} from "@/shared/mock/admin/state";
import type { FixtureAnnouncementRevision } from "@/shared/mock/admin/types";

/**
 * /api/v1 announcements mocks (MySQL-backed surface). Kept OUT of
 * baseHandlers(): the mock-conformance gate asserts every base handler maps to
 * a v4 OpenAPI route, and v1 routes are not in that document. The three boot
 * sites compose baseHandlers() + v1Handlers().
 *
 * v1 revisions carry category/pinned, which the v4 fixture type does not; the
 * side map keeps them without widening the shared fixture.
 */

type V1Revision = FixtureAnnouncementRevision & { category: string; pinned: boolean };

const extras = new Map<number, { category: string; pinned: boolean }>();

function v1Revision(row: FixtureAnnouncementRevision): V1Revision {
  const extra = extras.get(row.id) ?? { category: "release", pinned: false };
  return { ...row, ...extra };
}

function publication() {
  const revisionId = world.announcementPublication.revision_id;
  const revision = revisionId === null ? undefined : world.announcementRevisions.get(revisionId);
  if (revision === undefined) return null;
  return {
    revision: v1Revision(revision),
    published_by_username: world.announcementPublication.published_by ?? "admin",
    published_at: world.announcementPublication.published_at ?? now(),
    version: world.announcementPublication.version,
  };
}

const V1 = "*/api/v1/announcements";

export function v1AnnouncementHandlers(): HttpHandler[] {
  return [
    http.get(`${V1}/current`, () => {
      const guard = requireSession();
      if (guard !== null) return guard;
      return HttpResponse.json(successEnvelope({ announcement: publication() }));
    }),

    http.get(V1, ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const items = [...world.announcementRevisions.values()]
        .sort((a, b) => b.revision_number - a.revision_number)
        .map(v1Revision);
      return HttpResponse.json(
        successEnvelope(
          pageOf(items, url.searchParams.get("limit") === null ? null : Number(url.searchParams.get("limit")), url.searchParams.get("after")),
        ),
      );
    }),

    http.post(V1, async ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const body = (await request.json().catch(() => null)) as {
        title?: string;
        category?: string;
        pinned?: boolean;
        markdown_source?: string;
      } | null;
      if (
        body === null ||
        typeof body.title !== "string" || body.title.trim() === "" || body.title.length > 200 ||
        typeof body.markdown_source !== "string" ||
        body.markdown_source.length < 1 || body.markdown_source.length > 20000 ||
        typeof body.category !== "string" ||
        !["maintenance", "release", "security"].includes(body.category) ||
        typeof body.pinned !== "boolean"
      ) {
        return businessError(1001, "validation failed");
      }
      const revisionNumber =
        Math.max(0, ...[...world.announcementRevisions.values()].map((row) => row.revision_number)) + 1;
      const revision: FixtureAnnouncementRevision = {
        id: fixtureId(),
        revision_number: revisionNumber,
        title: body.title,
        sanitized_html: sanitizeMarkdown(body.markdown_source),
        content_sha256: sha256Hex(body.markdown_source),
        sanitizer_policy_version: "mock-sanitizer-1",
        created_by_username: "admin",
        created_at: now(),
      };
      world.announcementRevisions.set(revision.id, revision);
      extras.set(revision.id, { category: body.category, pinned: body.pinned });
      return HttpResponse.json(successEnvelope({ revision: v1Revision(revision) }));
    }),

    http.put(`${V1}/publication`, async ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const body = (await request.json().catch(() => null)) as {
        announcement_revision_id?: number;
      } | null;
      if (body === null || typeof body.announcement_revision_id !== "number") {
        return businessError(1001, "revision required");
      }
      const revision = world.announcementRevisions.get(body.announcement_revision_id);
      if (revision === undefined) return businessError(1002, "revision not found");
      if (versionMismatch(request, world.announcementPublication.version)) {
        return businessError(1004, "version mismatch");
      }
      world.announcementPublication = {
        revision_id: revision.id,
        version: world.announcementPublication.version + 1,
        published_by: "admin",
        published_at: now(),
      };
      return HttpResponse.json(successEnvelope({ publication: publication() }));
    }),
  ];
}
