import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronRight, Clock, Table2 } from "lucide-react";
import { cn } from "@/shared/lib/utils";

/**
 * Table/column explorer for the SQL console. Columns load lazily per table
 * from the v1 metadata endpoints; the tree only renders what the caller
 * already resolved.
 *
 * Type marks follow the database-tool convention: `123` numeric, `ABC`
 * string/other, clock temporal.
 */

export interface ConsoleColumn {
  name: string;
  dataType: string;
  comment: string;
  primaryKey: boolean;
}

export interface ConsoleIndex {
  name: string;
  unique: boolean;
  primary: boolean;
  columns: string[];
}

export interface ConsoleTable {
  name: string;
  columns: ConsoleColumn[];
  indexes: ConsoleIndex[];
}

const NUMERIC_TYPES =
  /^(tinyint|smallint|mediumint|int|integer|bigint|decimal|numeric|float|double|real|money|serial|bigserial)\b/i;
const TEMPORAL_TYPES = /^(date|time|timestamp|timestamptz|datetime|year)\b/i;

export type ColumnTypeKind = "123" | "ABC" | "clock";

export function columnTypeKind(dataType: string): ColumnTypeKind {
  if (NUMERIC_TYPES.test(dataType)) return "123";
  if (TEMPORAL_TYPES.test(dataType)) return "clock";
  return "ABC";
}

function ColumnTypeMark({ dataType }: { dataType: string }) {
  const kind = columnTypeKind(dataType);
  if (kind === "clock") {
    return <Clock className="text-muted-foreground size-3 shrink-0" aria-hidden="true" />;
  }
  return (
    <span
      className="text-muted-foreground w-6 shrink-0 text-center font-mono text-[10px] leading-4"
      title={dataType}
    >
      {kind}
    </span>
  );
}

interface TableTreeProps {
  tables: ConsoleTable[];
  activeTable: string | null;
  onSelectTable: (table: ConsoleTable) => void;
}

function toggleInSet(current: ReadonlySet<string>, value: string): ReadonlySet<string> {
  const next = new Set(current);
  if (next.has(value)) {
    next.delete(value);
  } else {
    next.add(value);
  }
  return next;
}

