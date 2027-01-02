<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { NAlert, NButton, NCard, NFormItem, NInput, NSelect, NSpace, NSwitch } from "naive-ui";
import { request } from "../api/client";
import { useSuccess } from "../composables/useSuccess";
import { t } from "../locales";

type Settings = { catalogUrl: string; acceleratorUrl: string };
const official = "https://sunappbox.github.io/store/catalog.json";
const source = ref("official");
const catalog = ref("");
const acceleratorEnabled = ref(false);
const accelerator = ref("");
const busy = ref(false);
const loaded = ref(false);
const error = ref("");
const success = useSuccess();
const choices = computed(() => [
  { value: "official", label: t("storeOfficial") },
  { value: "custom", label: t("storeCustom") },
]);

async function sync(method = "GET") {
  busy.value = true;
  error.value = "";
  try {
    const cfg = await request<Settings>("community/settings", method, method === "PUT" ? {
      catalogUrl: source.value === "official" ? official : catalog.value,
      acceleratorUrl: acceleratorEnabled.value ? accelerator.value : "",
    } : undefined);
    source.value = cfg.catalogUrl === official ? "official" : "custom";
    catalog.value = source.value === "official" ? "" : cfg.catalogUrl;
    acceleratorEnabled.value = !!cfg.acceleratorUrl;
    accelerator.value = cfg.acceleratorUrl;
    loaded.value = true;
    if (method !== "GET") success(t("storeSaved"));
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = false;
  }
}
onMounted(() => void sync());
</script>

<template>
  <section :aria-label="t('store')">
    <div class="library-heading"><h2>{{ t("store") }}</h2></div>
    <NCard class="store-settings-card">
      <NAlert v-if="error" type="error">
        {{ t(error === "storeInvalidURL" ? "storeInvalidURL" : "storeError") }}
      </NAlert>
      <template v-if="loaded">
        <NFormItem :label="t('storeCatalogSource')">
          <NSelect v-model:value="source" :options="choices" :aria-label="t('storeCatalogSource')" :disabled="busy" />
        </NFormItem>
        <NFormItem :label="t('storeCatalogURL')">
          <NInput v-if="source === 'official'" :value="official" readonly :input-props="{ 'aria-label': t('storeCatalogURL') }" />
          <NInput v-else v-model:value="catalog" :disabled="busy" :input-props="{ 'aria-label': t('storeCatalogURL') }" />
        </NFormItem>
        <NFormItem :label="t('storeAcceleration')">
          <NSwitch v-model:value="acceleratorEnabled" :aria-label="t('storeAcceleration')" :disabled="busy" />
        </NFormItem>
        <NFormItem v-if="acceleratorEnabled" :label="t('storeAcceleratorURL')">
          <NInput v-model:value="accelerator" :disabled="busy" :input-props="{ 'aria-label': t('storeAcceleratorURL') }" />
        </NFormItem>
        <NSpace>
          <NButton type="primary" :disabled="busy || (source === 'custom' && !catalog.trim()) || (acceleratorEnabled && !accelerator.trim())" @click="sync('PUT')">
            {{ t("save") }}
          </NButton>
          <NButton :disabled="busy" @click="sync('DELETE')">{{ t("storeReset") }}</NButton>
        </NSpace>
      </template>
      <NButton v-else :loading="busy" @click="sync()">{{ t("storeRefresh") }}</NButton>
    </NCard>
  </section>
</template>

<style scoped>
.store-settings-card { max-width: 760px; }
.store-settings-card .n-alert { margin-bottom: 14px; }
</style>
