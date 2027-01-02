<script setup lang="ts">
import { useSuccess } from "./composables/useSuccess";
import Icon from "./Icon.vue";
import { brandName, t, errorText } from "./locales";
import Login from "./views/Login.vue";
import AppChangeDialog from "./components/AppChangeDialog.vue";
import { useViewer } from "./composables/useViewer";
import { useSession } from "./composables/useSession";
import { NSkeleton, NModal, NButton, NAlert, useMessage } from "naive-ui";
import { collapsed } from "./preferences";
import AppFrame from "./AppFrame.vue";
import { appWindowUrl } from "./api/client";
import { computed, ref, defineAsyncComponent, watch, watchEffect } from "vue";
import { useRouter } from "vue-router";
import { request, type Card } from "./api/client";
import type { FooterConfig, VersionInfo } from "./api/types";
const CommunityStore = defineAsyncComponent(() => import("./views/CommunityStore.vue"));
const About = defineAsyncComponent(() => import("./views/About.vue"));
const Library = defineAsyncComponent(() => import("./views/Library.vue"));
const Settings = defineAsyncComponent(() => import("./views/Settings.vue"));
const ApiTokens = defineAsyncComponent(() => import("./views/ApiTokens.vue"));
import Workspace from "./views/Workspace.vue";
const Sidebar = defineAsyncComponent(() => import("./Sidebar.vue"));
const PanelCardDialog = defineAsyncComponent(() => import("./components/PanelCardDialog.vue"));
const ImportDialog = defineAsyncComponent(() => import("./ImportDialog.vue"));

const success = useSuccess();
const message = useMessage();
const editing = ref<Card>(),
  removing = ref(false),
  newName = ref("");
