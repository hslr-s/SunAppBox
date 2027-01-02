<script setup lang="ts">
import Icon from "./Icon.vue";
import { brandName, locale, t } from "./locales";
import LanguagePicker from "./LanguagePicker.vue";
import logo from "./assets/brand/A2-App-Desk.svg";
import type DeskMenu from "./DeskMenu.vue";
import { useRouter } from "vue-router";
import { computed, h, ref, watch } from "vue";
import { NMenu, type MenuOption, NButton, NTooltip, NDropdown } from "naive-ui";
import { collapsed, dark } from "./preferences";
import type { Desk } from "./desks";
import type { VersionInfo } from "./api/types";
const props = defineProps<{
  manager?: InstanceType<typeof DeskMenu>;
  phone: boolean;
  total?: number;
  opened: number;
  version?: VersionInfo;
}>();
defineEmits(["logout"]);
const router = useRouter();
const destinations = [
  { path: "/", icon: "library", label: "library" },
  { path: "/store", icon: "store", label: "store" },
  { path: "/tokens", icon: "key", label: "apiTokens" },
  { path: "/settings", icon: "settings", label: "settings" },
] as const;
const currentVersion = computed(() => props.version?.current === "devel" ? t("versionDevelopment") : props.version?.current || "—");
const versionLabel = computed(() => t("versionCurrent") + " " + currentVersion.value +
  (props.version?.updateAvailable ? " · " + t("versionUpdate") + " " + props.version.latest : ""));
const expandedKeys = ref<string[]>(["desks"]);
const context = ref<{ show: boolean; x: number; y: number; desk?: Desk }>({ show: false, x: 0, y: 0 });
watch(
  () => props.manager?.current?.ID,
  () => {
    expandedKeys.value = ["desks"];
  },
);

function contextOptions(d: Desk) {
  return [
    { key: "rename", label: t("rename"), icon: () => h(Icon, { name: "rename" }) },
    { key: "copyDesk", label: t("copyDesk"), icon: () => h(Icon, { name: "copyDesk" }) },
    ...(d.ID === props.manager?.current?.ID && d.ID > 0 ? [] : [{ key: "deleteDesk", label: t("deleteDesk"), icon: () => h(Icon, { name: "deleteDesk" }) }]),
  ];
}
function openContext(d: Desk, event: MouseEvent | KeyboardEvent) {
  if (!props.manager || props.manager.busy) return;
  event.preventDefault();
  event.stopPropagation();
  const rect = (event.target as HTMLElement).getBoundingClientRect();
  context.value = {
    show: true,
    x: event instanceof MouseEvent ? event.clientX : rect.left,
    y: event instanceof MouseEvent ? event.clientY : rect.bottom,
    desk: d,
  };
}
function closeContext(event?: MouseEvent) {
  if ((event?.target as Element | null)?.closest?.(".desk-context-button")) return;
  context.value.show = false;
}
function label(name: string, count?: number, dirty = false, countHint?: string, desk?: Desk, create = false) {
  return () =>
    h("span", { class: "sidebar-label", title: name }, [
      (desk || create) && h("i", { class: "sidebar-desk-icon-slot", "aria-hidden": "true" },
        create ? [h(Icon, { name: "add", class: "sidebar-new-desk-icon" })] : []),
      h("span", name),
      dirty &&
        h("i", {
          class: "dirty-dot",
          title: t("dirty"),
          "aria-label": t("dirty"),
        }),
      count !== undefined && h(NTooltip, null, {
        trigger: () => h("small", { "aria-label": countHint, title: countHint }, String(count)),
        default: () => countHint,
      }),
      desk && h(NButton, {
        size: "tiny",
        quaternary: true,
        class: "desk-context-button",
        title: t("deskOptions"),
        "aria-label": t("deskOptions") + ": " + desk.Name,
        onClick: (event: MouseEvent) => {
          event.stopPropagation();
          if (context.value.show && context.value.desk?.ID === desk.ID) context.value.show = false;
          else openContext(desk, event);
        },
      }, () => h(Icon, { name: "more" })),
    ]);
}
const menu = computed<MenuOption[]>(() => {
  const manager = props.manager;
  const desks = manager?.list ?? [];
  const children: MenuOption[] = desks.map((d) => {
      const active = d.ID === manager?.current?.ID;
      return {
        key: "/desk/" + d.ID,
        label: label(
          d.Name,
          active ? props.opened : d.Layout.IDs.length,
          active && manager?.dirty,
          t(active ? "activeDeskAppCount" : "savedDeskAppCount", { count: active ? props.opened : d.Layout.IDs.length || 0 }),
          d,
        ),
        disabled: !manager || manager.busy,
      };
    },
  );
  children.push({
    key: "desk:new",
    label: label(t("newDesk"), undefined, false, undefined, undefined, true),
    disabled: !manager || manager.busy,
  });
  return [
    {
      key: "/",
      label: label(t("library"), props.total, false, props.total === undefined ? undefined : t("appCount", { count: props.total })),
      icon: () => h(Icon, { name: "library" }),
    },
    {
      key: "desks",
      label: t("workspace"),
      icon: () => h(Icon, { name: "grid" }),
      children,
    },
    { key: "/store", label: t("store"), icon: () => h(Icon, { name: "store" }) },
    { key: "api-divider", type: "divider" as const },
    {
      key: "/tokens",
      label: t("apiTokens"),
      icon: () => h(Icon, { name: "key" }),
    },
    {
      key: "/settings",
      label: t("settings"),
      icon: () => h(Icon, { name: "settings" }),
    },
    { key: "/about", label: t("about"), icon: () => h(Icon, { name: "info" }) },
  ];
});

