import { computed, ref, watch } from "vue";
import type { Card } from "./api/client";
import type { Desk } from "./desks";

// Never reorder runs or frames in the DOM. The active grid uses CSS slots.
export function useRuntimes(props: { opened: string[]; apps: Card[] }) {
  let serial = 0;
  const runs = ref([{ key: serial, id: 0, ids: [] as string[] }]);
  const active = ref(0);
  const current = () => runs.value.find((run) => run.key === active.value)!;
  const frames = computed(() =>
    runs.value.flatMap((run) => {
      const live = run.key === active.value;
      const ids = live ? props.opened : run.ids;
      return props.apps
        .filter((a) => ids.includes(a.ID))
        .map((a) => ({ a, live, key: run.key + "-" + a.ID }));
    }),
  );
  function fits(id: number, ids: string[]) {
    const cached = runs.value.find((run) => run.id === id);
    return frames.value.length - (cached?.ids.length || 0) + ids.length <= 64;
  }
  function activate(next: Desk, previous?: Desk) {
    const old = current();
    // Turning a temporary workspace into a saved one keeps its iframe instances.
    if (next.ID > 0 && old.id < 0 && (!previous || previous.ID === old.id)) {
      old.id = next.ID;
      return;
    }
    if (!old.id && !previous) {
      const cached = runs.value.find((run) => run.id === next.ID);
      if (cached) active.value = cached.key;
      else old.id = next.ID;
      runs.value = runs.value.filter(
        (run) => run.key === active.value || run.ids.length,
      );
      return;
    }
    if (old.id === next.ID) return;
    old.ids = props.opened.filter((id) => previous?.Layout.IDs.includes(id));
    const cached = runs.value.find((run) => run.id === next.ID);
    if (cached) active.value = cached.key;
    else {
      active.value = ++serial;
      runs.value.push({ key: serial, id: next.ID, ids: [] });
    }
    runs.value = runs.value.filter(
      (run) => run.key === active.value || run.ids.length,
    );
  }
  function prune(list: Desk[]) {
    runs.value = runs.value.filter(
      (run) => run.key === active.value || list.some((d) => d.ID === run.id),
    );
  }
  function remove() {
    runs.value = runs.value.filter((run) => run.key !== active.value);
    active.value = ++serial;
    runs.value.push({ id: 0, key: serial, ids: [] });
  }
  function discard(id: number) {
    runs.value = runs.value.filter((run) => run.id !== id);
    if (!runs.value.some((run) => run.key === active.value)) {
      active.value = ++serial;
      runs.value.push({ id: 0, key: serial, ids: [] });
    }
  }
  watch(
    () => props.apps,
    (apps) => {
      for (const run of runs.value)
        run.ids = run.ids.filter((id) => apps.some((a) => a.ID === id));
    },
  );
  return {
    frames,
    activate,
    remove,
    discard,
    prune,
    fits,
    full: computed(() => frames.value.length >= 64),
  };
}
