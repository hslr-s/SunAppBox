<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { NAlert, NButton, NCard, NEmpty, NInput, NModal, NSpace, NSpin, NTag, NEllipsis, useMessage } from "naive-ui";
import { request } from "../api/client";
import { t } from "../locales";

type Entry = {
  appId: string;
  name: string;
  author: string;
  description: string;
  version: string;
  url: string;
  sha256: string;
  iconUrl?: string;
  iconPath?: string;
  official?: boolean;
  installationId?: string;
  installedVersion?: string;
  updatable: boolean;
};
type Index = { apps: Entry[]; cached: boolean; stale: boolean };
const emit = defineEmits<{ installed: [] }>();
const pending = ref<Entry>();
const message = useMessage();
const index = ref<Index>();
const selected = ref<Entry>();
const query = ref("");
const loading = ref(false);
const installing = ref(false);
const error = ref(false);
const failedIcons = ref(new Set<string>());
function iconSource(app: Entry) {
  const local = app.iconPath ? app.iconPath + "?v=" + encodeURIComponent(app.version) : "";
  return local && !failedIcons.value.has(local) ? local : (app.iconUrl ?? "");
}
function markIconFailed(app: Entry) {
  failedIcons.value.add(iconSource(app));
}
const detailStyle = { width: "min(720px, calc(100vw - 24px))" };
const entries = computed(() => {
  const q = query.value.trim().toLowerCase();
  return (index.value?.apps ?? []).filter(app =>
    [app.name, app.appId, app.author, app.description].some(value => value.toLowerCase().includes(q)),
  );
});

function repository(app: Entry) {
  const url = new URL(app.url);
  return url.protocol === "https:" && url.hostname === "github.com"
    ? "https://github.com" + url.pathname.split("/").slice(0, 3).join("/")
    : undefined;
}

async function load(refresh = false) {
  if (loading.value) return;
  loading.value = true;
  error.value = false;
  try {
    const next = await request<Index>(refresh ? "community/refresh" : "community", refresh ? "POST" : "GET");
    failedIcons.value.clear();
    index.value = next;
    if (selected.value) selected.value = next.apps.find(app => app.appId === selected.value?.appId);
  } catch {
    error.value = true;
  } finally {
    loading.value = false;
  }
}

async function install() {
  const app = pending.value;
  if (!app || installing.value) return false;
  installing.value = true;
  try {
    const result = await request<{ warnings?: string[] }>("community/install", "POST", {
      appId: app.appId,
      sha256: app.sha256,
      installationId: app.installationId,
      previousVersion: app.installedVersion,
      trusted: true,
    });
    emit("installed");
    await load();
    if (result?.warnings?.includes("NEWER_MANIFEST_MINOR")) {
      message.warning(t("newerManifestMinor"), { duration: 6000 });
    }
  } catch (error) {
    const code = (error as Error).message;
    if (code === "storeChanged") await load(true);
    message.error(t(code === "storeChanged" || code === "storeDownload" || code === "storeIntegrity" || code === "unsupportedManifestVersion" ? code : "storeError"));
  } finally {
    installing.value = false;
    pending.value = undefined;
  }
  return true;
}

let timer: number | undefined;
onMounted(() => {
  void load();
  timer = window.setInterval(() => void load(), 60 * 60 * 1000);
});
onUnmounted(() => window.clearInterval(timer));
</script>

