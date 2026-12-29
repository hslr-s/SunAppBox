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
