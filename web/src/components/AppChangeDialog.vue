<script setup lang="ts">
import { NModal, NInput, NButton, NFormItem, NSwitch, NAlert } from "naive-ui";
import { t, errorText } from "../locales";
import type { Card } from "../api/types";
defineProps<{ editing?: Card; removing: boolean; busy: boolean; error?: string }>();
defineEmits(["cancel", "confirm"]);
const newName = defineModel<string>({ required: true });
const compatible = defineModel<boolean>("compatible", { required: true });
const networkEnabled = defineModel<boolean>("networkEnabled", { required: true });
const networkOrigins = defineModel<string>("networkOrigins", { required: true });
</script>
<template>
  <NModal
    :show="!!editing && (removing || editing.Kind !== 'online')"
    preset="card"
    :title="
      removing
        ? editing?.Kind === 'online'
          ? t('removeSite')
          : t('removeApp')
        : t('editLocalApp')
    "
    style="width: min(420px, 94vw)"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    :closable="!busy"
    @close="$emit('cancel')"
    @update:show="
      (v) => {
        if (!v && !busy) $emit('cancel');
      }
    "
  >
    <p v-if="removing">
      {{
        t(editing?.Kind === "online" ? "siteQuestion" : "question", {
          name: editing?.Name,
        })
      }}
    </p>
    <template v-else>
      <NFormItem :label="t('appName')">
        <NInput v-model:value="newName" :maxlength="64" :disabled="busy"
          :placeholder="t('appName')" @keyup.enter="!busy && newName.trim() && $emit('confirm')" />
      </NFormItem>
      <NFormItem v-if="editing?.Kind === 'local' && !editing.Frame?.custom" :label="t('localPackageCompat')">
        <NSwitch v-model:value="compatible" :disabled="busy" :aria-label="t('localPackageCompat')" />
      </NFormItem>
      <p v-if="!editing?.Frame?.custom">{{ t("localPackageCompatHint") }}</p>
      <NFormItem :label="t('networkRelay')">
        <NSwitch v-model:value="networkEnabled" :disabled="busy" :aria-label="t('networkRelay')" />
      </NFormItem>
      <NFormItem :label="t('networkOrigins')">
        <NInput v-model:value="networkOrigins" type="textarea" :maxlength="3000"
          :input-props="{ 'aria-label': t('networkOrigins') }" :disabled="busy"
          placeholder="api.example.com&#10;http://192.168.1.20:8080" />
      </NFormItem>
      <p>{{ t("networkOriginsHint") }}</p>
      <NAlert type="info">{{ t("packageReloadHint") }}</NAlert>
    </template>
    <NAlert v-if="error" type="error" role="alert">{{ errorText(error) }}</NAlert>
    <template #footer
      ><footer>
        <NButton :disabled="busy" @click="$emit('cancel')">{{
          t("cancel")
        }}</NButton
        ><NButton
          :type="removing ? 'error' : 'primary'"
          :loading="busy"
          :disabled="!removing && !newName.trim()"
          @click="$emit('confirm')"
          >{{
            removing
              ? editing?.Kind === "online"
                ? t("removeSite")
                : t("confirm")
              : t("save")
          }}</NButton
        >
      </footer></template
    >
  </NModal>
</template>
