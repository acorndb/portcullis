import { describe, expect, it } from "vitest";
import { splitSqlStatements } from "./query-sql-utils";

describe("query-sql-utils", () => {
  it("splits semicolon-delimited statements while ignoring semicolons inside strings and comments", () => {
    expect(
      splitSqlStatements(
        "SELECT ';' FROM demo.accounts; -- comment ;\nSELECT * FROM demo.orders;",
      ),
    ).toEqual([
      "SELECT ';' FROM demo.accounts",
      "-- comment ;\nSELECT * FROM demo.orders",
    ]);
    expect(
      splitSqlStatements("SELECT $$a;b$$; SELECT $tag$x;y$tag$ FROM demo.orders;"),
    ).toEqual(["SELECT $$a;b$$", "SELECT $tag$x;y$tag$ FROM demo.orders"]);
  });
});
