import { ref, watch } from "vue";

function preference(key: string) {
  const value = ref(false);
  try {
    value.value = localStorage.getItem(key) === "true";
  } catch {
    /* Storage may be disabled. */
  }
  watch(value, (next) => {
    try {
      localStorage.setItem(key, String(next));
    } catch {
      /* Session only. */
    }
  });
  return value;
}
export const dark = preference("appbox.dark");
export const collapsed = preference("appbox.collapsed");
watch(
  dark,
  (value) => {
    document.documentElement.dataset.theme = value ? "dark" : "light";
  },
  { immediate: true },
);
