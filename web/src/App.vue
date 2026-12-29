<script setup lang="ts">
import { useSuccess } from "./composables/useSuccess";
import Icon from "./Icon.vue";
import { t, errorText } from "./locales";
import Login from "./views/Login.vue";
import AppChangeDialog from "./components/AppChangeDialog.vue";
import { useViewer } from "./composables/useViewer";
import { useSession } from "./composables/useSession";
import { NSkeleton, NModal, NButton, NAlert, useMessage } from "naive-ui";
import { collapsed } from "./preferences";
import AppFrame from "./AppFrame.vue";
import { siteUrl } from "./api/client";
import { ref, defineAsyncComponent, watchEffect } from "vue";
import { useRouter } from "vue-router";
import { request, type Card } from "./api/client";
const Library = defineAsyncComponent(() => import("./views/Library.vue"));
const Settings = defineAsyncComponent(() => import("./views/Settings.vue"));
const ApiTokens = defineAsyncComponent(() => import("./views/ApiTokens.vue"));
import Workspace from "./views/Workspace.vue";
const Sidebar = defineAsyncComponent(() => import("./Sidebar.vue"));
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
    else if (settingsView.value) page = t("settings");
    else if (!libraryView.value) page = t("workspace") + " / " + (desk.value?.manager?.current?.Name || t("draft"));
  }
  document.title = page + " · Sun-AppBox";
});
const focusOpened = (id: string) => desk.value?.focusOpened(id);
function open(id: string) {
  if (phone.value) {
    router.push({
      path: "/",
      query: { view: id },
      state: { fromLibrary: true },
    });
    return;
  }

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
    <div class="viewer-tools">
      <NButton quaternary :aria-label="t('library')" @click="leaveViewer"
        ><Icon name="back"
      /></NButton>
      <strong>{{ viewedApp?.Name }}</strong>
      <NButton
        v-if="viewedApp"
        quaternary
        tag="a"
        target="_blank"
        rel="noopener noreferrer"
        :aria-label="t('newWindow')"
        :href="
          viewedApp.Kind === 'online'
            ? siteUrl(viewedApp.URL) || undefined
            : '/workspace?app=' + encodeURIComponent(viewedApp.ID)
        "
        ><Icon name="external"
      /></NButton>
    </div>
    <AppFrame v-if="viewedApp" :key="viewedApp.ID" :a="viewedApp" />
    <NAlert v-else-if="!busy" type="warning">{{ t("missing") }}</NAlert>
  </section>
  <section v-if="logged && windowId && !phone">
    <iframe
      v-if="standalone && standalone.Kind !== 'online'"
      style="display: block; height: 100dvh"
      :title="standalone.Name"
      :src="standalone.URL"
      sandbox="allow-scripts"
      referrerpolicy="no-referrer"
    ></iframe>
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
      @logout="confirmLogout = true"
    />
    <main :class="{ 'compact-main': !libraryView && !pageView }">
      <Settings v-if="settingsView" />
      <ApiTokens v-if="apiView" />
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
        :focus-opened="focusOpened"
        @add="adding = true"
        @open="open"
        @change="change"
        @update-package="updating = $event"
        @close="opened = opened.filter((x) => x !== $event)"
      />
    </main>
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
