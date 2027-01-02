<script setup lang="ts">
import { onMounted, ref } from "vue";
import { NAlert, NButton, NCard, NForm, NFormItem, NInput } from "naive-ui";
import { request } from "../api/client";
import { errorText, t } from "../locales";
import { useSuccess } from "../composables/useSuccess";

type Panel = { apiOrigin: string; panelOrigin: string; boxOrigin: string; configured: boolean; allowed: boolean };
const props = defineProps<{ embedDirty: boolean }>();
const emit = defineEmits<{ allowed: [] }>();
const saved = ref<Panel>();
const apiOrigin = ref(""), panelOrigin = ref(""), boxOrigin = ref(location.origin), token = ref("");
const busy = ref(false), error = ref("");
const success = useSuccess();
function apply(data: Panel) {
  saved.value = data;
  apiOrigin.value = data.apiOrigin;
  panelOrigin.value = data.panelOrigin;
  boxOrigin.value = data.boxOrigin || location.origin;
}
async function run(task: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try { await task(); } catch (err) { error.value = (err as Error).message; }
  finally { busy.value = false; }
}
onMounted(() => run(async () => apply(await request<Panel>("panel"))));
function save() {
  void run(async () => {
    const previous = saved.value;
    const updated = await request<Panel>("panel", "PUT", {
      apiOrigin: apiOrigin.value, panelOrigin: panelOrigin.value, boxOrigin: boxOrigin.value, token: token.value,
    });
    if (token.value.trim() || previous?.apiOrigin !== updated.apiOrigin || previous?.panelOrigin !== updated.panelOrigin) {
      try { localStorage.removeItem("appbox.panel.lastGroup"); } catch { /* Optional preference. */ }
    }
    apply(updated);
    token.value = "";
    success(t("panelSaved"));
  });
}
function test() {
  void run(async () => {
    await request("panel/test", "POST");
    success(t("panelTested"));
  });
}
function allow() {
  if (!saved.value || props.embedDirty) return;
  const origin = saved.value.panelOrigin;
  void run(async () => {
    saved.value = await request<Panel>("panel/allow-origin", "POST", { origin });
    emit("allowed");
    success(t("panelSaved"));
  });
}
</script>
<template>
  <section class="panel-settings" aria-labelledby="panel-settings-heading">
    <h2 id="panel-settings-heading">Sun-Panel</h2>
    <NCard>
      <NForm @submit.prevent="save">
        <NFormItem :label="t('panelAPIOrigin')">
          <NInput v-model:value="apiOrigin" :disabled="busy" placeholder="https://panel.example.org" />
        </NFormItem>
        <NFormItem :label="t('panelBrowserOrigin')">
          <NInput v-model:value="panelOrigin" :disabled="busy" :placeholder="apiOrigin" />
        </NFormItem>
        <NFormItem :label="t('panelBoxOrigin')">
          <NInput v-model:value="boxOrigin" :disabled="busy" />
        </NFormItem>
        <NFormItem label="OpenAPI V2 Token">
          <NInput v-model:value="token" type="password" autocomplete="new-password" :disabled="busy"
            :placeholder="saved?.configured ? t('panelTokenStored') : ''" />
        </NFormItem>
        <NAlert v-if="/^http:\/\//i.test(apiOrigin.trim())" type="warning">{{ t("panelInsecureHTTP") }}</NAlert>
        <NAlert v-if="error" type="error">{{ errorText(error) }}</NAlert>
        <NAlert v-if="saved?.configured && !saved.allowed" type="warning">
          {{ t("panelAllowNeeded") }} <bdi>{{ saved.panelOrigin }}</bdi>
          <div class="panel-actions">
            <NButton :disabled="busy || embedDirty" @click="allow">{{ t("panelAllow") }}</NButton>
            <span v-if="embedDirty">{{ t("dirty") }}</span>
          </div>
        </NAlert>
        <div class="panel-actions">
          <NButton type="primary" attr-type="submit" :loading="busy" :disabled="!saved || !apiOrigin || !boxOrigin">{{ t("save") }}</NButton>
          <NButton :disabled="busy || !saved?.configured" @click="test">{{ t("panelTest") }}</NButton>
        </div>
      </NForm>
    </NCard>
  </section>
</template>
<style scoped>
.panel-settings { margin-top: 24px; max-width: 760px; }
.panel-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; align-items: center; }
</style>