const router = useRouter();
const desk = ref<InstanceType<typeof Workspace>>();
const adding = ref(false);
const localCompatibility = ref(false);
const networkEnabled = ref(false);
const networkOrigins = ref("");
const updating = ref<Card>();
const panelApp = ref<Card>();
const footer = ref<FooterConfig>();
const version = ref<VersionInfo>();
const versionChecking = ref(false);
const versionFailed = ref(false);
let versionRequest = 0;
async function loadVersion(force = false) {
  if (versionChecking.value) return;
  const current = ++versionRequest;
  versionChecking.value = true;
  try {
    const info = await request<VersionInfo>(force ? "version/check" : "version", force ? "POST" : "GET");
    if (current !== versionRequest) return;
    version.value = info;
    versionFailed.value = false;
  } catch {
    if (current !== versionRequest) return;
    versionFailed.value = true;
    if (version.value) version.value = { ...version.value, updateAvailable: false };
  } finally {
    if (current === versionRequest) versionChecking.value = false;
  }
}
const footerLoading = ref(false);
let footerRequest = 0;
const footerURL = computed(() => {
  const url = footer.value?.url;
  if (url && /^https?:\/\//i.test(url)) return url;
});
async function loadFooter() {
  if (footerLoading.value) return;
  const current = ++footerRequest;
  footerLoading.value = true;
  try {
    const config = await request<FooterConfig>("footer");
    if (current === footerRequest) footer.value = config;
  } catch (err) {
    if (current === footerRequest) message.error(errorText((err as Error).message));
  } finally {
    if (current === footerRequest) footerLoading.value = false;
  }
}
const {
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
} = useSession(() => {
  editing.value = undefined;
  adding.value = false;
  updating.value = undefined;
  panelApp.value = undefined;
  footerRequest++;
  footer.value = undefined;
  footerLoading.value = false;
  versionRequest++;
  version.value = undefined;
  versionChecking.value = false;
  versionFailed.value = false;
});
watch(logged, (value, _, cleanup) => {
  if (!value) return;
  void loadFooter();
  void loadVersion();
  const timer = window.setInterval(() => { void loadVersion(); }, 60 * 60 * 1000);
  cleanup(() => window.clearInterval(timer));
});
const {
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
} = useViewer(apps, logged);
watchEffect(() => {
  let page = t("library");
  if (ready.value && !logged.value) page = t(setup.value ? "setup" : "signIn");
  else if (logged.value) {
    if (viewing.value) page = viewedApp.value?.Name || t("library");
    else if (apiView.value) page = t("apiTokens");
    else if (router.currentRoute.value.path === "/store") page = t("store");
    else if (router.currentRoute.value.path === "/about") page = t("about");
    else if (settingsView.value) page = t("settings");
    else if (!libraryView.value) page = t("workspace") + " / " + (desk.value?.manager?.current?.Name || t("workspace"));
  }
  document.title = page + " · " + brandName.value;
});
const focusOpened = (id: string) => desk.value?.focusOpened(id);
function openDirect(id: string) {
  void router.push({ path: "/", query: { view: id } });
}
function openInDesk(id: string, target?: number | "new") {
  if (phone.value) return openDirect(id);
  const manager = desk.value?.manager;
  if (!manager) return;
  if (target === "new") return manager.createDesk(() => open(id));
  const workspace = target === undefined ? undefined : manager.list.find(item => item.ID === target);
  if (target !== undefined && !workspace) {
    message.warning(t("deskConflict"));
    return;
  }
  manager.select(workspace, () => open(id));
}
function open(id: string) {
  if (phone.value) return openDirect(id);

  if (!opened.value.includes(id) && opened.value.length >= 32) {
    message.warning(t("limitDesk"));
    return;
  }
  if (!opened.value.includes(id) && desk.value?.full) {
    message.warning(t("runtimeLimit"));
    return;
  }
  if (opened.value.includes(id)) {
    focusOpened(id);
    router.push(desk.value?.manager?.path || "/workspace");
    return;
  }
  opened.value = [id, ...opened.value];
  router.push(desk.value?.manager?.path || "/workspace");
}
function change(a: Card, remove: boolean) {
  error.value = "";
  editing.value = a;
  removing.value = remove;
  newName.value = a.Name;
  localCompatibility.value = a.CompatibleLocal === true;
  try {
    const policy = JSON.parse(a.NetworkPolicy || "{}");
    networkEnabled.value = policy.enabled === true;
    networkOrigins.value = Array.isArray(policy.origins) ? policy.origins.join("\n") : "";
  } catch {
    networkEnabled.value = false;
    networkOrigins.value = "";
  }
}
function confirmChange() {
  const a = editing.value;
  if (!a) return;
  const remove = removing.value;
  const policyChanged = a.Kind === "local" && localCompatibility.value !== !!a.CompatibleLocal;
  run(async () => {
    await request("apps/" + a.ID, remove ? "DELETE" : "PATCH", {
      name: newName.value.trim(),
      ...(a.Kind === "local" && !remove ? {
        CompatibleLocal: localCompatibility.value,
        Network: {
          enabled: networkEnabled.value,
          origins: networkOrigins.value.split(/\r?\n/).map(line => line.trim()).filter(Boolean),
        },
      } : {}),

    });
    editing.value = undefined;
    success(
      remove
        ? a.Kind === "online"
          ? t("siteRemoved")
          : t("removed")
        : t(policyChanged ? "save" : "renamed"),
    );
    await load();
  });
}
function installed(online = false) {
  const updated = !!updating.value;
  updating.value = undefined;
  editing.value = undefined;
  success(updated ? t("packageUpdated") : online ? t("siteSaved") : t("installed"));
  adding.value = false;
  run(async () => {
    await load();
    if (!updated) await router.push("/");
  });
}
</script>
<template>
  <NAlert v-if="error" type="error" closable @close="error = ''">{{
    errorText(error)
  }}</NAlert>
  <NAlert v-if="ready && !logged && router.currentRoute.value.query.panel === '1'" type="info">
    <a :href="router.resolve({path: '/workspace', query: {app: router.currentRoute.value.query.app}}).href"
      target="_blank" rel="noopener noreferrer">{{ t("panelLoginOutside") }}</a>
  </NAlert>
  <Login
    v-if="ready && !logged"
    :setup="setup"
    :busy="busy"
    @login="login"
    @invalid="error = 'passwordRule'"
  />
  <NModal
    v-model:show="confirmLogout"
    preset="dialog"
    type="warning"
    :title="t('logoutQuestion')"
    style="width: min(400px, 94vw)"
  >
    <template #action>
      <NButton @click="confirmLogout = false">{{ t("cancel") }}</NButton>
      <NButton type="error" :disabled="busy" @click="logout">{{
        t("logout")
      }}</NButton>
    </template>
  </NModal>
  <AppChangeDialog
    v-model="newName"
    v-model:compatible="localCompatibility"
    v-model:network-enabled="networkEnabled"
    v-model:network-origins="networkOrigins"
    :editing="editing"
    :error="error"
    :removing="removing"
    :busy="busy"
    @confirm="confirmChange"
    @cancel="editing = undefined"
  />
  <section class="viewer" v-if="logged && viewing">
    <div class="viewer-tools" :class="{ 'viewer-tools-phone': phone }">
      <NButton size="small" class="viewer-library" :aria-label="t('library')" :title="t('library')" @click="leaveViewer">
        <template #icon><Icon name="library" /></template>
        <span v-if="!phone" class="viewer-library-label">{{ t("library") }}</span>
      </NButton>
      <span v-if="!phone" class="viewer-divider" aria-hidden="true"></span>
      <span class="viewer-title" :title="viewedApp?.Name">{{ viewedApp?.Name }}</span>
      <NButton
        v-if="viewedApp"
        size="small"
        class="viewer-external"
        tag="a"
        target="_blank"
        rel="noopener noreferrer"
        :aria-label="t('newWindow')"
        :href="appWindowUrl(viewedApp) || undefined"
        ><Icon name="external"
      /></NButton>
    </div>
    <AppFrame v-if="viewedApp" :key="viewedApp.ID" :a="viewedApp" />
    <NAlert v-else-if="!busy" type="warning">{{ t("missing") }}</NAlert>
  </section>
  <section v-if="logged && windowId && !phone" class="standalone-view">
    <AppFrame v-if="standalone && standalone.Kind !== 'online'" :a="standalone" />
    <NAlert v-else-if="!busy" type="warning">{{ t("missing") }}</NAlert>
  </section>
  <div
    v-else-if="logged"
    v-show="!viewing"
    class="shell"
    :class="{ collapsed }"
  >
    <Sidebar
      :phone="phone"
      :total="catalogReady ? apps.length : undefined"
      :opened="opened.length"
      :manager="desk?.manager"
      :version="version"
      @logout="confirmLogout = true"
    />
    <main :class="{ 'compact-main': !libraryView && !pageView }">
      <CommunityStore v-if="$route.path === '/store'" @installed="load" />
      <Settings v-if="settingsView" :footer="footer" :footer-loading="footerLoading"
        @footer-saved="footer = $event" @footer-retry="loadFooter" />
      <ApiTokens v-if="apiView" />
      <About v-if="$route.path === '/about'" :version="version" :checking="versionChecking" :failed="versionFailed"
        @check="loadVersion(true)" />
      <header v-if="libraryView" v-show="!pageView">
        <div class="library-heading">
          <h1>{{ t("library") }}</h1>
          <span v-if="catalogReady">{{
            t("appCount", { count: apps.length })
          }}</span>
        </div>
        <div v-if="apps.length" class="page-actions">
          <NButton type="primary" @click="adding = true"
            ><template #icon><Icon name="add" /></template
            >{{ t("add") }}</NButton
          >
        </div>
      </header>
      <Workspace
        :phone="phone"
        ref="desk"
        @reorder="opened = $event"
        :refresh="load"
        @restore="opened = $event"
        v-show="!libraryView && !pageView"
        :apps="apps"
        :opened="opened"
        :focus-opened="focusOpened"
        @add="adding = true"
        @open="open"
        @close="opened = opened.filter((x) => x !== $event)"
      />
      <NSkeleton
        v-if="libraryView && !catalogReady && busy && !pageView"
        height="40px"
        width="min(330px, 100%)"
      />
      <Library
        :phone="phone"
        v-if="libraryView && catalogReady && !pageView"
        :apps="apps"
        :opened="opened"
        :desks="desk?.manager?.list || []"
        :current-desk="desk?.manager?.current?.ID"
        :desk-busy="!desk?.manager || desk.manager.busy"
        @add="adding = true"
        @open="openDirect"
        @open-desk="openInDesk"
        @change="change"
        @update-package="updating = $event"
        @add-panel="panelApp = $event"
        @close="opened = opened.filter((x) => x !== $event)"
      />
      <footer v-if="footer?.text" class="custom-footer" :title="footer.text">
        <a v-if="footerURL" :href="footerURL" target="_blank" rel="noopener noreferrer">{{ footer.text }}</a>
        <span v-else>{{ footer.text }}</span>
      </footer>
    </main>
    <PanelCardDialog v-if="panelApp" :app="panelApp" @close="panelApp = undefined" />
    <ImportDialog
      v-if="updating || adding || (editing?.Kind === 'online' && !removing)"
      :site="adding || updating ? undefined : editing"
      :target="updating"
      :key="updating?.ID || editing?.ID || 'add'"
      @update-existing="(id) => { updating = apps.find(a => a.AppID === id && a.Kind === 'local'); if (updating) adding = false; }"
      @close="
        adding = false;
        editing = undefined;
        updating = undefined;
      "
      @installed="installed"
    />
  </div>
</template>

<style scoped>
.standalone-view :deep(iframe) { display: block; height: 100dvh; }
</style>
