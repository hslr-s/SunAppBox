<script setup lang="ts">
import { useSuccess } from "./composables/useSuccess";
import Icon from "./Icon.vue";
import { computed, nextTick, ref, watch, onBeforeUnmount } from "vue";
import { useRouter } from "vue-router";
import {
  NPopover,
  NTooltip,
  NButton,
  NModal,
  NInput,
  NAlert,
  useMessage,
} from "naive-ui";
import { t, errorText } from "./locales";
import { request } from "./api/client";
import { empty, type Layout, type Desk } from "./desks";
const layoutOpen = ref(false);
const showLayoutHelp = ref(!localStorage.getItem("appbox.layoutHelpDismissed"));
function dismissLayoutHelp() {
  showLayoutHelp.value = false;
  localStorage.setItem("appbox.layoutHelpDismissed", "1");
}

const props = defineProps<{
  phone: boolean;
  canLayout: boolean;
  fits: (id: number, ids: string[]) => boolean;
  layout: Layout;
  refresh: () => Promise<void>;
}>();
const emit = defineEmits<{
  activate: [next: Desk, previous?: Desk];
  remove: [];
  prune: [list: Desk[]];
  restore: [layout: Layout];
}>();
const success = useSuccess();
const toast = useMessage();
const current = ref<Desk>();
const baseline = ref(JSON.stringify({ ...props.layout, IDs: [], Max: "" }));
const dirty = computed(() => JSON.stringify(props.layout) !== baseline.value);
const list = ref<Desk[]>([]);
const savedLayout = ref<Layout>();
const mode = ref<
  "discardChanges" | "createDesk" | "copyDesk" | "rename" | "deleteDesk" | "unsaved" | "save"
>();
const name = ref(""),
  busy = ref(false),
  error = ref("");
const pending = ref<Desk>();
const targetDesk = ref<Desk>();
const label = computed(() => current.value?.Name || t("draft"));
function warn(e: BeforeUnloadEvent) {
  if (dirty.value) {
    e.preventDefault();
    e.returnValue = true;
  }
}
window.addEventListener("beforeunload", warn);
onBeforeUnmount(() => window.removeEventListener("beforeunload", warn));
const router = useRouter();
const options = ref(false);
const loaded = ref(false);
const path = computed(() =>
  current.value?.ID ? `/desk/${current.value.ID}` : "/workspace",
);
const vFocusFirst = {
  mounted(el: HTMLElement) {
    el.querySelector("button")?.focus({ preventScroll: true });
  },
};

