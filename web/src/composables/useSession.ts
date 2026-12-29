import { ref, onMounted, onUnmounted } from "vue";
import { request, setToken, type Session, type Card } from "../api/client";
// One shell owns the session and its catalog. Logout clears both together.
export function useSession(onReset: () => void) {
  const ready = ref(false),
    logged = ref(false),
    setup = ref(false),
    busy = ref(false),
    error = ref("");
  const catalogReady = ref(false);
  const apps = ref<Card[]>([]),
    opened = ref<string[]>([]);
  const confirmLogout = ref(false);
  function reset() {
    confirmLogout.value = false;
    onReset();
    logged.value = false;

    catalogReady.value = false;
    apps.value = [];
    opened.value = [];
    setToken("");
  }
  window.addEventListener("expired", reset);
  onUnmounted(() => window.removeEventListener("expired", reset));
  async function run(task: () => Promise<void>) {
    busy.value = true;
    error.value = "";
    try {
      await task();
    } catch (e) {
      error.value = (e as Error).message;
    } finally {
      busy.value = false;
    }
  }
  async function load() {
    apps.value = (await request<Card[]>("apps")).sort((a, b) =>
      a.Name.localeCompare(b.Name),
    );
    catalogReady.value = true;
    opened.value = opened.value.filter((id) =>
      apps.value.some((a) => a.ID === id),
    );
  }
  async function accept(s: Session) {
    setup.value = !!s.setup;
    logged.value = !!s.csrf;
    setToken(s.csrf);
    ready.value = true;
    if (logged.value) await load();
  }
  onMounted(() => run(async () => accept(await request<Session>("session"))));
  function login(user: string, password: string) {
    run(async () =>
      accept(
        await request<Session>("session", "POST", {
          user,
          password,
          setup: setup.value,
        }),
      ),
    );
  }
  function logout() {
    if (!confirmLogout.value || busy.value) return;
    confirmLogout.value = false;
    run(async () => {
      await request("session", "DELETE");
      reset();
    });
  }
  return {
    ready,
    logged,
    setup,
    busy,
    error,
    catalogReady,
    apps,
    opened,
    confirmLogout,
    run,
    load,
    login,
    logout,
  };
}
