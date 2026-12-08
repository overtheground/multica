import { describe, expect, it } from "vitest";
import {
  TIME_RANGES,
  dashboardTimeRanges,
  dimsForDays,
  maxRangeDays,
  parseCustomDays,
  rangeLabel,
} from "./dashboard-shared";

describe("parseCustomDays", () => {
  it("accepts a whole number of days", () => {
    expect(parseCustomDays("2", 180)).toBe(2);
    expect(parseCustomDays(" 3 ", 180)).toBe(3);
    expect(parseCustomDays("45", 180)).toBe(45);
  });

  it("rounds fractions down and clamps to 1..max", () => {
    expect(parseCustomDays("2.9", 180)).toBe(2);
    expect(parseCustomDays("0", 180)).toBe(1);
    expect(parseCustomDays("-5", 180)).toBe(1);
    expect(parseCustomDays("100000", 180)).toBe(180);
  });

  it("rejects input that is not a number", () => {
    expect(parseCustomDays("", 180)).toBeNull();
    expect(parseCustomDays("  ", 180)).toBeNull();
    expect(parseCustomDays("abc", 180)).toBeNull();
  });
});

describe("maxRangeDays", () => {
  it("follows the offered ranges, so the custom field follows the 365d flag", () => {
    expect(maxRangeDays(TIME_RANGES)).toBe(365);
    expect(maxRangeDays(dashboardTimeRanges(false))).toBe(180);
  });
});

describe("dimsForDays", () => {
  it("keeps the preset behaviour", () => {
    expect(dimsForDays(1)).toEqual(["daily"]);
    expect(dimsForDays(7)).toEqual(["daily"]);
    expect(dimsForDays(30)).toEqual(["daily", "weekly"]);
    expect(dimsForDays(90)).toEqual(["daily", "weekly"]);
    expect(dimsForDays(180)).toEqual(["weekly"]);
  });

  it("applies the same rule to a custom number of days", () => {
    expect(dimsForDays(2)).toEqual(["daily"]);
    expect(dimsForDays(14)).toEqual(["daily", "weekly"]);
    expect(dimsForDays(120)).toEqual(["weekly"]);
  });
});

describe("rangeLabel", () => {
  const t = (unit: "days" | "hours", n: number) => `${n}${unit === "days" ? "D" : "H"}`;
  it("reads one day as the rolling 24 hours", () => {
    expect(rangeLabel(1, t)).toBe("24H");
    expect(rangeLabel(30, t)).toBe("30D");
    expect(rangeLabel(3, t)).toBe("3D");
  });
});
