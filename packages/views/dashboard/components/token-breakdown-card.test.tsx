import { describe, expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import { renderWithI18n } from "../../test/i18n";
import { TokenBreakdownCard } from "./token-breakdown-card";

describe("TokenBreakdownCard", () => {
  it("lists each row with its total and its share of the window total", () => {
    renderWithI18n(
      <TokenBreakdownCard
        title="Models"
        nameHeader="Model"
        rows={[
          { key: "a", label: "model-a", input: 600, output: 200, cacheRead: 100, cacheWrite: 100 },
          { key: "b", label: "model-b", input: 250, output: 0, cacheRead: 0, cacheWrite: 0 },
        ]}
        shareTotal={1250}
        emptyLabel="No usage in this window."
      />,
    );
    const rows = within(screen.getByRole("region", { name: "Models" })).getAllByRole("row");
    // header + two data rows
    expect(rows).toHaveLength(3);
    expect(rows[1]).toHaveTextContent("model-a");
    expect(rows[1]).toHaveTextContent("1K");
    expect(rows[1]).toHaveTextContent("80%");
    expect(rows[2]).toHaveTextContent("20%");
  });

  it("shows the empty label without a table", () => {
    renderWithI18n(
      <TokenBreakdownCard
        title="Top tasks"
        nameHeader="Task"
        rows={[]}
        shareTotal={0}
        emptyLabel="No usage in this window."
      />,
    );
    expect(screen.getByText("No usage in this window.")).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
  });
});
