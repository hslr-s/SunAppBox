<script setup lang="ts">
import { useSuccess } from "../composables/useSuccess";
import { computed, onMounted, ref } from "vue";
import {
  NAlert,
  NButton,
  NCard,
  NInput,
  NSwitch,
  NTag,
} from "naive-ui";
import AccountSettings from "./AccountSettings.vue";
import PanelSettings from "../components/PanelSettings.vue";
import CommunitySettings from "../components/CommunitySettings.vue";
import FooterSettings from "../components/FooterSettings.vue";
import type { FooterConfig } from "../api/types";

defineProps<{ footer?: FooterConfig; footerLoading: boolean }>();
const emit = defineEmits<{ footerSaved: [config: FooterConfig]; footerRetry: [] }>();
import Icon from "../Icon.vue";
import { t, errorText } from "../locales";
import { request, type EmbedConfig } from "../api/client";

const enabled = ref(false);
const origins = ref<string[]>([]);
const draft = ref("");
const original = ref("");
const snapshot = computed(() => JSON.stringify([enabled.value, origins.value]));
const dirty = computed(() => original.value && (draft.value.trim() || original.value !== snapshot.value));
const loading = ref(false);
const busy = ref(false);
const error = ref("");
const success = useSuccess();

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const cfg = await request<EmbedConfig>("embed");
    enabled.value = cfg.enabled;
    origins.value = cfg.origins || [];
    original.value = snapshot.value;
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);

// Check the raw authority first: URL alone silently strips paths and rewrites short IPs.
function normalizeOrigin(value: string) {
  const raw = value.trim();
  const parts = /^(https?):\/\/(\[[a-f0-9:.]+\]|[a-z0-9.-]+)(?::([1-9]\d{0,4}))?$/i.exec(raw);
  if (!parts || raw.length > 253 || Number(parts[3]) > 65535) return;
  const host = parts[2].toLowerCase();
  if (!host.startsWith("[") && host.split(".").some(
    (part) => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(part),
  )) return;
  try {
    const url = new URL(raw);
    if (!host.startsWith("[") && url.hostname !== host) return;
    return url.origin;
  } catch {
    return;
  }
}
function addOrigin() {
  if (busy.value || loading.value) return false;
  const origin = normalizeOrigin(draft.value);
  if (!origin || origins.value.length >= 20 ||
      origins.value.some(item => normalizeOrigin(item) === origin)) {
    error.value = "embedInvalidOrigin";
    return false;
  }
  origins.value = [...origins.value, origin];
  draft.value = "";
  error.value = "";
  return true;
}
function removeOrigin(index: number) {
  origins.value = origins.value.filter((_, i) => i !== index);
  error.value = "";
}
async function save() {
  if (busy.value || loading.value) return;
  if (draft.value.trim() && !addOrigin()) return;
  if (enabled.value && !origins.value.length) {
    error.value = "embedNeedOrigin";
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    const cfg = await request<EmbedConfig>("embed", "PUT", {
      enabled: enabled.value,
      origins: origins.value,
    });
    enabled.value = cfg.enabled;
    origins.value = cfg.origins || [];
    original.value = snapshot.value;
    success(t("embedSaved"));
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <header>
    <div class="library-heading">
      <h1>{{ t("settings") }}</h1>
    </div>
    <RouterLink to="/about">{{ t("about") }}</RouterLink>
  </header>
  <section :aria-label="t('embedSettings')">
    <div class="library-heading">
      <h2>{{ t("embedSettings") }}</h2>
      <NTag v-if="dirty" type="warning" size="small">{{ t("dirty") }}</NTag>
      <NTag size="small" :type="enabled ? 'warning' : 'default'" secondary>
        {{ enabled ? t("embedStatusOn") : t("embedStatusOff") }}
      </NTag>
      <span>{{ t("embedOriginCount", { count: origins.length }) }}</span>
    </div>

  <NAlert class="embed-risk" type="warning" :show-icon="false">
    <ul>
      <li>{{ t("frameDanger") }}</li>
      <li>{{ t("frameLimit") }}</li>
    </ul>
    <details>
      <summary>{{ t("frameDetails") }}</summary>
      <p>{{ t("embedRisk") }}</p>
      <p>{{ t("embedCookieNote") }}</p>
    </details>
  </NAlert>

  <NAlert v-if="error && error !== 'embedInvalidOrigin'" class="embed-error" type="error" closable @close="error = ''">
    {{ errorText(error) }}
  </NAlert>

  <NCard class="embed-card">
    <div class="embed-toggle">
      <div>
        <strong>{{ t("embedSwitch") }}</strong>
        <p>{{ t("embedEffective") }}</p>
      </div>
      <NSwitch v-model:value="enabled" :disabled="loading || busy" />
    </div>

    <div class="embed-origins">
      <div class="embed-label">
        <strong>{{ t("embedOrigins") }}</strong>
      </div>
      <div class="embed-add">
        <NInput
          v-model:value="draft"
          :placeholder="t('embedOriginPlaceholder')"
          :disabled="loading || busy"
          :status="error === 'embedInvalidOrigin' ? 'error' : undefined"
          @update:value="error = ''"
          @keyup.enter="addOrigin"
        />
        <NButton :disabled="busy || loading || !draft.trim()" @click="addOrigin">
          <template #icon><Icon name="add" /></template>{{ t("embedAdd") }}
        </NButton>
      </div>
      <NAlert v-if="error === 'embedInvalidOrigin'" role="alert" type="error">
        {{ t("embedInvalidOrigin") }}
      </NAlert>
      <p class="embed-hint">{{ t("embedOriginHint") }}</p>
      <div v-if="origins.length" class="embed-list">
        <NTag
          v-for="(origin, index) in origins"
          :key="origin"
          :closable="!busy && !loading"
          size="medium"
          type="warning"
          secondary
          @close="removeOrigin(index)"
        >
          {{ origin }}
        </NTag>
      </div>
      <p v-else class="embed-empty">{{ t("embedEmpty") }}</p>
    </div>


    <div class="page-actions">
      <NButton  :type="dirty ? 'primary' : 'default'" :loading="busy" :disabled="loading" @click="save">
        <template #icon><Icon name="save" /></template>{{ t("embedSave") }}
      </NButton>
    </div>
  </NCard>
  </section>
  <FooterSettings :config="footer" :loading="footerLoading"
    @saved="emit('footerSaved', $event)" @retry="emit('footerRetry')" />
  <PanelSettings :embed-dirty="!!dirty" @allowed="load" />
  <CommunitySettings />
  <AccountSettings />
</template>
<style scoped>
.embed-risk ul { margin: 0; padding-inline-start: 18px; }
.embed-risk summary { cursor: pointer; padding-top: 4px; font-weight: 600; }
@media (max-width: 640px) {
  .embed-risk { font-size: 13px; line-height: 1.45; }
  .embed-card :deep(.n-card__content) { padding: 12px; }
  .embed-add .n-input { min-width: 0; }
}
.embed-risk,
.embed-error {
  margin-bottom: 14px;
}
.embed-card {
  max-width: 760px;
}
.embed-toggle {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--line);
}
.embed-toggle strong,
.embed-label strong {
  font-size: 15px;
}
.embed-toggle p,
.embed-hint,
.embed-note {
  margin: 6px 0 0;
  font-size: 13px;
  color: var(--muted);
  line-height: 1.6;
}
.embed-origins {
  padding-top: 16px;
}
.embed-add {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
.embed-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
}
.embed-empty,
.embed-note {
  font-size: 13px;
  color: var(--muted);
}
.embed-empty {
  margin: 12px 0 0;
}
.embed-note {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--line);
}
</style>
