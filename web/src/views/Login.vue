<script setup lang="ts">
import { ref } from "vue";
import { NButton, NForm, NFormItem, NInput } from "naive-ui";
import { brandName, t } from "../locales";
import LanguagePicker from "../LanguagePicker.vue";
import logo from "../assets/brand/A2-App-Desk.svg";
const props = defineProps<{ setup: boolean; busy: boolean }>();
const emit = defineEmits<{
  login: [user: string, password: string];
  invalid: [];
}>();
const user = ref(""),
  password = ref("");
function submit() {
  if (props.busy) return;
  if (
    Array.from(password.value).length < 3 ||
    new TextEncoder().encode(password.value).length > 72
  ) {
    emit("invalid");
    return;
  }
  emit("login", user.value.trim(), password.value);
}
</script>
<template>
  <NForm class="login panel" @submit.prevent="submit">
    <div class="login-brand">
      <img :src="logo"  :alt="brandName" /><LanguagePicker />
    </div>
    <h1>{{ setup ? t("setup") : t("signIn") }}</h1>
    <p>
      {{ setup ? t("first") : t("welcome") }}
    </p>
    <NFormItem :label="t('username')"
      ><NInput
        v-model:value="user"
        :maxlength="40"
        :placeholder="t('admin')"
        :input-props="{
          'aria-label': t('username'),
          autocomplete: 'username',
          required: true,
        }"
    /></NFormItem>
    <NFormItem :label="t('password')"
      ><NInput
        type="password"
        show-password-on="click"
        v-model:value="password"
        :placeholder="t(setup ? 'hint' : 'enterPassword')"
        :input-props="{
          'aria-label': t('password'),
          autocomplete: setup ? 'new-password' : 'current-password',
          required: true,
        }"
    /></NFormItem>
    <NButton attr-type="submit" type="primary" :loading="busy">{{
      setup ? t("create") : t("login")
    }}</NButton>
    <p class="login-note">{{ t("selfHosted") }}</p>
  </NForm>
</template>
<style scoped>
.login-note { margin: 14px 0 0; font-size: 12px; }
</style>
