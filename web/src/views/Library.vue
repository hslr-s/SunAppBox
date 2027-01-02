<script setup lang="ts">
import AppArtwork from "../AppArtwork.vue";
import Icon from "../Icon.vue";
import { t, locale } from "../locales";
import {
  NCard,
  NButton,
  NInput,
  NDropdown,
  type DropdownOption,
  NSelect,
  NEmpty,
  NModal,
  NTooltip,
} from "naive-ui";
import { appWindowUrl, siteUrl, type Card } from "../api/client";
import type { Desk } from "../desks";
import { ref, computed, h, defineAsyncComponent } from "vue";
const SiteInfo = defineAsyncComponent(() => import("../SiteInfo.vue"));
const props = defineProps<{ phone: boolean; apps: Card[]; opened: string[]; desks?: Desk[]; currentDesk?: number; deskBusy?: boolean }>();
const emit = defineEmits(["open", "open-desk", "change", "add", "update-package", "add-panel"]);
const search = ref(""),
  filter = ref("all"),
  sort = ref("name"),
  details = ref<Card>();
const filters = {
  all: "filterAll",
  local: "filterLocal",
  online: "filterOnline",
} as const;
const results = computed(() => {
  const query = search.value.trim().toLowerCase();
  return props.apps
    .filter(
      (a) =>
        (filter.value === "all" || (a.Kind || "local") === filter.value) &&
        a.Name.toLowerCase().includes(query),
    )
    .sort(
      (a, b) =>
        (sort.value === "recent" &&
          (b.AddedOrder || 0) - (a.AddedOrder || 0)) ||
        a.Name.localeCompare(b.Name, locale.value) ||
        a.ID.localeCompare(b.ID),
    );
});
const openOptions = computed<DropdownOption[]>(() => [
  { label: t("openDirect"), key: "direct", icon: () => h(Icon, { name: "open" }) },
  { type: "divider", key: "before-desks" },
  { label: t("newDesk"), key: "desk:new", icon: () => h(Icon, { name: "add" }), disabled: props.deskBusy },
  ...(props.desks || []).map(desk => ({
    label: desk.Name, key: "desk:" + desk.ID, disabled: props.deskBusy,
    icon: () => h(Icon, { name: "grid" }),
  })),
  { type: "divider", key: "before-window" },
  { label: t("newWindow"), key: "window", icon: () => h(Icon, { name: "external" }) },
]);
function selectOpen(key: string, app: Card) {
  if (key === "direct") emit("open", app.ID);
  else if (key === "window") {
    const href = appWindowUrl(app);
    if (href) window.open(href, "_blank", "noopener,noreferrer");
  } else if (key === "desk:new") emit("open-desk", app.ID, "new");
  else if (key.startsWith("desk:")) emit("open-desk", app.ID, Number(key.slice(5)));
}
function actions(a: Card) {
  return [
    {
      label: t("appDetails"),
      key: "details",
      icon: () => h(Icon, { name: "info" }),
    },
    {
      label: t(a.Kind === "online" ? "editSite" : "editLocalApp"),
      key: "edit",
      icon: () => h(Icon, { name: "rename" }),
    },
    { label: t("panelAdd"), key: "panel", icon: () => h(Icon, { name: "external" }) },
    ...(a.Kind === "local" ? [{ label: t("uploadVersion"), key: "update", icon: () => h(Icon, { name: "upload" }) }] : []),
    {
      label: t(a.Kind === "online" ? "removeSite" : "remove"),
      key: "remove",
      icon: () => h(Icon, { name: "deleteDesk" }),
    },
  ];
}
function more(key: string, a: Card) {
  if (key === "details") details.value = a;
  else if (key === "panel") emit("add-panel", a);
  else if (key === "update") emit("update-package", a);
  else if (key === "edit") emit("change", a, false);
  else if (key === "remove") emit("change", a, true);
}
const savedIn = computed(() => details.value ? (props.desks || []).filter(d => d.ID > 0 && d.Layout.IDs.includes(details.value!.ID)).map(d => d.Name) : []);
function meta(a: Card) {
  if (a.Kind !== "online") return a.Version || "";
  const href = siteUrl(a.URL);
  return href ? new URL(href).host : t("invalidSite");
}
</script>
<template>
  <div v-if="apps.length" class="library-tools">
    <NInput
      clearable
      :placeholder="t('search')"
      :input-props="{ 'aria-label': t('search') }"
      v-model:value="search"
      ><template #prefix><Icon name="search" /></template
    ></NInput>
    <div class="filters">
      <NButton
        v-for="(label, key) in filters"
        :key="key"
        size="small"
        :aria-pressed="filter === key"
        :type="filter === key ? 'primary' : 'default'"
        secondary
        @click="filter = key"
        >{{ t(label) }}</NButton
      >
    </div>
    <NSelect
      class="library-sort"
      :aria-label="t('sort')"
      v-model:value="sort"
      :options="[
        { label: t('sortName'), value: 'name' },
        { label: t('sortRecent'), value: 'recent' },
      ]"
    />
  </div>
  <NEmpty v-else class="start-empty" :description="t('empty')">
    <template #icon><Icon name="library" /></template>
    <template #extra>
      <NButton type="primary" @click="emit('add')">
        <template #icon><Icon name="add" /></template>{{ t("add") }}
      </NButton>
    </template>
  </NEmpty>
  <NEmpty
    v-if="apps.length && !results.length"
    :description="t('noMatches')"
    style="margin-top: 32px"
  />
  <section class="grid">
    <NCard
      v-for="a in results"
      :key="a.ID"
      class="app-card"
      @click="
        (e: MouseEvent) => {
          if (phone && !(e.target as Element).closest('a,button,footer'))
            emit('open', a.ID);
        }
      "
    >
      <div class="card-head">
        <div class="app-art" aria-hidden="true">
          <AppArtwork :icon-id="a.IconID" :icon="a.Icon" :name="a.Name" />
        </div>
        <div class="info">
          <h2 :title="a.Name">{{ a.Name }}</h2>
          <div v-if="a.Kind === 'online' || a.Version"
            class="card-subtitle" :class="a.Kind === 'online' ? 'meta-online' : 'meta-local'"
            :title="a.Kind === 'local' ? a.Version : undefined">
            {{ a.Kind === "online" ? t("online") : a.Version }}
          </div>
          <NTooltip
            v-if="a.Description"
            :disabled="phone"
            style="max-width: min(340px, 80vw); overflow-wrap: anywhere"
            ><template #trigger
              ><p tabindex="0">{{ a.Description }}</p></template
            >{{ a.Description }}</NTooltip
          >
        </div>
      </div>
      <div class="meta" :class="a.Kind === 'online' ? 'meta-online' : 'meta-local'">
        <Icon :name="a.Kind === 'online' ? 'globe' : 'file'" />
        <span class="meta-label">{{ t(a.Kind === "online" ? "cardWebsiteLabel" : "localApp") }}</span>
        <template v-if="a.Kind === 'online'">
          <span class="meta-url" :title="siteUrl(a.URL) || undefined">{{ siteUrl(a.URL) || t("invalidSite") }}</span>
          <SiteInfo />
        </template>
        <span v-if="a.Warning" class="warn" :title="t('warning')">{{
          t("warning")
        }}</span>
      </div>
      <footer>
        <NButton v-if="phone" size="small" text type="primary" class="card-open"
          @click="emit('open', a.ID)">
          <template #icon><Icon name="open" /></template>{{ t("open") }}
        </NButton>
        <NDropdown v-else trigger="click" placement="bottom-start" scrollable
          :options="openOptions" @select="selectOpen($event, a)">
          <NButton size="small" text type="primary" class="card-open" aria-haspopup="menu">
            <template #icon><Icon name="open" /></template>{{ t("open") }}
          </NButton>
        </NDropdown>
        <span
          v-if="opened.includes(a.ID) && !phone"
          class="opened"
          :title="t('opened')"
          :aria-label="t('opened')"
          >{{ t("opened") }}</span
        >
        <div class="card-actions">
          <NButton
            v-if="phone && a.Kind === 'online' && siteUrl(a.URL)"
            tag="a"
            :href="siteUrl(a.URL)"
            target="_blank"
            rel="noopener noreferrer"
            :title="t('newWindow')"
            :aria-label="t('newWindow')"
            quaternary
            size="small"
            ><template #icon><Icon name="external" /></template
          ></NButton>
          <NDropdown
            trigger="click"
            placement="bottom-end"
            :options="actions(a)"
            @select="more($event, a)"
            ><NButton
              quaternary
              size="small"
              :title="t('more')"
              :aria-label="t('more')"
              ><template #icon><Icon name="more" /></template></NButton
          ></NDropdown>
        </div>
      </footer>
    </NCard>
  </section>
  <NModal
    :show="!!details"
    preset="card"
    style="width: min(440px, 94vw)"
    :title="t('appDetails')"
    @update:show="(v) => !v && (details = undefined)"
  >
    <template v-if="details">
      <div class="detail-head">
        <div class="app-art"><AppArtwork :icon-id="details.IconID" :icon="details.Icon" :name="details.Name" /></div>
        <div><h2>{{ details.Name }}</h2><p>{{ details.Description || t(details.Kind === "online" ? "online" : "localApp") }}</p></div>
      </div>
      <dl class="details-list">
        <dt>{{ t("detailKind") }}</dt><dd>{{ t(details.Kind === "online" ? "online" : "localApp") }}</dd>
        <dt>{{ t("detailSource") }}</dt><dd>{{ details.Kind === "online" ? meta(details) : details.Entry || t("localApp") }}</dd>
        <template v-if="details.Kind === 'local'">
          <dt>AppID</dt><dd>{{ details.AppID || "—" }}</dd>
          <dt>{{ t("packageVersion") }}</dt><dd>{{ details.Version || "—" }}</dd>
          <dt>{{ t("localPackageCompat") }}</dt><dd>{{ t(details.CompatibleLocal ? "trustEnabled" : "trustDisabled") }}</dd>
        </template>
        <template v-if="details.Kind === 'online'"><dt>{{ t("detailTrust") }}</dt><dd>{{ details.Compatible ? details.TrustConfirmed ? t("trustEnabled") : t("trustNeedsReview") : t("trustDisabled") }}</dd></template>
        <dt>{{ t("savedIn") }}</dt><dd>{{ savedIn.length ? savedIn.join(" · ") : t("noSavedWorkspace") }}</dd>
      </dl>
      <p v-if="details.Warning">{{ t("warning") }}</p>
    </template>
  </NModal>
