import { computed, ref, watch, type Ref } from "vue";

const key = "appbox.columns";
const minimum = 256;
function read() {
  try {
    const data = JSON.parse(localStorage.getItem(key) || "{}");
    return {
      enabled: data.enabled === true,
      widths: (data.widths &&
      typeof data.widths === "object" &&
      !Array.isArray(data.widths)
        ? data.widths
        : {}) as Record<number, number[]>,
    };
  } catch {
    return { enabled: false, widths: {} as Record<number, number[]> };
  }
}

export function useColumns(
  width: Ref<number>,
  requested: Ref<number>,
  gap: number,
) {
  const prefs = ref(read());
  const enabled = computed(() => prefs.value.enabled);
  const count = computed(() => {
    const capacity = Math.floor((width.value + gap) / (minimum + gap));
    return window.innerWidth <= 640
      ? 1
      : Math.max(1, Math.min(requested.value, capacity));
  });
  const space = computed(() => width.value - (count.value - 1) * gap);
  const widths = computed(() => {
    const n = count.value,
      total = space.value;
    const saved = prefs.value.widths[n];
    const equal = () => Array(n).fill(total / n) as number[];
    if (
      !Array.isArray(saved) ||
      saved.length !== n ||
      !saved.every((v) => Number.isFinite(v) && v > 0)
    )
      return equal();
    // Keep exact ratios while they fit. On narrower screens pin small panes
    // at the minimum and distribute the remaining space among the others.
    const sum = saved.reduce((sum, k) => sum + k, 0);
    const result = saved.map((v) => (v / sum) * total);
    const extra = result.reduce((sum, v) => sum + Math.max(0, v - minimum), 0);
    if (!extra) return equal();
    return result.map(
      (v) =>
        minimum + (Math.max(0, v - minimum) * (total - n * minimum)) / extra,
    );
  });
  const tracks = computed(() =>
    widths.value.map((w) => "minmax(0," + w + "fr)").join(" " + gap + "px "),
  );
  const bars = computed(() =>
    widths.value.slice(0, -1).map((w, i) => {
      const pair = w + widths.value[i + 1];
      return {
        index: i,
        value: Math.round(w),
        min: minimum,
        max: Math.round(pair - minimum),
      };
    }),
  );
  function save() {
    try {
      localStorage.setItem(key, JSON.stringify(prefs.value));
    } catch {}
  }
  function toggle() {
    prefs.value.enabled = !enabled.value;
    save();
  }
  function reset() {
    delete prefs.value.widths[count.value];
    save();
  }
  function resize(i: number, target: number) {
    const values = widths.value.slice();
    const pair = values[i] + values[i + 1];
    values[i] = Math.min(pair - minimum, Math.max(minimum, target));
    values[i + 1] = pair - values[i];
    prefs.value.widths[count.value] = values;
  }
  const drag = ref<{ id: number; i: number; start: number; width: number }>();
  watch([width, count, enabled], () => {
    drag.value = undefined;
  });
  function start(e: PointerEvent, i: number) {
    if (drag.value || e.button !== 0) return;
    const el = e.currentTarget as HTMLElement;
    el.setPointerCapture(e.pointerId);
    drag.value = {
      id: e.pointerId,
      i,
      start: e.clientX,
      width: widths.value[i],
    };
  }
  function move(e: PointerEvent) {
    const d = drag.value;
    if (d && e.pointerId === d.id) resize(d.i, d.width + e.clientX - d.start);
  }
  function end(e: PointerEvent) {
    if (e.pointerId !== drag.value?.id) return;
    drag.value = undefined;
    save();
  }
  function keyboard(e: KeyboardEvent, i: number) {
    const w = widths.value[i],
      step = e.shiftKey ? 40 : 10;
    const target: Record<string, number> = {
      ArrowLeft: w - step,
      ArrowRight: w + step,
      Home: minimum,
      End: space.value,
      Enter: (w + widths.value[i + 1]) / 2,
    };
    if (!Object.hasOwn(target, e.key)) return;
    e.preventDefault();
    resize(i, target[e.key]);
    save();
  }
  return {
    prefs,
    enabled,
    count,
    tracks,
    bars,
    drag,
    start,
    move,
    end,
    keyboard,
    reset,
    toggle,
  };
}