export function TableTree({ tables, activeTable, onSelectTable }: TableTreeProps) {
  const { t } = useTranslation();
  const [filter, setFilter] = useState("");
  const [groupOpen, setGroupOpen] = useState(true);
  const [expandedTables, setExpandedTables] = useState<ReadonlySet<string>>(() => new Set());
  const [collapsedColumns, setCollapsedColumns] = useState<ReadonlySet<string>>(() => new Set());
  const [collapsedIndexes, setCollapsedIndexes] = useState<ReadonlySet<string>>(() => new Set());

  const visibleTables = tables.filter((table) =>
    table.name.toLowerCase().includes(filter.trim().toLowerCase()),
  );

  return (
    <div className="flex flex-col gap-2">
      <input
        value={filter}
        onChange={(event) => {
          setFilter(event.target.value);
        }}
        placeholder={t("dbFirst.query.searchTables")}
        aria-label={t("dbFirst.query.searchTables")}
        className="border-input bg-background h-8 rounded-md border px-2 text-xs"
      />
      <div className="flex max-h-96 flex-col gap-0.5 overflow-auto">
        <button
          type="button"
          aria-expanded={groupOpen}
          onClick={() => {
            setGroupOpen((open) => !open);
          }}
          className="text-muted-foreground hover:bg-muted/50 flex w-full items-center gap-1.5 rounded-md px-1 py-1 text-xs"
        >
          <ChevronRight
            className={cn("size-3.5 shrink-0 transition-transform", groupOpen && "rotate-90")}
            aria-hidden="true"
          />
          <span>
            {t("dbFirst.query.tables")} ({tables.length})
          </span>
        </button>
        {groupOpen && (
          <div className="border-border ml-2 flex flex-col gap-0.5 border-l pl-1.5">
            {visibleTables.map((table) => {
            const expanded = expandedTables.has(table.name);
            const columnsOpen = !collapsedColumns.has(table.name);
            const indexesOpen = !collapsedIndexes.has(table.name);
            return (
              <div key={table.name} className="flex flex-col gap-0.5">
                <button
                  type="button"
                  aria-expanded={expanded}
                  onClick={() => {
                    setExpandedTables((current) => toggleInSet(current, table.name));
                    onSelectTable(table);
                  }}
                  className={cn(
                    "hover:bg-muted/50 flex w-full items-center gap-1.5 rounded-md py-1 pr-2 pl-2 text-left text-xs",
                    activeTable === table.name && "bg-muted text-foreground",
                  )}
                >
                  <ChevronRight
                    className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")}
                    aria-hidden="true"
                  />
                  <Table2 className="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
                  <span className="truncate font-mono">{table.name}</span>
                </button>
                {expanded && (
                  <div className="border-border ml-3.5 flex flex-col gap-0.5 border-l pl-1.5">
                    <button
                      type="button"
                      aria-expanded={columnsOpen}
                      onClick={() => {
                        setCollapsedColumns((current) => toggleInSet(current, table.name));
                      }}
                      className="text-muted-foreground hover:bg-muted/50 flex w-full items-center gap-1.5 py-1 pr-2 pl-1 text-xs"
                    >
                      <ChevronRight
                        className={cn(
                          "size-3.5 shrink-0 transition-transform",
                          columnsOpen && "rotate-90",
                        )}
                        aria-hidden="true"
                      />
                      <span>
                        {t("dbFirst.query.columns")} ({table.columns.length})
                      </span>
                    </button>
                    {columnsOpen && (
                      <div className="border-border ml-2.5 flex flex-col gap-0.5 border-l pl-3">
                        {table.columns.map((column) => (
                          <div
                            key={column.name}
                            className="flex items-center gap-1.5 py-0.5 pr-2 pl-1 text-xs"
                          >
                            <ColumnTypeMark dataType={column.dataType} />
                            <span className="shrink-0 font-mono">{column.name}</span>
                            {column.primaryKey && (
                              <span className="bg-primary/10 text-primary shrink-0 rounded px-1 py-px text-[10px] leading-4">
                                {t("dbFirst.query.primaryKey")}
                              </span>
                            )}
                            {column.comment !== "" && (
                              <span className="text-muted-foreground min-w-0 truncate">
                                — {column.comment}
                              </span>
                            )}
                          </div>
                        ))}
                      </div>
                    )}
                    <button
                      type="button"
                      aria-expanded={indexesOpen}
                      onClick={() => {
                        setCollapsedIndexes((current) => toggleInSet(current, table.name));
                      }}
                      className="text-muted-foreground hover:bg-muted/50 flex w-full items-center gap-1.5 py-1 pr-2 pl-1 text-xs"
                    >
                      <ChevronRight
                        className={cn(
                          "size-3.5 shrink-0 transition-transform",
                          indexesOpen && "rotate-90",
                        )}
                        aria-hidden="true"
                      />
                      <span>
                        {t("dbFirst.query.indexes")} ({table.indexes.length})
                      </span>
                    </button>
                    {indexesOpen && (
                      <div className="border-border ml-2.5 flex flex-col gap-0.5 border-l pl-3">
                        {table.indexes.map((index) => (
                          <div
                            key={index.name}
                            className="flex items-center gap-1.5 py-0.5 pr-2 pl-1 text-xs"
                          >
                            <span className="shrink-0 font-mono">{index.name}</span>
                            {index.primary && (
                              <span className="bg-primary/10 text-primary shrink-0 rounded px-1 py-px text-[10px] leading-4">
                                {t("dbFirst.query.primaryKey")}
                              </span>
                            )}
                            {!index.primary && index.unique && (
                              <span className="bg-primary/10 text-primary shrink-0 rounded px-1 py-px text-[10px] leading-4">
                                {t("dbFirst.query.unique")}
                              </span>
                            )}
                            <span className="text-muted-foreground min-w-0 truncate font-mono">
                              {index.columns.join(", ")}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
