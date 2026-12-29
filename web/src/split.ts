import { useColumns } from "./columns";
import { computed, ref, watch, type Ref } from "vue";

type Axis = "x" | "y";
const key = "appbox.split";
const gap = 16;
const minimum = { x: 200, y: 168 };
function read() {
  const defaults = { x: 50, y: 50, stack: false, x2: 0, y2: 0 };
  try {
    const saved = JSON.parse(localStorage.getItem(key) || "{}");
    for (const axis of ["x", "y"] as const)
      if (Number.isFinite(saved[axis])) defaults[axis] = saved[axis];
    for (const k of ["x2", "y2"] as const) {
      if (Number.isInteger(saved[k]) && saved[k] > 0 && saved[k] < 100) {
        defaults[k] = saved[k];
        break;
      }
    }
    defaults.stack = saved.stack === true;
  } catch {}
  return defaults;
}
export function useSplit(requested: Ref<number>) {
  const grid = ref<HTMLElement>();
  const size = ref({ x: 0, y: 0 });
  const prefs = ref(read());
  function save() {
    try {
      localStorage.setItem(key, JSON.stringify(prefs.value));
    } catch {}
  }
  const drag = ref<{
    id: number;
    axis: Axis | "both";
    second: boolean;
    x: number;
    y: number;
  }>();
  watch(
    grid,
    (el, _, cleanup) => {
      if (!el) return;
      const update = () => {
        size.value = { x: el.clientWidth, y: el.clientHeight };
      };
      const observer = new ResizeObserver(update);
      observer.observe(el);
      update();
      cleanup(() => {
        observer.disconnect();
        drag.value = undefined;
      });
    },
    { flush: "post" },
  );
  watch([size, requested], () => {
    drag.value = undefined;
  });
  const columns = useColumns(
    computed(() => size.value.x),
    requested,
    gap,
  );
  const count = computed(() => {
    if (columns.enabled.value) return columns.count.value;
    const { x, y } = size.value;
    if (window.innerWidth <= 640) return 1;
    const capacity =
      x >= 760 && y >= 400
        ? 4
        : x >= minimum.x * 2 + gap || y >= minimum.y * 2 + gap
          ? 2
          : 1;
    return Math.min(requested.value, capacity);
  });
  const canRotate = computed(
    () =>
      !columns.enabled.value &&
      count.value === 2 &&
      size.value.x >= minimum.x * 2 + gap &&
      size.value.y >= minimum.y * 2 + gap,
  );
  const stacked = computed(
    () =>
      !columns.enabled.value &&
      count.value === 2 &&
      (size.value.x < minimum.x * 2 + gap ||
        (canRotate.value && prefs.value.stack)),
  );
  const axes = computed<Axis[]>(() =>
    columns.enabled.value
      ? []
      : count.value >= 3
        ? ["x", "y"]
        : count.value === 2
          ? [stacked.value ? "y" : "x"]
          : [],
  );
  function limit(axis: Axis) {
    return Math.min(
      50,
      Math.ceil((100 * minimum[axis]) / Math.max(1, size.value[axis] - gap)),
    );
  }
  function clamp(axis: Axis, value: number) {
    const min = limit(axis);
    return Math.min(100 - min, Math.max(min, Math.round(value)));
  }
  const quad = computed(() => count.value === 4 && !columns.enabled.value);
  const handles = computed(() =>
    axes.value.flatMap((axis) =>
      (quad.value ? [false, true] : [false]).map((second) => ({
        axis,
        second,
      })),
    ),
  );
  function ratio(axis: Axis, second = false) {
    const p = prefs.value;
    return clamp(axis, (second && (axis === "x" ? p.x2 : p.y2)) || p[axis]);
  }
  // Keep the perpendicular cut continuous. Changing direction aligns to the
  // upper/left split, which also anchors the central two-axis grip.
  function adjust(
    axis: Axis,
    value: number,
    second: boolean,
    together: boolean,
  ) {
    const p = prefs.value;
    const next = clamp(axis, value);
    if (!quad.value || together) {
      p[axis] = next;
      if (together) p.x2 = p.y2 = 0;
      return;
    }
    const extra = axis === "x" ? "x2" : "y2";
    p[axis === "x" ? "y2" : "x2"] = 0;
    const other = p[extra] || p[axis];
    if (!second) p[axis] = next;
    const lower = second ? next : other;
    p[extra] = lower === p[axis] ? 0 : lower;
  }
  function offset(axis: Axis) {
    // Match CSS grid in the resize frame, before ResizeObserver updates limits.
    const span = axis === "x" ? "100cqw" : "100cqh";
    return (
      "calc((" +
      span +
      " - " +
      gap +
      "px) * " +
      (ratio(axis, true) - ratio(axis)) / 100 +
      ")"
    );
  }
  function tracks(axis: Axis) {
    if (!axes.value.includes(axis)) return "minmax(0,1fr)";
    const n = ratio(axis);
    return "minmax(0," + n + "fr) " + gap + "px minmax(0," + (100 - n) + "fr)";
  }
  const style = computed(() => ({
    ...(quad.value
      ? { "--bottom-offset": offset("x"), "--right-offset": offset("y") }
      : {}),
    gridTemplateColumns: columns.enabled.value
      ? columns.tracks.value
      : tracks("x"),
    gridTemplateRows: tracks("y"),
  }));
  function start(event: PointerEvent, axis: Axis | "both", second = false) {
    if (event.button !== 0 || drag.value) return;
    const bar = event.currentTarget as HTMLElement;
    const rect = bar.getBoundingClientRect();
    bar.setPointerCapture(event.pointerId);
    drag.value = {
      id: event.pointerId,
      second,
      axis,
      x: event.clientX - rect.left + (gap - rect.width) / 2,
      y: event.clientY - rect.top + (gap - rect.height) / 2,
    };
  }
  function move(event: PointerEvent) {
    const active = drag.value;
    if (!active || active.id !== event.pointerId || !grid.value) return;
    const rect = grid.value.getBoundingClientRect();
    for (const axis of axes.value) {
      if (active.axis !== "both" && active.axis !== axis) continue;
      const position =
        axis === "x" ? event.clientX - rect.left : event.clientY - rect.top;
      adjust(
        axis,
        (100 * (position - active[axis])) / (size.value[axis] - gap),
        active.second,
        active.axis === "both",
      );
    }
  }
  function end(event: PointerEvent) {
    if (drag.value?.id !== event.pointerId) return;
    drag.value = undefined;
    save();
  }
  function keyboard(
    event: KeyboardEvent,
    axis: Axis,
    second = false,
    together = false,
  ) {
    const step = event.shiftKey ? 10 : 2;
    const keys: Record<string, number> = {
      Home: 0,
      End: 100,
      Enter: 50,
      [axis === "x" ? "ArrowLeft" : "ArrowUp"]: ratio(axis, second) - step,
      [axis === "x" ? "ArrowRight" : "ArrowDown"]: ratio(axis, second) + step,
    };
    if (!Object.hasOwn(keys, event.key)) return;
    event.preventDefault();
    adjust(axis, keys[event.key], second, together);
    save();
  }
  function reset() {
    if (columns.enabled.value) return columns.reset();
    prefs.value.x2 = prefs.value.y2 = 0;
    prefs.value.x = prefs.value.y = 50;
    save();
  }
  function rotate() {
    prefs.value.stack = !prefs.value.stack;
    save();
  }
  return {
    prefs,
    columns,
    grid,
    count,
    handles,
    style,
    stacked,
    canRotate,
    drag,
    limit,
    ratio,
    start,
    move,
    end,
    keyboard,
    reset,
    rotate,
  };
}
