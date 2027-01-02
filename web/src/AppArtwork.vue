<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { appIcon } from "./api/client";
const props = defineProps<{ iconId?: string; icon?: string; name: string }>();
const source = computed(() => appIcon(props.iconId));
const failed = ref(false);
watch(source, () => { failed.value = false; });
</script>
<template>
  <img v-if="source && !failed" :key="source" :src="source" alt="" @error="failed = true" />
  <template v-else>{{ icon || Array.from(name)[0] }}</template>
</template>
