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
import { cloneLayout, empty, isTemp, type Layout, type Desk } from "./desks";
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
  discard: [id: number];
  prune: [list: Desk[]];
  restore: [layout: Layout];
}>();
const success = useSuccess();
const toast = useMessage();
const current = ref<Desk>();
const baseline = ref(JSON.stringify({ ...props.layout, IDs: [], Max: "" }));
const saved = ref<Desk[]>([]);
const temps = ref<Desk[]>(loadTemps());
const list = computed(() => [...saved.value, ...temps.value]);
const savedLayout = ref<Layout>();
const mode = ref<"discardChanges" | "copyDesk" | "rename" | "deleteDesk" | "unsaved" | "save">();
const name = ref(""),
  busy = ref(false),
  error = ref("");
const pending = ref<Desk>();
let pendingOpen: (() => void) | undefined;
const targetDesk = ref<Desk>();
const label = computed(() => current.value?.Name || t("workspace"));
const dirty = computed(() =>
  !current.value || isTemp(current.value) ? false : JSON.stringify(props.layout) !== baseline.value,
);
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
const restoring = ref(false);
const path = computed(() =>
  current.value ? `/desk/${current.value.ID}` : "/workspace",
);
const vFocusFirst = {
  mounted(el: HTMLElement) {
    el.querySelector("button")?.focus({ preventScroll: true });
  },
};

const TEMP_KEY = "appbox.tempDesks";
const TEMP_SEQ_KEY = "appbox.tempDeskSeq";
function loadTemps(): Desk[] {
  try {
    const raw = JSON.parse(localStorage.getItem(TEMP_KEY) || "[]");
    if (!Array.isArray(raw)) return [];
    return raw
      .filter(
        (d): d is Desk =>
          !!d &&
          typeof d === "object" &&
          Number.isInteger(d.ID) &&
          d.ID < 0 &&
          typeof d.Name === "string" &&
          d.Name.trim() !== "",
      )
      .map((d) => ({
        ID: d.ID,
        Version: 0,
        Name: d.Name.trim().slice(0, 48),
        Layout: cloneLayout(d.Layout),
        Temporary: true,
      }));
  } catch {
    return [];
  }
}
function persistTemps() {
  try {
    localStorage.setItem(TEMP_KEY, JSON.stringify(temps.value));
  } catch {
    /* Storage may be disabled. */
  }
}
function nextTempSeq(): number {
  let seq = 0;
  try {
    const stored = Number(localStorage.getItem(TEMP_SEQ_KEY));
    if (Number.isFinite(stored)) seq = Math.max(0, Math.floor(stored));
  } catch {
    /* Storage may be disabled. */
  }
  for (const d of temps.value) seq = Math.max(seq, -d.ID);
  return seq + 1;
}
function makeTemp(): Desk {
  const seq = nextTempSeq();
  try {
    localStorage.setItem(TEMP_SEQ_KEY, String(seq));
  } catch {
    /* Storage may be disabled. */
  }
  const names = new Set(list.value.map((d) => d.Name));
  let n = seq;
  while (names.has(t("workspace") + " " + n)) n++;
  return {
    ID: -seq,
    Version: 0,
    Name: (t("workspace") + " " + n).slice(0, 48),
    Layout: empty(),
    Temporary: true,
  };
}
watch(
  () => props.layout,
  () => {
    if (restoring.value || !isTemp(current.value)) return;
    const layout = cloneLayout(props.layout);
    if (JSON.stringify(layout) === JSON.stringify(current.value!.Layout)) return;
    current.value!.Layout = layout;
    persistTemps();
  },
  { flush: "post" },
);

