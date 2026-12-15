import { format } from "sql-formatter";

/** Metadata catalog engines; maps onto the sql-formatter dialects they need. */
export type SqlFormatEngine = "mysql" | "postgresql";

/**
 * Beautifies a SQL draft for the given engine (uppercased keywords, two-space
 * indentation). Throws on unparseable input so callers keep the draft
 * untouched and surface the failure instead of silently mangling it.
 */
export function formatSql(sql: string, engine: SqlFormatEngine): string {
  return format(sql, { language: engine, keywordCase: "upper" });
}
