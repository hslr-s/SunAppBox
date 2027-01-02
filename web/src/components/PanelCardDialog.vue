<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { NAlert, NButton, NFormItem, NModal, NSelect } from "naive-ui";
import { request, type Card } from "../api/client";
import { errorText, t } from "../locales";
import { useSuccess } from "../composables/useSuccess";

const props = defineProps<{ app: Card }>();
const emit = defineEmits<{ close: [] }>();
const busy = ref(false), error = ref("");
const options = ref<{label: string; value: number}[]>([]);
const group = ref<number | null>(null);
const origin = ref("");
let connection = "";
const groupKey = "appbox.panel.lastGroup";
const sizeKey = "appbox.panel.cardSize";
const sizes = ["1x1", "1x2", "2x2"] as const;
type CardSize = typeof sizes[number];
function preferredSize(): CardSize {
  try {
    const saved = localStorage.getItem(sizeKey);
    return sizes.find(size => size === saved) ?? "1x1";
  } catch { return "1x1"; }
}
const cardSize = ref<CardSize>(preferredSize());
const sizeOptions = sizes.map(value => ({ label: value.replace("x", " × "), value }));
const router = useRouter();
const success = useSuccess();

async function run(task: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try { await task(); } catch (err) { error.value = (err as Error).message; }
  finally { busy.value = false; }
}
onMounted(() => run(async () => {
  const panel = await request<{configured: boolean; allowed: boolean; apiOrigin: string; panelOrigin: string}>("panel");
  if (!panel.configured) throw new Error("panelSetupNeeded");
  if (!panel.allowed) throw new Error("panelAllowNeeded");
  origin.value = panel.panelOrigin;
  connection = JSON.stringify([panel.apiOrigin, panel.panelOrigin]);
  const groups = await request<{id: number; title: string}[]>("panel/groups");
  options.value = groups.map(item => ({label: item.title, value: item.id}));
  group.value = options.value[0]?.value ?? null;
  try {
    const saved = JSON.parse(localStorage.getItem(groupKey) ?? "null");
    if (saved?.connection === connection && options.value.some(item => item.value === saved.id)) {
      group.value = saved.id;
    }
  } catch { /* Optional preference. */ }
}));
function save() {
  if (group.value === null) return;
  void run(async () => {
    const result = await request<{ existing: boolean }>("panel/cards", "POST",
      { appId: props.app.ID, group: group.value, origin: origin.value, cardSize: cardSize.value });
    if (!result.existing) {
      try {
        localStorage.setItem(sizeKey, cardSize.value);
        localStorage.setItem(groupKey, JSON.stringify({ connection, id: group.value }));
      } catch { /* Optional preference. */ }
    }
    success(t(result.existing ? "panelExisting" : "panelAdded"));
    emit("close");
  });
}
function settings() { emit("close"); void router.push("/settings"); }
</script>
<template>
  <NModal show preset="card" :title="t('panelAdd') + ' · ' + app.Name"
    style="width: min(460px, calc(100vw - 24px))"
    :closable="!busy" :mask-closable="!busy" :close-on-esc="!busy"
    @update:show="!$event && emit('close')">
    <NAlert v-if="error" type="warning">{{ errorText(error) }}</NAlert>
    <template v-if="origin">
      <p>{{ origin }}</p>
      <NSelect v-model:value="group" :options="options" :placeholder="t('panelGroup')" :disabled="busy" />
      <NFormItem :label="t('panelCardSize')" style="margin-top: 12px">
        <NSelect v-model:value="cardSize" :options="sizeOptions" :disabled="busy" />
      </NFormItem>
      <p v-if="!app.IconID && (!app.Icon?.trim() || Array.from(app.Icon.trim()).length > 8)">
        {{ t("panelIconInitial") }}
      </p>
    </template>
    <template #footer>
      <footer>
        <NButton :disabled="busy" @click="emit('close')">{{ t("cancel") }}</NButton>
        <NButton v-if="['panelSetupNeeded','panelAllowNeeded'].includes(error)" @click="settings">{{ t("settings") }}</NButton>
        <NButton v-else type="primary" :loading="busy" :disabled="group === null" @click="save">{{ t("panelAdd") }}</NButton>
      </footer>
    </template>
  </NModal>
</template>
