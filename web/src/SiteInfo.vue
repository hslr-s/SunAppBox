<script setup lang="ts">
import { ref } from "vue";
import { NTooltip, NButton } from "naive-ui";
import { t } from "./locales";
const show = ref(false);
</script>
<template>
  <NTooltip
    trigger="manual"
    :show="show"
    style="max-width: min(280px, 80vw)"
    :keep-alive-on-hover="false"
  >
    <template #trigger>
      <NButton
        class="site-info"
        style="color: #e07e19"
        quaternary
        circle
        size="small"
        :aria-label="t('thirdParty')"
        :aria-description="t('siteInfo')"
        @mouseenter="show = true"
        @mouseleave="show = false"
        @focus="show = true"
        @blur="show = false"
        @click.stop="show = true"
        @keydown.esc.stop="show = false"
      >
        <svg
          width="16"
          height="16"
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          aria-hidden="true"
        >
          <circle cx="10" cy="10" r="8" />
          <path d="M7.5 8a2.5 2.5 0 1 1 4 2Q10 11 10 12M10 13.5v1.5" />
        </svg>
      </NButton>
    </template>
    {{ t("thirdParty") }} · {{ t("siteInfo") }}
  </NTooltip>
</template>