<template>
  <section class="community-store">
    <h1>{{ t("store") }}</h1>
    <NAlert type="warning" class="store-notice">{{ t("storeWarning") }}</NAlert>
    <NSpace class="store-tools">
      <NInput v-model:value="query" clearable :placeholder="t('storeSearch')" :aria-label="t('storeSearch')" />
      <NButton :loading="loading" :disabled="installing" @click="load(true)">{{ t("storeRefresh") }}</NButton>
    </NSpace>
    <NAlert v-if="error || index?.stale" type="warning" class="store-notice">{{ t(index?.cached ? "storeStale" : "storeUnavailable") }}</NAlert>
    <NSpin v-if="loading && !index" />
    <NEmpty v-else-if="index?.cached && !entries.length" :description="t(index.apps.length ? 'storeEmpty' : 'storeNoApps')" />
    <div v-else class="store-grid">
      <NCard v-for="app in entries" :key="app.appId" class="store-card" size="small">
        <template #header>
          <div class="store-app-heading">
            <span class="store-app-icon" aria-hidden="true">
              <img v-if="iconSource(app) && !failedIcons.has(iconSource(app))" :src="iconSource(app)"
                alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer"
                @error="markIconFailed(app)" />
              <template v-else>{{ Array.from(app.name)[0] }}</template>
            </span>
            <NEllipsis class="store-app-name">{{ app.name }}</NEllipsis>
          </div>
        </template>
        <dl class="store-app-meta">
          <dt>{{ t("storeAppID") }}</dt>
          <dd><NEllipsis>{{ app.appId }}</NEllipsis></dd>
          <dt>{{ t("storeAuthor") }}</dt>
          <dd><NEllipsis>{{ app.author }}</NEllipsis></dd>
        </dl>
        <NSpace size="small">
          <NTag v-if="app.official === true" size="small" type="success" secondary>{{ t("storeOfficialBadge") }}</NTag>
          <NTag size="small">{{ app.version }}</NTag>
          <NTag size="small" :type="app.installationId ? 'success' : 'default'">
            {{ app.installationId ? t('storeInstalled') + ' ' + app.installedVersion : t('storeNotInstalled') }}
          </NTag>
        </NSpace>
        <p class="store-description">{{ app.description }}</p>
        <template #action>
          <NButton secondary size="small" @click="selected = app">{{ t("storeDetails") }}</NButton>
        </template>
      </NCard>
    </div>
    <NModal :show="!!selected" preset="card" :title="selected?.name" class="store-modal" :style="detailStyle"
      @update:show="(value) => { if (!value) selected = undefined; }">
      <div v-if="selected" class="store-detail-body">
        <p>{{ selected.description }}</p>
        <p>{{ selected.appId }} · {{ selected.author }} · {{ selected.version }}</p>
        <p>{{ selected.installationId ? t('storeInstalled') + ' ' + selected.installedVersion : t('storeNotInstalled') }}</p>
        <a v-if="repository(selected)" :href="repository(selected)" target="_blank" rel="noopener noreferrer">{{ t("storeSource") }}</a>
        <template v-if="!selected.installationId || selected.updatable">
          <div class="store-action">
            <NButton type="primary" :loading="installing" :disabled="loading" @click="pending = selected">
              {{ t(selected.updatable ? "storeUpdate" : "storeInstall") }}
            </NButton>
          </div>
        </template>
      </div>
    </NModal>
    <NModal :show="!!pending" preset="dialog" type="warning"
      :title="pending ? t(pending.updatable ? 'storeUpdate' : 'storeInstall') + ' · ' + pending.name + ' ' + pending.version : ''"
      :positive-text="t('storeContinue')" :negative-text="t('cancel')" :loading="installing"
      :closable="!installing" :close-on-esc="!installing" :mask-closable="!installing"
      @positive-click="install" @update:show="(value) => { if (!value && !installing) pending = undefined; }">
      {{ t("storeWarning") }}
    </NModal>
  </section>
</template>

<style scoped>
.community-store { padding: clamp(12px, 3vw, 28px); overflow-wrap: anywhere; }
.store-tools, .store-notice { margin-block: 12px; }
.store-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 250px), 1fr)); gap: 14px; }
.store-description { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.store-detail-body { max-height: min(65dvh, 520px); overflow: auto; overflow-wrap: anywhere; }
.store-app-heading { display: flex; align-items: center; gap: 10px; min-width: 0; }
.store-app-name { min-width: 0; }
.store-app-meta {
  display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 3px 8px;
  margin: 0 0 10px; font-size: 12px;
}
.store-app-meta dt { color: var(--muted); }
.store-app-meta dd { margin: 0; min-width: 0; }
.store-app-icon {
  width: 42px; height: 42px; flex: 0 0 42px; display: grid; place-items: center;
  overflow: hidden; border-radius: 10px; color: var(--accent); background: var(--soft);
}
.store-app-icon img { display: block; width: 100%; height: 100%; object-fit: contain; }
.store-action { margin-top: 14px; }
</style>
