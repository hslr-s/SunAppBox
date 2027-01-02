<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { NAlert, NButton, NCard, NForm, NFormItem, NInput } from "naive-ui";
import { request } from "../api/client";
import type { FooterConfig } from "../api/types";
import { useSuccess } from "../composables/useSuccess";
import { errorText, t } from "../locales";

const props = defineProps<{ config?: FooterConfig; loading: boolean }>();
const emit = defineEmits<{ saved: [config: FooterConfig]; retry: [] }>();
const text = ref("");
const url = ref("");
const error = ref("");
const busy = ref(false);
const success = useSuccess();
const dirty = computed(() => text.value !== props.config?.text || url.value !== props.config?.url);

watch(() => props.config, (config) => {
  if (!config) return;
  text.value = config.text;
  url.value = config.url;
}, { immediate: true });

async function save(clear = false) {
  if (!props.config || busy.value) return;
  error.value = "";
  busy.value = true;
  try {
    const config = await request<FooterConfig>("footer", "PUT", {
      text: clear ? "" : text.value,
      url: clear ? "" : url.value,
    });
    emit("saved", config);
    success(t("footerSaved"));
  } catch (err) {
    error.value = (err as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section class="footer-settings" :aria-label="t('footerSettings')">
    <h2>{{ t("footerSettings") }}</h2>
    <NCard>
      <p>{{ t("footerHint") }}</p>
      <NForm v-if="config" @submit.prevent="save()">
        <NFormItem :label="t('footerText')">
          <NInput v-model:value="text" :disabled="busy"
            :input-props="{ 'aria-label': t('footerText') }" />
        </NFormItem>
        <NFormItem :label="t('footerLink')">
          <NInput v-model:value="url" :maxlength="2048" :disabled="busy"
            :input-props="{ 'aria-label': t('footerLink'), inputmode: 'url' }" />
        </NFormItem>
        <NAlert v-if="error" type="error" role="alert">{{ errorText(error) }}</NAlert>
        <div class="footer-actions">
          <NButton type="primary" attr-type="submit" :loading="busy" :disabled="!dirty">
            {{ t("save") }}
          </NButton>
          <NButton :disabled="busy || (!config.text && !text && !url)" @click="save(true)">
            {{ t("footerClear") }}
          </NButton>
        </div>
      </NForm>
      <NButton v-else :loading="loading" @click="emit('retry')">{{ t("footerReload") }}</NButton>
    </NCard>
  </section>
</template>

<style scoped>
.footer-settings { margin-top: 24px; max-width: 760px; }
.footer-settings p { margin-top: 0; }
.footer-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
</style>
