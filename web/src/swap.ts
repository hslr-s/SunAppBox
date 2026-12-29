import { ref, watch, onUnmounted, type Ref } from "vue";

// Slots change, but the article list and its iframe nodes stay in catalog order.
export function useSwap(
  grid: Ref<HTMLElement | undefined>,
  visible: Ref<string[]>,
  commit: (from: string, to: string) => void,
) {
  const active = ref<{ id: string; pointer: number; handle: HTMLElement }>();
  const target = ref("");
  function cancel() {
    const state = active.value;
    active.value = undefined;
    target.value = "";
    window.removeEventListener("keydown", escape);
    window.removeEventListener("blur", cancel);
    if (state?.handle.hasPointerCapture(state.pointer))
      state.handle.releasePointerCapture(state.pointer);
  }
  function escape(e: KeyboardEvent) {
    if (e.key === "Escape") cancel();
  }
  watch(visible, cancel);
  onUnmounted(cancel);
  function start(e: PointerEvent, id: string) {
    if (
      active.value ||
      !e.isPrimary ||
      e.button !== 0 ||
      grid.value?.classList.contains("dragging")
    )
      return;
    const handle = e.currentTarget as HTMLElement;
    handle.setPointerCapture(e.pointerId);
    active.value = { id, pointer: e.pointerId, handle };
    window.addEventListener("keydown", escape);
    window.addEventListener("blur", cancel);
  }
  function move(e: PointerEvent) {
    const state = active.value;
    if (!state || state.pointer !== e.pointerId) return;
    const pane = document
      .elementFromPoint(e.clientX, e.clientY)
      ?.closest<HTMLElement>("[data-pane]");
    const id = pane?.dataset.pane;
    target.value =
      pane && id && id !== state.id && grid.value?.contains(pane) ? id : "";
  }
  function end(e: PointerEvent) {
    const state = active.value;
    if (!state || state.pointer !== e.pointerId) return;
    move(e);
    const to = target.value;
    cancel();
    if (e.type === "pointerup" && to) commit(state.id, to);
  }
  function keyboard(e: KeyboardEvent, id: string) {
    if (active.value || e.repeat) return;
    const step = ["ArrowLeft", "ArrowUp"].includes(e.key)
      ? -1
      : ["ArrowRight", "ArrowDown", "Enter", " "].includes(e.key)
        ? 1
        : 0;
    if (!step) return;
    e.preventDefault();
    const ids = visible.value;
    commit(id, ids[(ids.indexOf(id) + step + ids.length) % ids.length]);
  }
  return { active, target, start, move, end, keyboard };
}
