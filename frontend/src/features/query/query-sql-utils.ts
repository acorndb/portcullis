/**
 * Client-side helpers for running a semicolon-delimited SELECT batch: split
 * statements without breaking literals/comments, extract the primary target
 * table for result tab labels, and build unique labels per table.
 */

export interface QueryStatementTarget {
  schema: string | null;
  table: string | null;
}

/** Splits a SQL batch on top-level semicolons outside strings, identifiers and comments. */
export function splitSqlStatements(sql: string): string[] {
  const statements: string[] = [];
  const pushIfMeaningful = (raw: string) => {
    const stripped = raw
      .replace(/--[^\n]*/g, "")
      .replace(/#[^\n]*/g, "")
      .replace(/\/\*[\s\S]*?\*\//g, "")
      .trim();
    if (stripped !== "") statements.push(raw.trim());
  };

  let start = 0;
  let i = 0;
  const len = sql.length;
  while (i < len) {
    const ch = sql[i];
    const next = sql[i + 1];
    if (ch === "-" && next === "-") {
      i += 2;
      while (i < len && sql[i] !== "\n") i += 1;
      continue;
    }
    if (ch === "#") {
      i += 1;
      while (i < len && sql[i] !== "\n") i += 1;
      continue;
    }
    if (ch === "/" && next === "*") {
      i += 2;
      while (i < len && !(sql[i] === "*" && sql[i + 1] === "/")) i += 1;
      i += 2;
      continue;
    }
    if (ch === "'" || ch === '"' || ch === "`") {
      const quote = ch;
      i += 1;
      while (i < len) {
        if (sql[i] === "\\" && quote !== "`") {
          i += 2;
          continue;
        }
        if (sql[i] === quote) {
          if (sql[i + 1] === quote) {
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        i += 1;
      }
      continue;
    }
    if (ch === "$") {
      const dollarTag = /^(?:\$\$|\$[A-Za-z_][A-Za-z0-9_]*\$)/.exec(sql.slice(i));
      if (dollarTag !== null) {
        const tag = dollarTag[0];
        const close = sql.indexOf(tag, i + tag.length);
        i = close === -1 ? len : close + tag.length;
        continue;
      }
    }
    if (ch === ";") {
      pushIfMeaningful(sql.slice(start, i));
      start = i + 1;
    }
    i += 1;
  }
  pushIfMeaningful(sql.slice(start));
  return statements;
}

interface SqlToken {
  kind: "word" | "quoted" | "symbol";
  value: string;
  depth: number;
}

function tokenizeSqlForTarget(sql: string): SqlToken[] {
  const tokens: SqlToken[] = [];
  let i = 0;
  let depth = 0;
  const len = sql.length;
  while (i < len) {
    const ch = sql[i];
    const next = sql[i + 1];
    if (ch === undefined || /\s/.test(ch)) {
      i += 1;
      continue;
    }
    if ((ch === "-" && next === "-") || ch === "#") {
      i += ch === "#" ? 1 : 2;
      while (i < len && sql[i] !== "\n") i += 1;
      continue;
    }
    if (ch === "/" && next === "*") {
      i += 2;
      while (i < len && !(sql[i] === "*" && sql[i + 1] === "/")) i += 1;
      i += 2;
      continue;
    }
    if (ch === "'") {
      i += 1;
      while (i < len) {
        if (sql[i] === "\\") {
          i += 2;
          continue;
        }
        if (sql[i] === "'") {
          if (sql[i + 1] === "'") {
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        i += 1;
      }
      continue;
    }
    if (ch === "`" || ch === '"') {
      const quote = ch;
      i += 1;
      let ident = "";
      while (i < len) {
        if (sql[i] === quote) {
          if (sql[i + 1] === quote) {
            ident += quote;
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        ident += sql[i] ?? "";
        i += 1;
      }
      if (ident !== "") tokens.push({ kind: "quoted", value: ident, depth });
      continue;
    }
    if (ch === "(") {
      tokens.push({ kind: "symbol", value: "(", depth });
      depth += 1;
      i += 1;
      continue;
    }
    if (ch === ")") {
      depth = Math.max(0, depth - 1);
      tokens.push({ kind: "symbol", value: ")", depth });
      i += 1;
      continue;
    }
    if (ch === "." || ch === "," || ch === ";") {
      tokens.push({ kind: "symbol", value: ch, depth });
      i += 1;
      continue;
    }
    if (/[A-Za-z0-9_$]/.test(ch)) {
      const start = i;
      i += 1;
      while (i < len && /[A-Za-z0-9_$]/.test(sql[i] ?? "")) i += 1;
      tokens.push({ kind: "word", value: sql.slice(start, i), depth });
      continue;
    }
    i += 1;
  }
  return tokens;
}

function readTargetAfterFrom(tokens: SqlToken[], fromIndex: number): QueryStatementTarget | null {
  let idx = fromIndex + 1;
  const first = tokens[idx];
  if (first === undefined || first.kind === "symbol") return null;
  if (first.kind === "word" && first.value.toLowerCase() === "only") {
    idx += 1;
  }
  const ident1 = tokens[idx];
  if (ident1 === undefined || ident1.kind === "symbol") return null;
  const dot = tokens[idx + 1];
  const ident2 = tokens[idx + 2];
  if (dot?.kind === "symbol" && dot.value === "." && ident2 !== undefined && ident2.kind !== "symbol") {
    return { schema: ident1.value, table: ident2.value };
  }
  return { schema: null, table: ident1.value };
}

/** Extracts the primary target schema/table, preferring top-level FROM references. */
export function extractQueryTarget(sql: string): QueryStatementTarget {
  const tokens = tokenizeSqlForTarget(sql);
  let fallback: QueryStatementTarget | null = null;
  for (let i = 0; i < tokens.length; i += 1) {
    const tok = tokens[i];
    if (tok?.kind !== "word" || tok.value.toLowerCase() !== "from") continue;
    const target = readTargetAfterFrom(tokens, i);
    if (target === null) continue;
    if (tok.depth === 0) return target;
    if (fallback === null || (fallback.schema === null && target.schema !== null)) {
      fallback = target;
    }
  }
  return fallback ?? { schema: null, table: null };
}

/** Builds labels such as schema.table with sequential counters for duplicate targets. */
export function buildResultTabLabels(
  items: ReadonlyArray<{ sql: string; schemaName: string }>,
  fallbackLabel: (index: number) => string,
  existingLabels: ReadonlyArray<string> = [],
): string[] {
  const used = new Set(existingLabels.map((label) => label.toLowerCase()));
  return items.map((item, index) => {
    const target = extractQueryTarget(item.sql);
    let base: string;
    if (target.schema !== null && target.table !== null) {
      base = `${target.schema}.${target.table}`;
    } else if (target.table !== null && item.schemaName.trim() !== "") {
      base = `${item.schemaName.trim()}.${target.table}`;
    } else if (target.table !== null) {
      base = target.table;
    } else {
      base = fallbackLabel(index);
    }
    let label = base;
    let suffix = 2;
    while (used.has(label.toLowerCase())) {
      label = `${base} ${String(suffix)}`;
      suffix += 1;
    }
    used.add(label.toLowerCase());
    return label;
  });
}
