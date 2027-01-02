<script setup lang="ts">
import AppArtwork from "../AppArtwork.vue";
import { useRuntimes } from "../runtimes";
import Icon from "../Icon.vue";
import DeskMenu from "../DeskMenu.vue";
import type { Layout } from "../desks";
import { useSwap } from "../swap";
import AppFrame from "../AppFrame.vue";
import { siteUrl } from "../api/client";
import { useSplit } from "../split";
import { t } from "../locales";
import { NButton, NInput, NModal, NEmpty } from "naive-ui";
import { computed, nextTick, ref, watch, defineAsyncComponent } from "vue";
import type { Card } from "../api/client";
const SiteInfo = defineAsyncComponent(() => import("../SiteInfo.vue"));
const props = defineProps<{
  phone: boolean;
  refresh: () => Promise<void>;
  apps: Card[];
  opened: string[];
  focusOpened: (id: string) => void;
}>();
const emit = defineEmits(["add", "restore", "open", "change", "close", "swap", "reorder"]);
const { frames, activate, remove, discard, prune, fits, full } = useRuntimes(props);
const panes = computed(() =>
  props.opened
    .map((id) => props.apps.find((a) => a.ID === id)!)
    .filter(Boolean),
);
const maximized = ref("");
const shown = ref<string[]>([]);
const focused = ref("");
watch(() => props.opened.slice(), ids => {
  shown.value = ids.filter(id => props.apps.some(a => a.ID === id));
}, { immediate: true });
const displayOrder = computed(() => shown.value.filter(id => panes.value.some(a => a.ID === id)));
function toggleMaximize(id: string) {
  maximized.value = maximized.value ? "" : id;
}
watch(
  () => props.opened,
  (ids) => {
    if (!ids.includes(maximized.value)) maximized.value = "";
    else if (maximized.value) maximized.value = ids[0];
  },
);
const single = ref(false);
const {
  prefs,
  columns,
  grid,
  count,
  handles,
  style,
  stacked,
  canRotate,
  drag,
  limit,
  ratio,
  start,
  move,
  end,
  keyboard,
  reset,
  rotate,
} = useSplit(
  computed(() => (single.value || maximized.value ? 1 : panes.value.length)),
);
const layout = computed<Layout>(() => ({
  IDs: props.opened,
  Max: "",
  Single: single.value,
  Grid: {
    X: prefs.value.x,
    Y: prefs.value.y,
    Stack: prefs.value.stack,
    X2: prefs.value.x2 || undefined,
    Y2: prefs.value.y2 || undefined,
  },
  Columns: {
    Enabled: columns.enabled.value,
    Widths: { ...columns.prefs.value.widths },
  },
}));
async function restore(l: Layout) {
  const ids = l.IDs.filter((id) => props.apps.some((a) => a.ID === id));
  emit("restore", ids);
  prefs.value = {
    x: l.Grid.X,
    y: l.Grid.Y,
    stack: l.Grid.Stack,
    x2: l.Grid.X2 || 0,
    y2: l.Grid.Y2 || 0,
  };
  columns.prefs.value = {
    enabled: l.Columns.Enabled,
    widths: JSON.parse(JSON.stringify(l.Columns.Widths)),
  };
  single.value = l.Single;
  await nextTick();
  maximized.value = "";
}
const { enabled: parallel, bars, drag: columnDrag } = columns;
const swap = useSwap(
  grid,
  computed(() => displayOrder.value.slice(0, count.value)),
  (from, to) => {
    const order = displayOrder.value.slice();
    const a = order.indexOf(from), b = order.indexOf(to);
    if (a < 0 || b < 0 || a === b) return;
    [order[a], order[b]] = [order[b], order[a]];
    shown.value = order;
    emit("reorder", order);
  },
);
const { active: moving, target } = swap;
function visible(id: string) {
  return maximized.value
    ? maximized.value === id
    : displayOrder.value.slice(0, count.value).includes(id);
}
let highlight: Animation | undefined;
let selection = 0;
async function selectTab(id: string) {
  const current = ++selection;
  if (visible(id)) focused.value = id;
  else {
    const all = displayOrder.value.slice();
    const slots = all.slice(0, count.value);
    const index = slots.indexOf(focused.value);
    const position = index >= 0 ? index : slots.length - 1;
    if (position < 0) return;
    const displaced = slots[position];
    slots[position] = id;
    all[position] = id;
    all[all.indexOf(id, count.value)] = displaced;
    shown.value = all;
    maximized.value = "";
    focused.value = id;
  }
  highlight?.cancel();
  await nextTick();
  if (current !== selection || !visible(id)) return;
  const pane = grid.value?.querySelector<HTMLElement>(
    '[data-pane="' + CSS.escape(id) + '"]',
  );
  if (!pane) return;
  const ring = "0 0 0 3px var(--grip-active)";
  const soft =
    "0 0 0 2px var(--grip), 0 0 10px color-mix(in srgb,var(--grip) 35%,transparent)";
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  highlight = pane.animate(
    {
      boxShadow: reduced
        ? [ring, ring]
        : [soft, ring, soft, "0 0 0 0 transparent"],
    },
    { duration: 1500, easing: "ease-in-out" },
  );
}
const choosing = ref(false),
  query = ref("");
