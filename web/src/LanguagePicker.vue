<script setup lang="ts">
import { languages, locale, t } from "./locales";
</script>
<template>
  <label class="language" :title="t('language')">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="9" />
      <ellipse cx="12" cy="12" rx="4" ry="9" />
      <path d="M3 12h18" />
    </svg>
    <select v-model="locale" :aria-label="t('language')" data-testid="language">
      <option v-for="(value, code) in languages" :key="code" :value="code">
        {{ value.name }}
      </option>
    </select>
  </label>
</template>