</template>
<style scoped>
.library-tools,
.filters,
.card-head,
.meta,
.card-actions,
.opened {
  display: flex;
  align-items: center;
}
.library-tools {
  gap: 10px;
  flex-wrap: wrap;
}
.library-tools .n-input {
  flex: 1 1 170px;
  max-width: 370px;
}
.filters {
  gap: 3px;
}
.library-sort {
  width: 170px;
  max-width: 100%;
  margin-left: auto;
}
.grid {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 244px), 1fr));
  gap: 13px;
  margin-top: 18px;
}
.app-card {
  height: 153px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: var(--surface);
  container-type: inline-size;
}
.grid .app-card :deep(.n-card__content) {
  padding: 14px 14px 9px;
}
.app-card:is(:hover, :focus-within) {
  border-color: var(--accent);
}
.card-head {
  gap: 11px;
  align-items: flex-start;
  height: 65px;
}
.app-art img { width: 100%; height: 100%; object-fit: contain; }
.app-art {
  background: var(--soft);
  color: var(--accent);
  flex: none;
  width: 42px;
  height: 42px;
  display: grid;
  place-items: center;
  border-radius: 11px;
  font-size: 19px;
  font-weight: 700;
  overflow: hidden;
  white-space: nowrap;
}
.info {
  flex: 1;
  min-width: 0;
}
.info h2,
.card-subtitle,
.meta > span,
.opened {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.info h2 {
  font-size: 15px;
  margin: 0;
  line-height: 21px;
}
.card-subtitle { font-size: 11px; line-height: 15px; }
.info p {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-size: 12px;
  line-height: 18px;
  margin: 4px 0 0;
}
.meta,
.opened {
  gap: 5px;
  color: var(--muted);
  font-size: 11px;
  line-height: 18px;
}
.card-subtitle + p { -webkit-line-clamp: 1; }
.meta { min-height: 18px; }
.meta .meta-label { flex: none; }
.meta .meta-url { min-width: 0; }
.meta-local { color: var(--library-local-label); }
.meta-online { color: var(--library-online-label); }
.meta :deep(.site-info) {
  flex: none;
  width: 24px;
  height: 18px;
  padding: 0;
}
.meta svg {
  flex: none;
  font-size: 13px;
}
.warn {
  color: var(--accent);
}
.grid footer {
  gap: 5px;
  flex-wrap: nowrap;
  justify-content: start;
  padding-top: 6px;
}
.card-actions {
  margin-left: auto;
  flex: none;
}
.opened::before {
  content: "";
  border-radius: 50%;
  background: var(--accent);
  width: 6px;
  height: 6px;
  flex: none;
}
.card-actions .n-button {
  padding: 0;
  width: 32px;
  height: 32px;
}
.card-open {
  min-height: 32px;
}
.detail-head { display: flex; gap: 12px; align-items: center; }
.detail-head h2, .detail-head p { margin: 0; }
.details-list { display: grid; grid-template-columns: minmax(82px, auto) minmax(0, 1fr); gap: 7px 12px; margin: 18px 0 0; }
.details-list dt { color: var(--muted); }
.details-list dd { margin: 0; overflow-wrap: anywhere; }
@media (max-width: 640px),
  (max-width: 960px) and (max-height: 500px) and (pointer: coarse) {
  .library-tools {
    gap: 7px;
  }
  .library-tools .n-input {
    flex-basis: 100%;
    max-width: none;
  }
  .library-sort {
    flex: 1;
    min-width: 95px;
  }
  .filters .n-button {
    padding: 0 7px;
  }
  .grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .app-card {
    height: 145px;
    border-radius: 9px;
  }
  .grid .app-card :deep(.n-card__content) {
    padding: 10px 7px 7px;
  }
  .card-head {
    gap: 6px;
  }
  .app-art {
    width: 32px;
    height: 32px;
    font-size: 14px;
    border-radius: 8px;
  }
  .info h2 {
    font-size: 13px;
  }
  .info p {
    font-size: 11px;
    line-height: 16px;
    margin-top: 2px;
  }
  .meta {
    font-size: 10px;
  }
  .grid footer {
    gap: 1px;
  }
  .grid .card-open {
    padding: 0;
    font-size: 12px;
  }
}
@media (max-width: 369px) {
  .grid {
    grid-template-columns: 1fr;
  }
}
@container (max-width:210px) {
  .card-open:not(:lang(zh)) span {
    display: none;
  }
  .card-open:not(:lang(zh)) {
    width: 32px;
  }
  .card-open:not(:lang(zh)) :deep(.n-button__icon) {
    margin: 0;
  }
}
</style>