watch(
  () => router.currentRoute.value.path,
  () => (options.value = false),
);
watch(
  () => props.phone,
  (phone) => {
    close();
    if (!phone && !loaded.value) run(loadList);
  },
  { immediate: true },
);
watch(
  [() => router.currentRoute.value.path, loaded],
  async ([p, isLoaded]) => {
    if (props.phone || !isLoaded) return;
    const match = /^\/desk\/(\d+)$/.exec(p);
    if (!match || current.value?.ID === Number(match[1])) return;
    await nextTick();
    if (busy.value) return;
    await run(() => activateByRoute(Number(match[1])));
  },
  { immediate: true },
);
async function restoreRoute() {
  if (props.phone || router.currentRoute.value.path === path.value) return;
  await router.replace(path.value);
}
function close() {
  options.value = false;
  mode.value = undefined;
  pending.value = undefined;
  targetDesk.value = undefined;
  error.value = "";
}
function cancel() {
  close();
  void restoreRoute();
}
async function run(task: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await task();
  } catch (e) {
    error.value = errorText((e as Error).message);
    if (!mode.value) toast.error(error.value);
  } finally {
    busy.value = false;
  }
}
async function loadList() {
  const data = await request<Desk[]>("desks");
  list.value = Array.isArray(data) ? data : [];
  emit("prune", list.value);
  loaded.value = true;
}
function showWorkspace() {
  if (!props.phone && router.currentRoute.value.path !== path.value)
    void router.push(path.value);
}
function select(d?: Desk) {
  if (busy.value) return;
  if (!d || current.value?.ID === d.ID) return showWorkspace();
  run(() => choose(d));
}
function saveCurrent() { if (dirty.value) run(save); }
function discardCurrent() {
  const layout = savedLayout.value ?? empty();
  emit("restore", JSON.parse(JSON.stringify(layout)));
  baseline.value = JSON.stringify(layout);
}
defineExpose({ list, current, busy, dirty, select, path, saveCurrent, discardCurrent, createDesk, contextAction });
function form(action: "copyDesk" | "rename" | "createDesk" | "save" | "deleteDesk", target?: Desk) {
  targetDesk.value = target;
  name.value = action === "rename" ? (target?.Name || label.value) : "";
  mode.value = action;
  error.value = "";
}
function createDesk() {
  if (!busy.value) form("createDesk");
}
function contextAction(action: string | number, target: Desk) {
  if (busy.value) return;
  const operation = String(action);
  if (!(operation === "rename" || operation === "copyDesk" || operation === "deleteDesk")) return;
  if (operation === "deleteDesk" && target.ID === current.value?.ID) {
    toast.warning(t("activeDeskProtected"));
    return;
  }
  form(operation, target);
}
async function write(Name: string, Layout: Layout, old?: Desk) {
  const saved = await request<Desk>("desks", old ? "PUT" : "POST", {
    ID: old?.ID || 0,
    Version: old?.Version || 0,
    Name,
    Layout,
  });
  const index = list.value.findIndex((item) => item.ID === saved.ID);
  if (index < 0) list.value.push(saved);
  else list.value[index] = saved;
  return saved;
}
function adopt(d: Desk) {
  savedLayout.value = JSON.parse(JSON.stringify(d.Layout));
  emit("activate", d, current.value);
  current.value = d;
  baseline.value = JSON.stringify(d.Layout);
  if (!props.phone && router.currentRoute.value.path !== path.value)
    void router.push(path.value);
}
async function switchTo(d: Desk) {
  if (!d.ID) d = await write(d.Name, empty());
  else {
    await loadList();
    const target = list.value.find((item) => item.ID === d.ID);
    if (!target) {
      close();
      toast.warning(t("deskConflict"));
      await restoreRoute();
      return;
    }
    d = target;
    await props.refresh();
  }
  if (!props.fits(d.ID, d.Layout.IDs)) {
    close();
    toast.warning(t("runtimeLimit"));
    await restoreRoute();
    return;
  }
  adopt(d);
  emit("restore", d.Layout);
  if (d.Missing) toast.warning(t("skipped"));
  close();
}
async function activateByRoute(id: number) {
  await loadList();
  const target = list.value.find((d) => d.ID === id);
  if (!target) {
    close();
    toast.warning(t("deskConflict"));
    await restoreRoute();
    return;
  }
  if (dirty.value) {
    pending.value = target;
    mode.value = "unsaved";
    return;
  }
  await switchTo(target);
}
async function choose(d: Desk) {
  if (dirty.value) {
    pending.value = d;
    mode.value = "unsaved";
  } else await switchTo(d);
}
async function save() {
  const old = current.value;
  if (!old && mode.value !== "save") {
    form("save");
    return;
  }
  const d = await write(old?.Name || name.value, props.layout, old);
  adopt(d);
  success(t("deskSaved"));
  const next = pending.value;
  close();
  if (next && next.ID !== d.ID) await switchTo(next);
}
async function submit() {
  const action = mode.value;
  if (action === "createDesk")
    return choose({ ID: 0, Version: 0, Name: name.value, Layout: empty() });
  if (action === "save") return save();
  if (action === "copyDesk") {
    const source = targetDesk.value?.Layout || props.layout;
    if (current.value && !props.fits(-1, source.IDs)) {
      error.value = t("runtimeLimit");
      return;
    }
    const wasDirty = dirty.value;
    const copied = await write(name.value, JSON.parse(JSON.stringify(source)));
    success(t("deskSaved"));
    close();
    if (wasDirty) {
      pending.value = copied;
      mode.value = "unsaved";
    } else await switchTo(copied);
    return;
  }
  if (action === "rename") {
    const target = targetDesk.value || current.value;
    if (target) {
      const saved = await write(name.value, target.Layout, target);
      if (current.value?.ID === target.ID) current.value = saved;
    }
  }
  if (action === "deleteDesk") {
    const target = targetDesk.value || current.value;
    if (!target) return;
    if (target.ID === current.value?.ID && dirty.value) {
      error.value = t("saveBeforeDeleteDesk");
      return;
    }
    await request("desks", "DELETE", {
      ID: target.ID,
      Version: target.Version,
    });
    list.value = list.value.filter((d) => d.ID !== target.ID);
    if (current.value?.ID === target.ID) {
      emit("remove");
      emit("restore", empty());
      current.value = undefined;
      baseline.value = JSON.stringify(empty());
      void router.replace("/workspace");
    }
  }
  close();
}
</script>
<template>
  <div class="deskbar">
    <h1 class="desk-name" :title="t('workspace') + ' / ' + label">
      <span>{{ t("workspace") }} / </span><span>{{ label }}</span>
    </h1>
    <NTooltip v-if="dirty">
      <template #trigger>
        <small class="dirty-dot" tabindex="0" role="status" :aria-label="t('dirty')"></small>
      </template>
      {{ t("dirty") }}
    </NTooltip>
    <div v-if="dirty" class="unsaved-actions">
      <NTooltip>
        <template #trigger><NButton size="small" :disabled="busy" :aria-label="t('save')" :title="t('save')" @click="saveCurrent">
          <template #icon><Icon name="save" /></template><span class="wide">{{ t("save") }}</span>
        </NButton></template>{{ t("save") }}
      </NTooltip>
      <NTooltip>
        <template #trigger><NButton size="small" :disabled="busy" :aria-label="t('discardChanges')" :title="t('discardChanges')" @click="mode = 'discardChanges'">
          <template #icon><Icon name="discard" /></template><span class="wide">{{ t("discardChanges") }}</span>
        </NButton></template>{{ t("discardChanges") }}
      </NTooltip>
    </div>
    <slot name="tabs" /><slot name="open" />
    <NPopover v-if="canLayout" v-model:show="layoutOpen" trigger="click"
      placement="bottom-end" :animated="false" :disabled="busy">
      <template #trigger>
        <NButton class="desk-layout" size="small" :disabled="busy"
          :aria-label="t('layoutMenu')" :title="t('layoutMenu')"
          :aria-expanded="layoutOpen" @keydown.esc="layoutOpen = false">
          <template #icon><Icon name="grid" /></template>
        </NButton>
      </template>
      <div v-focus-first class="desk-options" @keydown.esc="layoutOpen = false"
        @click="layoutOpen = false">
        <slot name="layout" />
        <NAlert v-if="showLayoutHelp" type="info" closable :show-icon="false"
          @click.stop @close="dismissLayoutHelp" style="max-width: 240px">
          {{ t("layoutHelp") }}
        </NAlert>
      </div>
    </NPopover>
    <NPopover
      v-model:show="options"
      trigger="click"
      placement="bottom-end"
      :disabled="busy"
      :animated="false"
    >
      <template #trigger
        ><NButton
          class="desk-more"
          size="small"
          :disabled="busy"
          :aria-expanded="options"
          :title="t('deskOptions')"
          :aria-label="t('deskOptions')"
          @keydown.esc="options = false"
          ><template #icon><Icon name="more" /></template></NButton
      ></template>
      <div
        v-focus-first
        class="desk-options"
        @keydown.esc="options = false"
        @click="options = false"
      >
        <NButton quaternary @click="run(save)"
          ><template #icon><Icon name="save" /></template
          >{{ t("save") }}</NButton
        >
        <NButton
          v-for="action in ['copyDesk', 'createDesk', 'rename'] as const"
          v-show="action !== 'rename' || current"
          :key="action"
          quaternary
          @click="form(action)"
          ><template #icon><Icon :name="action" /></template
          >{{ t(action) }}</NButton
        >
        <NButton
          v-if="current"
          type="error"
          quaternary
          @click="mode = 'deleteDesk'"
          ><template #icon><Icon name="deleteDesk" /></template
          >{{ t("deleteDesk") }}</NButton
        >
      </div></NPopover
    >
  </div>
  <NModal
    :show="!!mode"
    preset="card"
    :title="mode ? t(mode) : ''"
    style="width: min(480px, 94vw)"
    :closable="!busy"
    :close-on-esc="!busy"
    :mask-closable="!busy"
    @update:show="(v) => !v && !busy && cancel()"
  >
    <p v-if="mode === 'unsaved'">{{ t("deskHint") }}</p>
    <p v-else-if="mode === 'discardChanges'">{{ t("discardLayoutWarning") }}</p>
    <p v-else-if="mode === 'deleteDesk'">{{ targetDesk?.Name || label }} · {{ t("deleteHint") }}</p>
    <NInput
      v-else
      v-model:value="name"
      :maxlength="48"
      :placeholder="t('deskName')"
      :disabled="busy"
      @keyup.enter="name.trim() && run(submit)"
    />
    <div class="desk-actions">
      <NButton :disabled="busy" @click="cancel">{{ t("cancel") }}</NButton>
      <template v-if="mode === 'discardChanges'">
        <NButton type="error" @click="discardCurrent(); close()">{{ t("discardChanges") }}</NButton>
      </template>
      <template v-else-if="mode === 'unsaved'">
        <NButton
          :disabled="busy"
          @click="pending && run(() => switchTo(pending!))"
          >{{ t("discard") }}</NButton
        >
        <NButton type="primary" :loading="busy" @click="run(save)">{{
          t("save")
        }}</NButton>
      </template>
      <NButton
        v-if="mode !== 'discardChanges' && mode !== 'unsaved'"
        :disabled="mode !== 'deleteDesk' && !name.trim()"
        :loading="busy"
        @click="run(submit)"
        >{{ mode === "deleteDesk" ? t("deleteDesk") : t("save") }}</NButton
      >
    </div>
    <NAlert v-if="error" type="error">{{ error }}</NAlert>
  </NModal>
</template>
<style scoped>
.desk-actions {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
  margin: 10px 0;
}
.unsaved-actions { display: flex; flex: none; gap: 3px; }
.deskbar {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 49px;
  flex: none;
  background: var(--topbar);
  border-bottom: 1px solid var(--line);
}
.desk-name {
  font-size: 15px;
  margin: 0;
  display: flex;
  gap: 4px;
  min-width: 0;
  white-space: nowrap;
  flex: 0 1 auto;
}
.desk-name span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
}
.desk-name span:first-child {
  flex: none;
  color: var(--muted);
  font-weight: 500;
}
.desk-options {
  display: grid;
  gap: 3px;
  max-height: 80dvh;
  overflow: auto;
}
.desk-options > .n-button {
  justify-content: flex-start;
}
</style>
