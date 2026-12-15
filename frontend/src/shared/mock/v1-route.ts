/**
 * MSW matcher for the /api/v1 surface. v1 handlers are deliberately kept out
 * of the v4 OpenAPI route gate, so `apiRoute()` (which validates against the
 * v4 document) cannot be used for them.
 */
export function v1Route(pathTemplate: string): string {
  if (!pathTemplate.startsWith("/") || pathTemplate.startsWith("/api/")) {
    throw new Error(`v1Route("${pathTemplate}"): pass a path without the /api/v1 prefix`);
  }
  if (pathTemplate.includes("*") || pathTemplate.includes("?")) {
    throw new Error(`v1Route("${pathTemplate}"): wildcards and query strings are forbidden`);
  }
  return `*/api/v1${pathTemplate}`;
}