watch(
  () => props.phone,
  () => {
    choosing.value = false;
  },
);
const results = computed(() =>
  props.apps.filter((a) =>
    a.Name.toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
);
const manager = ref<InstanceType<typeof DeskMenu>>();
function focusOpened(id: string) { void selectTab(id); }
defineExpose({ manager, full, focusOpened });
function scrollTabs(event: WheelEvent) {
  const el = event.currentTarget as HTMLElement;
  if (!event.deltaX && !event.ctrlKey && el.scrollWidth > el.clientWidth) {
    event.preventDefault();
    el.scrollLeft += event.deltaY * (event.deltaMode === 1 ? 16 : 1);
  }
}
function chooseApp() {
  query.value = "";
  choosing.value = true;
}
function joinApp(id: string) {
  choosing.value = false;
  single.value = false;
  maximized.value = "";
  emit("open", id);
}
</script>
<template>
  <section class="workspace">
    <DeskMenu
      ref="manager"
      :phone="phone"
      :layout="layout"
      :can-layout="panes.length > 1 && !maximized"
      :refresh="refresh"
      @restore="restore"
      :fits="fits"
      @activate="activate"
      @prune="prune"
      @remove="remove"
      @discard="discard"
    >
      <template #tabs>
        <div class="tabs" @wheel="scrollTabs">
          <button
            v-for="a in panes"
            :key="a.ID"
            :title="a.Name"
            :class="{ primary: maximized ? maximized === a.ID : displayOrder.slice(0, count).includes(a.ID), 'is-focused': focused === a.ID }"
            :aria-label="t(displayOrder.slice(0, count).includes(a.ID) ? 'shownTip' : 'runningTip') + ': ' + a.Name"
            @click="selectTab(a.ID)"
          >
            <span class="tab-artwork" aria-hidden="true"><AppArtwork :icon-id="a.IconID" :icon="a.Icon" :name="a.Name" /></span>
            <span class="tab-name">{{ a.Name }}</span>
          </button>
        </div>
      </template>
      <template #open
        ><NButton
          size="small"
          type="primary"
          v-if="panes.length"
          @click="chooseApp"
          :aria-label="t('openApp')"
          :title="t('openApp')"
          ><template #icon><Icon name="open" /></template
          ><span class="open-label">{{ t("openApp") }}</span></NButton
        ></template
      >
      <template #layout>
        <div class="layout">
          <NButton size="small" @click="single = !single"
            ><template #icon
              ><Icon :name="single ? 'side' : 'single'"
            /></template>
            {{ single ? t("split") : t("single") }}
          </NButton>
          <NButton
            v-if="!single"
            size="small"
            :aria-pressed="parallel"
            :type="parallel ? 'primary' : 'default'"
            @click="!parallel && columns.toggle()"
            ><template #icon><Icon name="columns" /></template
            >{{ t("columns") }}</NButton
          >
          <NButton
            v-if="!single"
            size="small"
            :aria-pressed="!parallel"
            :type="!parallel ? 'primary' : 'default'"
            @click="parallel && columns.toggle()"
            ><template #icon><Icon name="grid" /></template
            >{{ t("grid") }}</NButton
          >
          <NButton v-if="canRotate" size="small" @click="rotate"
            ><template #icon
              ><Icon :name="stacked ? 'side' : 'stack'" /></template
            >{{ t(stacked ? "sideBySide" : "stack") }}</NButton
          >
          <NButton v-if="count > 1" size="small" @click="reset"
            ><template #icon><Icon name="equal" /></template
            >{{ t("equal") }}</NButton
          >
        </div>
      </template></DeskMenu
    >
    <NModal
      v-model:show="choosing"
      preset="card"
      :title="t('openApp')"
      style="width: min(620px, 94vw)"
    >
      <NInput
        autofocus
        clearable
        v-model:value="query"
        :placeholder="t('search')"
        :input-props="{ 'aria-label': t('search') }"
        @keyup.enter="results.length === 1 && joinApp(results[0].ID)"
      />
      <div class="picker">
        <div class="picker-row" v-for="app in results" :key="app.ID">
          <NButton
            block
            :aria-label="t(opened.includes(app.ID) ? displayOrder.slice(0, count).includes(app.ID) ? 'shownApp' : 'runningApp' : 'openToWorkspace') + ': ' + app.Name"
            secondary
            :type="displayOrder.slice(0, count).includes(app.ID) ? 'primary' : 'default'"
            @click="opened.includes(app.ID) ? (choosing = false, selectTab(app.ID)) : joinApp(app.ID)"
          >
            <span class="picker-art" aria-hidden="true">
              <AppArtwork :icon-id="app.IconID" :icon="app.Icon" :name="app.Name" />
            </span
            ><span>{{ app.Name }}</span
            ><span
              v-if="opened.includes(app.ID)"
              class="picked"
              :title="t(displayOrder.slice(0, count).includes(app.ID) ? 'shownApp' : 'runningApp')"
              ><Icon :name="displayOrder.slice(0, count).includes(app.ID) ? 'check' : 'more'"
            /></span>
          </NButton>
          <SiteInfo v-if="app.Kind === 'online'" />
        </div>
        <NEmpty v-if="!results.length" :description="t('missing')" />
      </div>
    </NModal>
    <NEmpty v-if="!panes.length" class="start-empty"
      :description="t(apps.length ? 'noWindows' : 'empty')">
      <template #icon><Icon name="grid" /></template>
      <template #extra>
        <NButton type="primary" @click="apps.length ? chooseApp() : emit('add')">
          <template #icon><Icon :name="apps.length ? 'open' : 'add'" /></template>
          {{ t(apps.length ? "openApp" : "add") }}
        </NButton>
      </template>
    </NEmpty>
    <template v-if="frames.length">
      <div
        v-show="panes.length || frames.length"
        ref="grid"
        class="panes"
        :class="{
          maximized: !!maximized,
          dragging: !!drag || !!columnDrag || !!moving,
          swapping: !!moving,
          stacked,
          parallel,
        }"
        :data-count="count"
        :style="style"
      >
        <article
          v-for="{ a, live, key } in frames"
          :style="
            live && parallel && !maximized
              ? { gridArea: '1 / ' + (2 * displayOrder.slice(0, count).indexOf(a.ID) + 1) }
              : undefined
          "
          :class="
            !live
              ? 'background-pane'
              : [
                  'slot' + displayOrder.slice(0, count).indexOf(a.ID),
                  {
                    zoomed: maximized === a.ID,
                    destination: target === a.ID,
                    origin: moving?.id === a.ID,
                  },
                ]
          "
          v-show="!live || visible(a.ID)"
          :inert="!live"
          :key="key"
          :data-pane="live ? a.ID : undefined"
        >
          <footer v-if="live" @dblclick="toggleMaximize(a.ID)">
            <NButton
              v-if="count > 1 && !maximized"
              class="move-pane"
              quaternary
              :title="t('swapPane')"
              :aria-label="t('swapPane') + ' · ' + a.Name"
              @dblclick.stop
              @pointerdown="swap.start($event, a.ID)"
              @pointermove="swap.move"
              @pointerup="swap.end"
              @pointercancel="swap.end"
              @lostpointercapture="swap.end"
              @keydown="swap.keyboard($event, a.ID)"
            >
              <svg
                width="16"
                height="20"
                viewBox="0 0 16 20"
                fill="currentColor"
                aria-hidden="true"
              >
                <g v-for="x in [5, 11]" :key="x">
                  <circle
                    v-for="y in [4, 10, 16]"
                    :key="y"
                    :cx="x"
                    :cy="y"
                    r="1.8"
                  />
                </g>
              </svg>
            </NButton>
            <span
              class="pane-title"
              :title="
                a.Kind === 'online'
                  ? t('thirdParty') + ' · ' + t('siteHint')
                  : a.Name
              "
            >
              <span class="pane-artwork" aria-hidden="true"><AppArtwork :icon-id="a.IconID" :icon="a.Icon" :name="a.Name" /></span>
              <Icon v-if="a.Kind === 'online'" class="pane-external" name="external" />
              <span class="pane-name">{{ a.Name }}</span>
            </span>
            <div class="controls" @dblclick.stop>
              <NButton
                quaternary
                :title="maximized ? t('restore') : t('maximize')"
                :aria-label="maximized ? t('restore') : t('maximize')"
                @click="toggleMaximize(a.ID)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path
                    :d="
                      maximized
                        ? 'M3 9h6V3m6 0v6h6M3 15h6v6m6 0v-6h6'
                        : 'M9 3H3v6m12-6h6v6M3 15v6h6m6 0h6v-6'
                    "
                  /></svg
              ></NButton>
              <NButton
                quaternary
                tag="a"
                target="_blank"
                rel="noopener noreferrer"
                :href="
                  a.Kind === 'online'
                    ? siteUrl(a.URL) || undefined
                    : '/workspace?app=' + encodeURIComponent(a.ID)
                "
                :title="t('newWindow')"
                :aria-label="t('newWindow')"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M14 4h6v6M20 4L10 14M10 5H4v15h15v-6" /></svg
              ></NButton>
              <NButton
                quaternary
                :title="t('close')"
                :aria-label="t('close')"
                @click="$emit('close', a.ID)"
                ><svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M6 6l12 12M6 18L18 6" /></svg
              ></NButton>
            </div>
          </footer>
          <AppFrame :a="a" />
        </article>
        <div
          v-for="{ axis, second } in handles"
          :key="axis + Number(second)"
          role="separator"
          tabindex="0"
          class="divider"
          :class="[axis, { second }]"
          :aria-label="
            t(axis === 'x' ? 'columnSize' : 'rowSize') +
            (count === 4 ? ' ' + (second ? 2 : 1) : '')
          "
          :aria-orientation="axis === 'x' ? 'vertical' : 'horizontal'"
          :aria-valuemin="limit(axis)"
          :aria-valuemax="100 - limit(axis)"
          :aria-valuenow="ratio(axis, second)"
          @pointerdown="start($event, axis, second)"
          @pointermove="move"
          @pointerup="end"
          @pointercancel="end"
          @lostpointercapture="end"
          @keydown="keyboard($event, axis, second)"
        />
        <template v-if="parallel">
          <div
            v-for="bar in bars"
            :key="'col' + bar.index"
            class="divider x"
            :style="{ gridColumn: 2 * bar.index + 2 }"
            role="separator"
            tabindex="0"
            aria-orientation="vertical"
            :aria-label="t('columnSize') + ' ' + (bar.index + 1)"
            :aria-valuemin="bar.min"
            :aria-valuemax="bar.max"
            :aria-valuenow="bar.value"
            @pointerdown="columns.start($event, bar.index)"
            @pointermove="columns.move"
            @pointerup="columns.end"
            @pointercancel="columns.end"
            @lostpointercapture="columns.end"
            @keydown="columns.keyboard($event, bar.index)"
          />
        </template>
        <div
          v-if="!parallel && count === 4"
          class="junction"
          :title="t('ratio')"
          tabindex="0"
          role="group"
          :aria-label="t('ratio')"
          @keydown="
            keyboard(
              $event,
              ['ArrowUp', 'ArrowDown'].includes($event.key) ? 'y' : 'x',
              false,
              true,
            )
          "
          @pointerdown="start($event, 'both')"
          @pointermove="move"
          @pointerup="end"
          @pointercancel="end"
          @lostpointercapture="end"
        >
          <Icon name="move" style="font-size: 18px; pointer-events: none" />
        </div>
      </div>
    </template>
  </section>
</template>


<style scoped>
.tabs button {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.tab-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.tab-artwork {
  display: grid;
  flex: none;
  place-items: center;
  width: 15px;
  height: 15px;
  overflow: hidden;
  border-radius: 3px;
  font-size: 10px;
  line-height: 1;
}
.tab-artwork :deep(img) { display: block; width: 100%; height: 100%; object-fit: contain; }
.picker-art { display: inline-grid; place-items: center; width: 32px; height: 32px; }
.picker-art :deep(img) { width: 100%; height: 100%; object-fit: contain; border-radius: 5px; }
.pane-title {
  display: flex;
  align-items: center;
  min-width: 0;
}
.pane-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.pane-external { flex: none; }
.move-pane svg { display: block; }
.pane-artwork {
  display: grid;
  flex: none;
  place-items: center;
  width: 18px;
  height: 18px;
  margin-inline-end: 5px;
  border-radius: 4px;
  background: var(--soft);
  overflow: hidden;
  font-size: 11px;
  line-height: 1;
}
.pane-artwork :deep(img) { display: block; width: 100%; height: 100%; object-fit: contain; }
</style>
