<script setup lang="ts">
import { ref, watch } from "vue";
import { NModal, NButton, NInput, NCheckbox, useMessage } from "naive-ui";
import { t, errorText } from "./locales";
import Icon from "./Icon.vue";
import { request } from "./api/client";

interface Principal {
  id: string;
  name: string;
  createdAt: number;
  tokens: { id: string; scopes: string[]; createdAt: number; expiresAt: number }[];
}
const emit = defineEmits(["close", "done"]);
const { show, principal } = defineProps<{
  show: boolean;
  principal?: Principal | null;
}>();
const name = ref(""),
  ttl = ref("30"),
  scopes = ref<string[]>([]),
  busy = ref(false);
const message = useMessage();

const options = [
  { key: "app:create", label: "apiScopeCreate" },
  { key: "app:update", label: "apiScopeUpdate" },
  { key: "app:read", label: "apiScopeRead" },
  { key: "app:package:update", label: "apiScopePackage" },
  { key: "app:compatibility:configure", label: "apiScopeCompatibility" },
  { key: "app:network:configure", label: "apiScopeNetwork" },
  { key: "app:delete", label: "apiScopeDelete" },
  { key: "icon:upload", label: "apiScopeIcon" },
];
watch(
  () => show,
  (v) => {
    if (v) {
      name.value = "";
      ttl.value = "30";
      scopes.value = [];
    }
  },
  { immediate: true },
);
async function create() {
  if ((!principal && !name.value.trim()) || busy.value) return;
  busy.value = true;
  try {
    const path = principal
      ? "principals/" + principal.id + "/tokens"
      : "principals";
    const res = await request<{ token: string }>(path, "POST", {
      ...(principal ? {} : { name: name.value.trim() }),
      scopes: scopes.value,
      ttlDays: Math.min(365, Math.max(1, Number(ttl.value) || 30)),
    });
    emit("done", res.token);
    emit("close");
  } catch (e) {
    message.error(errorText((e as Error).message));
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <NModal
    :show="show"
    preset="card"
    :title="principal ? t('apiAddToken') : t('apiCreate')"
    style="width: min(460px, 94vw); max-height: 88vh; overflow: auto"
    :mask-closable="!busy"
    @update:show="(v) => !v && !busy && emit('close')"
  >
    <div v-if="principal" class="principal-target">
      <Icon name="key" /><strong>{{ principal.name }}</strong>
    </div>
    <div v-else class="field">
      <label>{{ t("apiPrincipalName") }}</label>
      <NInput
        v-model:value="name"
        :maxlength="64"
        :placeholder="t('apiPrincipalName')"
      />
    </div>
    <div class="field">
      <label>{{ t("apiTTL") }}</label>
      <NInput v-model:value="ttl" :input-props="{ inputmode: 'numeric' }" />
    </div>
    <div class="field">
      <label>{{ t("apiScopes") }}</label>
      <div class="principal-scopes">
        <NCheckbox
          v-for="o in options"
          :key="o.key"
          :checked="scopes.includes(o.key)"
          @update:checked="
            (v) =>
              (scopes = v
                ? [...scopes, o.key]
                : scopes.filter((s) => s !== o.key))
          "
          >{{ t(o.label) }}</NCheckbox
        >
      </div>
    </div>
    <template #footer>
      <footer>
        <NButton :disabled="busy" @click="emit('close')">{{
          t("cancel")
        }}</NButton>
        <NButton
          type="primary"
          :loading="busy"
          :disabled="!principal && !name.trim()"
          @click="create"
          >{{ principal ? t("apiAddToken") : t("apiCreate") }}</NButton
        >
      </footer>
    </template>
  </NModal>
</template>
<style scoped>
.field {
  margin-top: 14px;
}
.field label {
  display: block;
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
  margin-bottom: 6px;
}
.principal-target {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--accent);
  font-size: 14px;
}
.principal-scopes {
  display: grid;
  gap: 6px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface);
}
</style>