watch(
  () => router.currentRoute.value.path,
  () => (options.value = false),
);
watch(
  () => props.phone,
  (phone) => {
    close();
    if (!phone && !loaded.value) void run(loadList).then(() => (loaded.value = true));
  },
  { immediate: true },
);
watch(
  [() => router.currentRoute.value.path, loaded],
  async ([p, isLoaded]) => {
    if (props.phone || !isLoaded) return;
    if (p === "/workspace") {
      if (busy.value) return;
      await run(ensureWorkspace);
      return;
    }
    const match = /^\/desk\/(-?\d+)$/.exec(p);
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
  pendingOpen = undefined;
  targetDesk.value = undefined;
  error.value = "";
}
function cancel() {
  const stayInLibrary = pendingOpen && router.currentRoute.value.path === "/";
  close();
  if (!stayInLibrary) void restoreRoute();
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
  saved.value = Array.isArray(data) ? data : [];
  emit("prune", list.value);
}
function showWorkspace() {
  if (!props.phone && router.currentRoute.value.path !== path.value)
    void router.push(path.value);
}
function select(d?: Desk, open?: () => void) {
  if (busy.value || mode.value) return;
  if (!d) return createDesk(open);
  if (current.value?.ID === d.ID) {
    if (open) open();
    else showWorkspace();
    return;
  }
  run(() => choose(d, open));
}
function saveCurrent() { if (dirty.value) run(save); }
function discardCurrent() {
  const layout = savedLayout.value ?? empty();
  emit("restore", cloneLayout(layout));
  baseline.value = JSON.stringify(layout);
}
defineExpose({ list, current, busy, dirty, select, path, saveCurrent, discardCurrent, createDesk, contextAction });
function form(action: "copyDesk" | "rename" | "save", target?: Desk) {
  targetDesk.value = target;
  name.value =
    action === "rename"
      ? (target?.Name || label.value)
      : action === "save" && isTemp(current.value)
        ? current.value!.Name
        : "";
  mode.value = action;
  error.value = "";
}
function createDesk(open?: () => void) {
  if (busy.value || mode.value) return;
  run(async () => {
    if (!loaded.value) await loadList();
    const empty = temps.value.find((d) => d.Layout.IDs.length === 0);
    if (!empty) {
      await choose(makeTemp(), open);
      return;
    }
    if (current.value?.ID === empty.ID) {
      if (open) open();
      else showWorkspace();
      return;
    }
    await choose(empty, open);
  });
}
async function ensureWorkspace() {
  if (current.value && isTemp(current.value)) {
    await restoreRoute();
    return;
  }
  await switchTo(temps.value[0] || makeTemp());
}
function contextAction(action: string | number, target: Desk) {
  if (busy.value) return;
  const operation = String(action);
  if (!(operation === "rename" || operation === "copyDesk" || operation === "deleteDesk")) return;
  if (operation === "deleteDesk" && target.ID === current.value?.ID && !isTemp(target)) {
    toast.warning(t("activeDeskProtected"));
    return;
  }
  if (operation === "deleteDesk") requestDelete(target);
  else form(operation, target);
}
function requestDelete(target?: Desk) {
  if (!target) return;
  if (target.Layout.IDs.length === 0 && !(target.ID === current.value?.ID && dirty.value)) {
    void run(() => deleteDesk(target));
    return;
  }
  targetDesk.value = target;
  mode.value = "deleteDesk";
  error.value = "";
}
async function write(Name: string, Layout: Layout, old?: Desk) {
  const created = await request<Desk>("desks", old ? "PUT" : "POST", {
    ID: old?.ID || 0,
    Version: old?.Version || 0,
    Name,
    Layout,
  });
  const index = saved.value.findIndex((item) => item.ID === created.ID);
  if (index < 0) saved.value.push(created);
  else saved.value[index] = created;
  return created;
}
function adopt(d: Desk) {
  savedLayout.value = cloneLayout(d.Layout);
  emit("activate", d, current.value);
  current.value = d;
  baseline.value = JSON.stringify(d.Layout);
  if (!props.phone && router.currentRoute.value.path !== path.value)
    void router.push(path.value);
}
async function switchTo(d: Desk, open?: () => void) {
  if (isTemp(d)) {
    if (!temps.value.some((item) => item.ID === d.ID)) {
      temps.value.push(d);
      persistTemps();
    }
  } else if (!d.ID) {
    d = await write(d.Name, empty());
  } else {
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
  restoring.value = true;
  try {
    adopt(d);
    emit("restore", cloneLayout(d.Layout));
    await nextTick();
  } finally {
    restoring.value = false;
  }
  if (d.Missing) toast.warning(t("skipped"));
  close();
  if (open) {
    await nextTick();
    open();
  }
}
async function activateByRoute(id: number) {
  await loadList();
  const target = list.value.find((d) => d.ID === id);
  if (!target) {
    close();
    toast.warning(t("deskConflict"));
    if (current.value) await restoreRoute();
    else await router.replace("/");
    return;
  }
  if (dirty.value) {
    pending.value = target;
    mode.value = "unsaved";
    return;
  }
  await switchTo(target);
}
async function choose(d: Desk, open?: () => void) {
  if (dirty.value) {
    pending.value = d;
    pendingOpen = open;
    mode.value = "unsaved";
  } else await switchTo(d, open);
}
async function save() {
  const old = current.value;
  if (isTemp(old)) {
    const saved = await write(name.value.trim(), props.layout);
    temps.value = temps.value.filter((d) => d.ID !== old!.ID);
    persistTemps();
    adopt(saved);
    success(t("deskSaved"));
    close();
    return;
  }
  if (!old && mode.value !== "save") {
    form("save");
    return;
  }
  const d = await write(old?.Name || name.value, props.layout, old);
  adopt(d);
  success(t("deskSaved"));
  const next = pending.value;
  const open = pendingOpen;
  close();
  if (next && next.ID !== d.ID) await switchTo(next, open);
}
async function submit() {
  const action = mode.value;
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
    if (!target) return;
    const nextName = name.value.trim();
    if (isTemp(target)) {
      if (!nextName || list.value.some((d) => d.ID !== target.ID && d.Name === nextName)) {
        error.value = t("badDesk");
        return;
      }
      target.Name = nextName;
      persistTemps();
    } else {
      const saved = await write(nextName, target.Layout, target);
      if (current.value?.ID === target.ID) current.value = saved;
    }
  }
  if (action === "deleteDesk") await deleteDesk(targetDesk.value || current.value);
  close();
}
async function deleteDesk(target?: Desk) {
  if (!target) return;
  if (isTemp(target)) {
    temps.value = temps.value.filter((d) => d.ID !== target.ID);
    persistTemps();
    if (current.value?.ID === target.ID) {
      emit("discard", target.ID);
      current.value = undefined;
      baseline.value = "";
      const next = temps.value[0] || saved.value[0];
      if (next) await switchTo(next);
      else {
        emit("restore", empty());
        void router.replace("/");
      }
    }
    close();
    return;
  }
  if (target.ID === current.value?.ID && dirty.value) {
    error.value = t("saveBeforeDeleteDesk");
    return;
  }
  await request("desks", "DELETE", {
    ID: target.ID,
    Version: target.Version,
  });
  saved.value = saved.value.filter((d) => d.ID !== target.ID);
  emit("prune", list.value);
  if (current.value?.ID === target.ID) {
    emit("remove");
    emit("restore", empty());
    current.value = undefined;
    baseline.value = JSON.stringify(empty());
    void router.replace("/workspace");
  }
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
        <NButton quaternary @click="isTemp(current) ? form('save') : run(save)"
          ><template #icon><Icon name="save" /></template
          >{{ t("save") }}</NButton
        >
        <NButton quaternary @click="createDesk()"
          ><template #icon><Icon name="createDesk" /></template
          >{{ t("newDesk") }}</NButton
        >
        <NButton
          v-for="action in ['copyDesk', 'rename'] as const"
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
          @click="requestDelete(current)"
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
    <p v-else-if="mode === 'deleteDesk'">{{ (targetDesk || current)?.Name || label }} · {{ t(isTemp(targetDesk || current) ? "deleteTempHint" : "deleteHint") }}</p>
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
          @click="pending && run(() => switchTo(pending!, pendingOpen))"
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
  background: var(--workspace-bg);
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
