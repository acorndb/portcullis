/** Display helpers shared by the database-first surfaces. */

const ENGINE_LABELS: Record<string, string> = {
  mysql: "MySQL",
  postgresql: "PostgreSQL",
  tidb: "TiDB",
  oceanbase: "OceanBase",
  polardb: "PolarDB",
};

/** Human-readable engine label; unknown engines fall back to the raw value. */
export function databaseEngineLabel(engine: string): string {
  return ENGINE_LABELS[engine] ?? engine;
}

/** Normalizes the catalog business level for the A/B/C badge. */
export function databaseLevel(value: string | undefined): "A" | "B" | "C" | null {
  return value === "A" || value === "B" || value === "C" ? value : null;
}

/** Storage sizes follow the prototype's MB/GB presentation (binary divisors). */
export function formatStorageSize(bytes: number | null | undefined): string {
  if (bytes === null || bytes === undefined) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(value >= 100 || unit === 0 ? 0 : 1)} ${units[unit] ?? "B"}`;
}
