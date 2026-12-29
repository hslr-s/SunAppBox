<script setup lang="ts">
import type DeskMenu from "./DeskMenu.vue";
import { t } from "./locales";
import { NButton } from "naive-ui";
defineProps<{ manager: InstanceType<typeof DeskMenu>; opened: number }>();
defineEmits(["select"]);
</script>
<template>
  <div class="desk-list">
    <NButton
      v-for="desk in manager.current
        ? manager.list
        : [undefined, ...manager.list]"
      :key="desk?.ID || 0"
      quaternary
      :title="desk?.Name || t('draft')"
      :disabled="manager.busy"
      :aria-current="manager.current?.ID === desk?.ID ? 'true' : undefined"
      @click="
        manager.select(desk);
        $emit('select');
      "
    >
      <span>{{ desk?.Name || t("draft") }}</span>
      <i
        v-if="manager.current?.ID === desk?.ID && manager.dirty"
        class="dirty-dot"
        :title="t('dirty')"
        :aria-label="t('dirty')"
      ></i>
      <small>{{
        manager.current?.ID === desk?.ID ? opened : desk?.Layout.IDs.length
      }}</small>
    </NButton>
  </div>
</template>
<style scoped>
.desk-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 3px;
  max-height: 60dvh;
  overflow: auto;
}
.desk-list :deep(.n-button:hover) {
  background: color-mix(in srgb, var(--soft) 55%, transparent);
}
.desk-list :deep(.n-button[aria-current="true"]),
.desk-list :deep(.n-button[aria-current="true"]:hover) {
  background: var(--soft);
  color: var(--accent);
}
.desk-list :deep(.n-button__content) {
  width: 100%;
  gap: 6px;
  font-size: 13px;
}
span {
  overflow: hidden;
  text-overflow: ellipsis;
}
small {
  margin-left: auto;
  letter-spacing: normal;
}
</style>
