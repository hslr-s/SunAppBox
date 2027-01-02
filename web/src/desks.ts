export interface Layout {
  IDs: string[];
  Max: string;
  Single: boolean;
  Grid: { X: number; Y: number; Stack: boolean; X2?: number; Y2?: number };
  Columns: { Enabled: boolean; Widths: Record<number, number[]> };
}
export interface Desk {
  ID: number;
  Version: number;
  Name: string;
  Layout: Layout;
  Missing?: boolean;
  Temporary?: boolean;
}
export function isTemp(desk?: Desk): boolean {
  return !!desk && desk.ID < 0;
}
export function empty(): Layout {
  return {
    IDs: [],
    Max: "",
    Single: false,
    Grid: { X: 50, Y: 50, Stack: false },
    Columns: { Enabled: false, Widths: {} },
  };
}
function numberIn(value: unknown, fallback: number, min: number, max: number) {
  return typeof value === "number" && Number.isFinite(value)
    ? Math.min(max, Math.max(min, value))
    : fallback;
}
export function normalizeLayout(raw: unknown): Layout {
  const base = empty();
  if (!raw || typeof raw !== "object") return base;
  const l = raw as Partial<Layout>;
  const grid = (l.Grid || {}) as Partial<Layout["Grid"]>;
  const cols = (l.Columns || {}) as Partial<Layout["Columns"]>;
  const widths: Record<number, number[]> = {};
  if (cols.Widths && typeof cols.Widths === "object") {
    for (const [key, values] of Object.entries(cols.Widths)) {
      const count = Number(key);
      if (
        Number.isInteger(count) &&
        count >= 1 &&
        count <= 32 &&
        Array.isArray(values) &&
        values.length === count &&
        values.every((v) => typeof v === "number" && Number.isFinite(v) && v >= 1 && v <= 100000)
      )
        widths[count] = values.slice();
    }
  }
  return {
    IDs: Array.isArray(l.IDs)
      ? [...new Set(l.IDs.filter((id): id is string => typeof id === "string" && !!id))].slice(0, 32)
      : base.IDs,
    Max: "",
    Single: l.Single === true,
    Grid: {
      X: numberIn(grid.X, 50, 1, 99),
      Y: numberIn(grid.Y, 50, 1, 99),
      Stack: grid.Stack === true,
      X2: numberIn(grid.X2, 0, 0, 99) || undefined,
      Y2: numberIn(grid.Y2, 0, 0, 99) || undefined,
    },
    Columns: { Enabled: cols.Enabled === true, Widths: widths },
  };
}
export function cloneLayout(layout: Layout): Layout {
  return normalizeLayout(layout);
}
