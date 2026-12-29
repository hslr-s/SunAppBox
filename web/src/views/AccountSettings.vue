<script setup lang="ts">
import { onMounted, ref } from "vue";
import { NAlert, NButton, NCard, NForm, NFormItem, NInput, useMessage } from "naive-ui";
import { request } from "../api/client";
import { t, errorText } from "../locales";

const user = ref("");
const originalUser = ref("");
const current = ref("");
const password = ref("");
const confirmation = ref("");
const error = ref("");
const ready = ref(false);
const busy = ref(false);
const message = useMessage();
const bytes = (value: string) => new TextEncoder().encode(value).length;

onMounted(async () => {
  try {
    user.value = originalUser.value = (await request<{ user: string }>("account")).user;
    ready.value = true;
  } catch (err) {
    error.value = (err as Error).message;
  }
});

async function save() {
  if (!ready.value || busy.value) return;
  error.value = "";
  if (!user.value.trim() || bytes(user.value) > 80) error.value = "accountNameRule";
  else if (password.value && (Array.from(password.value).length < 3 || bytes(password.value) > 72))
    error.value = "passwordRule";
  else if (password.value !== confirmation.value) error.value = "passwordMismatch";
  else if (user.value === originalUser.value && !password.value) error.value = "accountNoChange";
  if (error.value) return;
  busy.value = true;
  try {
    await request("account", "PUT", {
      user: user.value,
      currentPassword: current.value,
      password: password.value,
      confirmPassword: confirmation.value,
    });
    message.success(t("accountUpdated"), { duration: 6500 });
    window.dispatchEvent(new Event("expired"));
  } catch (err) {
    error.value = (err as Error).message;
  } finally {
    current.value = "";
    busy.value = false;
  }
}
</script>

<template>
  <section class="account-settings">
    <h2>{{ t("accountSecurity") }}</h2>
    <NCard>
      <p>{{ t("accountHint") }}</p>
      <NForm @submit.prevent="save">
        <NFormItem :label="t('username')">
          <NInput v-model:value="user" :input-props="{ autocomplete: 'username', 'aria-label': t('username') }" :disabled="!ready || busy" />
        </NFormItem>
        <NFormItem :label="t('currentPassword')">
          <NInput v-model:value="current" type="password" :input-props="{ autocomplete: 'current-password', 'aria-label': t('currentPassword') }" :disabled="!ready || busy" />
        </NFormItem>
        <NFormItem :label="t('newPassword')">
          <NInput v-model:value="password" type="password" :input-props="{ autocomplete: 'new-password', 'aria-label': t('newPassword') }" :disabled="!ready || busy" />
        </NFormItem>
        <NFormItem v-if="password || confirmation" :label="t('confirmPassword')">
          <NInput v-model:value="confirmation" type="password" :input-props="{ autocomplete: 'new-password', 'aria-label': t('confirmPassword') }" :disabled="!ready || busy" />
        </NFormItem>
        <NAlert v-if="error" type="error" role="alert">{{ errorText(error) }}</NAlert>
        <NButton class="account-save" attr-type="submit" type="primary" :loading="busy" :disabled="!ready || !current">
          {{ t("save") }}
        </NButton>
      </NForm>
    </NCard>
  </section>
</template>

<style scoped>
.account-settings { margin-top: 24px; max-width: 680px; }
.account-settings p { margin-top: 0; }
.account-save { margin-top: 12px; }
</style>
