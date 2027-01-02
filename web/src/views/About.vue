<script setup lang="ts">
import { NButton, NCard, NTag } from "naive-ui";
import { computed } from "vue";
import Icon from "../Icon.vue";
import { locale, t } from "../locales";
import type { VersionInfo } from "../api/types";

const props = defineProps<{ version?: VersionInfo; checking: boolean; failed: boolean }>();
defineEmits<{ check: [] }>();

const state = computed(() => {
  const info = props.version;
  if (props.failed || info?.status === "unavailable") return "versionUnavailable";
  if (!info) return props.checking ? "versionChecking" : "versionUnavailable";
  if (info.updateAvailable) return "versionUpdate";
  if (info.status === "no-release") return "versionNoRelease";
  return info.current === "devel" ? "versionDevelopment" : "versionUpToDate";
});
const checkedAt = computed(() => props.version?.checkedAt
  ? new Intl.DateTimeFormat(locale.value, { dateStyle: "medium", timeStyle: "short" }).format(new Date(props.version.checkedAt))
  : "");
</script>

<template>
  <section class="about">
    <header><h1>{{ t("about") }}</h1></header>
    <NCard :title="t('versionTitle')">
      <dl>
        <dt>{{ t("versionCurrent") }}</dt>
        <dd>{{ version?.current === "devel" ? t("versionDevelopment") : version?.current || "—" }}</dd>
        <dt>{{ t("versionLatest") }}</dt>
        <dd>{{ version?.latest || "—" }}</dd>
        <template v-if="checkedAt">
          <dt>{{ t("versionCheckedAt") }}</dt>
          <dd>{{ checkedAt }}</dd>
        </template>
      </dl>
      <div class="actions">
        <NTag :type="version?.updateAvailable ? 'warning' : 'default'" role="status">{{ t(state) }}</NTag>
        <NButton :loading="checking" :disabled="checking" @click="$emit('check')">{{ t("versionCheck") }}</NButton>
      </div>
      <div class="links" v-if="version">
        <NButton tag="a" :href="version.projectUrl" target="_blank" rel="noopener noreferrer" secondary>
          <template #icon><Icon name="external" /></template>{{ t("versionProject") }}
        </NButton>
        <NButton tag="a" :href="version.guideUrl" target="_blank" rel="noopener noreferrer" secondary>
          <template #icon><Icon name="external" /></template>{{ t("versionGuide") }}
        </NButton>
      </div>
    </NCard>
  </section>
</template>

<style scoped>
.about { max-width: 720px; }
dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 8px 16px; }
dt { color: var(--muted); }
dd { margin: 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.actions, .links { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-top: 16px; }
</style>
