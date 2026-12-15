import { describe, expect, it } from "vitest";
import { formatSql } from "./sql-format";

describe("formatSql", () => {
  it("uppercases keywords and breaks clauses onto their own lines", () => {
    expect(formatSql("select * from customers where total >= 10", "mysql")).toBe(
      ["SELECT", "  *", "FROM", "  customers", "WHERE", "  total >= 10"].join("\n"),
    );
  });

  it("formats the postgresql dialect", () => {
    expect(formatSql("select 1", "postgresql")).toBe("SELECT\n  1");
  });

  it("leaves an empty draft empty", () => {
    expect(formatSql("", "mysql")).toBe("");
  });

  it("throws on unparseable input so the caller can keep the draft", () => {
    expect(() => formatSql("select * from t where a = 'unterminated", "mysql")).toThrow(
      /Parse error/,
    );
  });
});