function select(key: string) {
  if (key === "desk:new") props.manager?.createDesk();
  else if (key.startsWith("/desk/")) {
    const desk = props.manager?.list.find((d) => "/desk/" + d.ID === key);
    if (desk) props.manager?.select(desk);
  } else if (key !== "desks") void router.push(key);
}
function showDeskContext(event: MouseEvent) {
  const item = (event.target as HTMLElement).closest<HTMLElement>(".n-menu-item");
  const key = item?.dataset.nav || "";
  const desk = key.startsWith("/desk/") ? props.manager?.list.find(d => key === "/desk/" + d.ID) : undefined;
  if (desk) openContext(desk, event);
}

// NMenu provides pointer interaction. Use its public nodeProps for keyboard access.
function nodeProps(option: MenuOption) {
  const key = String(option.key);
  if (option.type === "divider") return {};
  const desk = key.startsWith("/desk/") ? props.manager?.list.find(d => key === "/desk/" + d.ID) : undefined;
  return {
    tabindex: option.disabled ? -1 : 0,
    "aria-label":
      desk ? desk.Name
        : key === "desk:new" ? t("newDesk")
        : key === "desks"
        ? t("workspace")
        : key === "/"
          ? t("library")
          : undefined,
    "data-nav": option.disabled ? undefined : key,
  };
}
const popupOpen = ref(false);
const dropdown = {
  trigger: "click" as const,
  keyboard: true,
  scrollable: true,
  "onUpdate:show": (show: boolean) => { popupOpen.value = show; },
};
watch([collapsed, () => props.phone], () => { popupOpen.value = false; });
function activate(e: KeyboardEvent) {
  const item = e.target as HTMLElement;
  const key = item.dataset.nav;
  if (key?.startsWith("/desk/") && (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10"))) {
    const desk = props.manager?.list.find(d => key === "/desk/" + d.ID);
    if (desk) openContext(desk, e);
    return;
  }
  if (!key || !["Enter", " "].includes(e.key) || e.defaultPrevented) return;
  if (collapsed.value && popupOpen.value) return;
  e.preventDefault();
  if (key !== "desks") return select(key);
  if (collapsed.value) item.click();
  else expandedKeys.value = expandedKeys.value.length ? [] : ["desks"];
}
</script>
<template>
  <nav :class="{ compact: collapsed, phone }">
    <div class="brand">
      <img
        :src="logo"
        :alt="collapsed ? brandName : ''"
        :class="{ 'brand-logo-button': collapsed }"
        :title="collapsed ? t('expand') : undefined"
        :aria-label="collapsed ? t('expand') : undefined"
        :role="collapsed ? 'button' : undefined"
        :tabindex="collapsed ? 0 : undefined"
        @click="collapsed && (collapsed = false)"
        @keydown.enter.prevent="collapsed && (collapsed = false)"
        @keydown.space.prevent="collapsed && (collapsed = false)"
      />
      <div v-if="!collapsed" class="brand-name">
        <strong>SunAppBox</strong>
        <span v-if="locale.startsWith('zh-')">光匣</span>
      </div>
      <NButton
        class="fold"
        quaternary
        :aria-label="collapsed ? t('expand') : t('collapse')"
        :title="collapsed ? t('expand') : t('collapse')"
        @click="collapsed = !collapsed"
        ><Icon class="symbol" :name="collapsed ? 'expand' : 'fold'"
      /></NButton>
    </div>
    <div class="desktop" v-if="!phone" @keydown="activate" @contextmenu="showDeskContext">
      <NMenu
        v-model:expanded-keys="expandedKeys"
        :value="$route.path"
        :options="menu"
        :collapsed="collapsed"
        :collapsed-width="56"
        :collapsed-icon-size="22"
        :indent="14"
        :icon-size="20"
        :dropdown-props="dropdown"
        :node-props="nodeProps"
        @update:value="select"
      />
    </div>
    <NDropdown
      :show="context.show"
      trigger="manual"
      :x="context.x"
      :y="context.y"
      :options="context.desk ? contextOptions(context.desk) : []"
      @update:show="context.show = $event"
      @clickoutside="closeContext"
      @select="(key) => { const desk = context.desk; context.show = false; if (desk) manager?.contextAction(key, desk); }"
    />
    <template v-if="phone">
      <RouterLink v-for="item in destinations" :key="item.path"
        :to="item.path" class="destination" :title="t(item.label)"
        :aria-label="t(item.label)">
        <Icon class="symbol" :name="item.icon" />
        <span>{{ t(item.label) }}</span>
      </RouterLink>
    </template>
    <div class="preferences">
      <LanguagePicker />
      <NTooltip>
        <template #trigger>
          <NButton
            circle
            quaternary
            class="theme-toggle"
            :aria-label="dark ? t('light') : t('dark')"
            :title="dark ? t('light') : t('dark')"
            @click="dark = !dark"
          >
            <svg
              viewBox="0 0 24 24"
              aria-hidden="true"
              width="22"
              height="22"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              fill="none"
            >
              <g v-if="dark">
                <circle cx="12" cy="12" r="4" />
                <path
                  d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"
                />
              </g>
              <path v-else d="M20.8 14A9 9 0 0 1 10 3.2 9 9 0 1 0 20.8 14Z" />
            </svg>
          </NButton>
        </template>
        {{ dark ? t("light") : t("dark") }}
      </NTooltip>
    </div>
    <a v-if="!phone && version?.updateAvailable" class="sidebar-version" :class="{ 'has-update': version.updateAvailable }"
      :href="version.projectUrl" target="_blank" rel="noopener noreferrer" :aria-label="versionLabel" :title="versionLabel">
      <Icon name="info" />
      <span v-if="!collapsed">{{ currentVersion }}</span>
    </a>
    <RouterLink v-else-if="!phone" to="/about" class="sidebar-version" :aria-label="versionLabel" :title="versionLabel">
      <Icon name="info" />
      <span v-if="!collapsed">{{ currentVersion }}</span>
    </RouterLink>
    <NButton
      class="action"
      quaternary
      :aria-label="t('logout')"
      :title="t('logout')"
      @click="$emit('logout')"
      ><Icon class="symbol" name="logout" /><span class="wide">{{
        t("logout")
      }}</span></NButton
    >
  </nav>
</template>
<style scoped>
nav {
  --nav-inset: 10px;
  --nav-icon: 22px;
  --nav-gap: 10px;
}
:global(.sidebar-desk-icon-slot) {
  display: grid;
  place-items: center;
  flex: 0 0 16px;
}
:global(.sidebar-new-desk-icon) {
  width: 16px;
  height: 16px;
}
:global(.sidebar-label) {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 220px;
}
:global(.sidebar-label > span) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:global(.sidebar-label small) {
  margin-left: auto;
  font-variant-numeric: tabular-nums;
  font-size: 12px;
  letter-spacing: normal;
}
:global(.sidebar-label .desk-context-button) {
  flex: none;
  width: 24px;
  min-width: 24px;
  height: 24px;
  padding: 0;
}
.preferences {
  display: flex;
  align-items: center;
}
.symbol {
  display: inline-grid;
  place-items: center;
  width: var(--nav-icon);
  height: var(--nav-icon);
  font-size: var(--nav-icon);
  flex: none;
}
nav.phone {
  padding-bottom: calc(6px + env(safe-area-inset-bottom));
}
.sidebar-version {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 4px var(--nav-inset);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}
.sidebar-version:hover { background: var(--soft); color: var(--accent); }
.sidebar-version svg { flex: none; font-size: 18px; }
.sidebar-version span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.compact .sidebar-version { justify-content: center; padding-inline: 0; }
.sidebar-version.has-update::after {
  content: "";
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #d84249;
}
.compact .sidebar-version.has-update::after { position: absolute; inset-block-start: 5px; inset-inline-end: 5px; }
[data-theme="dark"] .sidebar-version.has-update::after { background: #ff777d; }
.phone .destination {
  display: grid;
  justify-items: center;
  align-content: center;
  flex: 1;
  min-width: 44px;
  height: 48px;
  padding: 0;
  font-size: 11px;
  color: var(--muted);
}
.destination span {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.phone .destination[aria-current="page"] {
  color: var(--accent);
  background: var(--soft);
}
.phone .preferences { gap: 0; padding: 0; border: 0; flex-direction: row; }
.phone .preferences .language, .phone .n-button {
  width: 44px;
  min-width: 44px;
  height: 44px;
  padding: 0;
}
@media (min-width: 641px) and (min-height: 501px), (min-width: 961px) {
  .preferences {
    border-top: 1px solid var(--line);
    padding-top: 12px;
    gap: 6px;
  }
  .desktop {
    flex: 1;
    min-height: 90px;
    overflow: auto;
  }
  nav:not(.compact) :is(.action, .brand, .preferences) {
    justify-content: flex-start;
    padding-inline: var(--nav-inset) 0;
  }
  .brand {
    width: 100%;
    gap: 6px;
    padding-inline: var(--nav-inset);
  }
  .brand img { flex-shrink: 0; }
  nav .brand .fold {
    height: 26px;
    width: 26px;
    min-width: 26px;
    margin-left: auto;
    padding: 0;
    border-radius: 6px;
    color: var(--muted);
  }
  nav .brand .fold:hover { background: var(--soft); color: var(--accent); }
  nav .brand .fold .symbol { width: 18px; height: 18px; font-size: 18px; }
  .brand-name {
    margin-left: 4px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    text-align: left;
    line-height: 1.15;
    white-space: nowrap;
  }
  .brand .brand-name strong { font-size: 18px; font-weight: 700; }
  .brand-name span { margin-top: 2px; font-size: 12px; color: var(--muted); }
  nav:not(.compact) .brand img {
    width: 32px;
    height: 32px;
    margin-inline: -5px;
  }
  .action .wide {
    margin: 0;
  }
  :deep(.n-button__content) {
    gap: var(--nav-gap);
  }
  nav:not(.compact) .language {
    min-width: 0;
    gap: var(--nav-gap);
    justify-content: flex-start;
  }
  .language :deep(svg) {
    flex: none;
    width: 22px;
  }
  .language :deep(select) {
    min-width: 0;
    width: 100%;
  }
  .compact .preferences {
    flex-direction: column;
  }
  .compact .language {
    width: 100%;
  }
}
.compact .brand {
  width: 100%;
  justify-content: space-between;
  gap: 0;
  padding: 0;
}
.compact .brand img {
  width: 26px;
  height: 26px;
}
nav.compact .brand .fold {
  margin-left: 0;
  width: 26px;
  min-width: 26px;
  height: 26px;
  padding: 0;
}
.compact .brand .fold .symbol { width: 16px; height: 16px; font-size: 16px; }
.brand-logo-button { cursor: pointer; border-radius: 6px; }
.brand-logo-button:hover { opacity: 0.85; }
.brand-logo-button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
