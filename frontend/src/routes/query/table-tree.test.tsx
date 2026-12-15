import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import "@/shared/i18n";
import { TableTree, columnTypeKind, type ConsoleTable } from "./table-tree";

describe("columnTypeKind", () => {
  it("marks numeric, string and temporal types", () => {
    expect(columnTypeKind("bigint")).toBe("123");
    expect(columnTypeKind("numeric(14,2)")).toBe("123");
    expect(columnTypeKind("varchar(128)")).toBe("ABC");
    expect(columnTypeKind("jsonb")).toBe("ABC");
    expect(columnTypeKind("timestamptz")).toBe("clock");
    expect(columnTypeKind("datetime")).toBe("clock");
  });
});

const orders: ConsoleTable = {
  name: "orders",
  columns: [
    { name: "id", dataType: "bigint", comment: "", primaryKey: true },
    { name: "created_at", dataType: "timestamptz", comment: "", primaryKey: false },
  ],
  indexes: [
    { name: "idx_orders_created", unique: false, primary: false, columns: ["created_at"] },
  ],
};

describe("TableTree", () => {
  it("renders columns and indexes as sibling groups and collapses indexes independently", async () => {
    const user = userEvent.setup();
    render(<TableTree tables={[orders]} activeTable={null} onSelectTable={() => {}} />);
    await user.click(screen.getByRole("button", { name: /orders/ }));

    const columnsHeader = screen.getByRole("button", { name: /列 \(2\)|Columns \(2\)/ });
    const indexesHeader = screen.getByRole("button", { name: /索引 \(1\)|Indexes \(1\)/ });
    // Columns and indexes are peer groups under the table, not nested in each other.
    expect(indexesHeader.parentElement).toBe(columnsHeader.parentElement);

    expect(screen.getByText("idx_orders_created")).toBeVisible();
    await user.click(indexesHeader);
    expect(screen.queryByText("idx_orders_created")).toBeNull();
    await user.click(indexesHeader);
    expect(screen.getByText("idx_orders_created")).toBeVisible();
  });
});
