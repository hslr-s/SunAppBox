import { ref, computed, onUnmounted, type Ref } from "vue";
import { useRouter, useRoute } from "vue-router";
import type { Card } from "../api/types";
export function useViewer(apps: Ref<Card[]>, logged: Ref<boolean>) {
  const router = useRouter(),
    route = useRoute();
  const narrow = matchMedia(
    "(max-width: 640px), (max-width: 960px) and (max-height: 500px) and (pointer: coarse)",
  );
  const phone = ref(narrow.matches);
  const syncSize = () => {
    phone.value = narrow.matches;
  };
  narrow.addEventListener("change", syncSize);
  const windowId = computed(() => route.query.app);
  const libraryView = computed(() => phone.value || route.path === "/");
  const settingsView = computed(() => route.path === "/settings");
  const apiView = computed(() => route.path === "/tokens");
  const pageView = computed(() => settingsView.value || apiView.value || route.path === "/store" || route.path === "/about");
  const viewing = computed(
    () => route.query.view || (phone.value && windowId.value),
  );
  const viewedApp = computed(() =>
    apps.value.find((a) => a.ID === viewing.value),
  );
  function leaveViewer() {
    // An iframe can add entries to the tab history after the viewer opens.
    void router.replace({ path: "/", query: {}, hash: "" });
  }
  function escapeViewer(e: KeyboardEvent) {
    if (e.key === "Escape" && viewing.value && logged.value) leaveViewer();
  }
  window.addEventListener("keydown", escapeViewer);
  onUnmounted(() => {
    narrow.removeEventListener("change", syncSize);
    window.removeEventListener("keydown", escapeViewer);
  });

  const standalone = computed(() =>
    apps.value.find((a) => a.ID === windowId.value),
  );
  return {
    phone,
    windowId,
    libraryView,
    settingsView,
    apiView,
    pageView,
    viewing,
    viewedApp,
    leaveViewer,
    standalone,
  };
}
