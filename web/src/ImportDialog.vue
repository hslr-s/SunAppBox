<script setup lang="ts">
import Icon from "./Icon.vue";
import { t, errorText } from "./locales";
import {
  NSwitch,
  NRadioGroup,
  NRadioButton,
  NUpload,
  NUploadDragger,
  NModal,
  NForm,
  NFormItem,
  NInput,
  NButton,
  NProgress,
  NAlert,
} from "naive-ui";
import { droppedFiles, type Source } from "./upload";
import { ref } from "vue";
import { request, appIcon, siteUrl, type Card, type Preview } from "./api/client";
const emit = defineEmits(["installed", "close", "update-existing"]);
const { site, target } = defineProps<{ site?: Card; target?: Card }>();
const appId = ref("");
const localCompatible = ref(false);
const trusted = ref(site?.Compatible === true);
const iconID = ref(site?.IconID || "");
const confirming = ref(false);
type EmbeddingCheck = { status: "blocked" | "likely_allowed" | "unknown"; reason?: string };
const probe = ref<{ url: string; result: EmbeddingCheck; accepted: boolean }>();
const embedWarning = ref(false);
function advanceWebsite(url: string) {
  if (!name.value.trim()) name.value = new URL(url).hostname.slice(0, 64);
  error.value = "";
  step.value = 2;
}
function acceptBlockedSite() {
  embedWarning.value = false;
  if (!probe.value || siteUrl(website.value.trim()) !== probe.value.url) return;
  probe.value.accepted = true;
  advanceWebsite(probe.value.url);
}
function confirmSite(enable: boolean) {
  confirming.value = false;
  trusted.value = enable;
  void submit(true);
}
const step = ref(site ? 2 : 1);
const online = ref(!!site);
const website = ref(site?.URL || "");
const mode = ref("html"),
  name = ref(site?.Name || ""),
  description = ref(site?.Description || ""),
  icon = ref(site?.Icon || ""),
  entry = ref(""),
  error = ref("");
const preview = ref<Preview>(),
  progress = ref(0),
  busy = ref(false);
const files = ref<Source[]>([]);
const reading = ref(false);
function clear() {
  files.value = [];
  entry.value = "";
  error.value = "";
  preview.value = undefined;
  appId.value = "";
}
function choose(list: Source[]) {
  clear();
  if (!list.length) return;
  const path = list[0].path;
  const folder = path.includes("/");
  if (target && folder || !folder && (list.length !== 1 || !/\.(html?|zip)$/i.test(path))) {
    error.value = "choose";
    return;
  }
  mode.value = folder ? "folder" : /\.zip$/i.test(path) ? "zip" : "html";
  if (!name.value.trim()) name.value = (
    folder ? path.split("/")[0] : path.replace(/\.(html?|zip)$/i, "")
  ).slice(0, 64);
  files.value = list;
}
function select(e: Event) {
  const input = e.target as HTMLInputElement;
  choose(
    Array.from(input.files || [], (file) => ({
      file,
      path: file.webkitRelativePath || file.name,
    })),
  );
  input.value = "";
}
async function drop(e: DragEvent) {
  if (!e.dataTransfer || busy.value || reading.value) return;
  clear();
  reading.value = true;
  try {
    choose(await droppedFiles(e.dataTransfer));
  } catch (err) {
    error.value =
      err instanceof DOMException ? "readFolder" : (err as Error).message;
  } finally {
    reading.value = false;
  }
}
async function uploadIcon(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || busy.value) return;
  if (!["image/png", "image/jpeg"].includes(file.type) || file.size > 2 * 1024 * 1024) {
    error.value = "invalidIcon";
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    const result = await request<{ iconID: string }>("icons", "POST", file);
    iconID.value = result.iconID;
  } catch (err) {
    error.value = (err as Error).message;
  } finally {
    busy.value = false;
  }
}
async function submit(confirmed = false) {
  if (reading.value || busy.value || embedWarning.value) return;
  if (online.value) {
    const Website = siteUrl(website.value.trim());
    if (!Website) {
      error.value = "invalidSite";
      return;
    }
    if (step.value === 1) {
      if (probe.value?.url !== Website) {
        busy.value = true;
        let result: EmbeddingCheck;
        try {
          result = await request<EmbeddingCheck>("sites/preflight", "POST", { url: Website }) ?? { status: "unknown" };
        } catch {
          result = { status: "unknown" };
        } finally {
          busy.value = false;
        }
        if (!online.value || siteUrl(website.value.trim()) !== Website) return;
        probe.value = { url: Website, result, accepted: false };
      }
      if (probe.value.result.status === "blocked" && !probe.value.accepted) embedWarning.value = true;
      else advanceWebsite(Website);
      return;
    }
    if (!trusted.value && !confirmed) {
      confirming.value = true;
      return;
    }
    busy.value = true;
    error.value = "";
    try {
      await request(
        site ? "apps/" + site.ID : "sites",
        site ? "PATCH" : "POST",
        {
          Compatible: trusted.value,
          TrustConfirmed: trusted.value,
          Website,
          Name: name.value.trim(),
          Description: description.value,
          Icon: icon.value,
          IconID: iconID.value,
        },
      );
      emit("installed", true);
    } catch (e) {
      error.value = (e as Error).message;
    } finally {
      busy.value = false;
    }
    return;
  }
  if (!files.value.length) return;
  if (step.value === 1 && preview.value) {
    if (entry.value) {
      error.value = "";
      step.value = 2;
    }
    return;
  }
  const form = new FormData();
  for (const { file, path } of files.value)
    form.append(encodeURIComponent(path), file);
  const params = new URLSearchParams({
    mode: mode.value,
    name: step.value === 1 ? name.value.trim() || "App" : name.value.trim(),
    icon: icon.value,
    iconID: iconID.value,
    description: description.value,
    entry: entry.value,
  });
  busy.value = true;
  progress.value = 0;
  error.value = "";
  if (step.value === 2 && preview.value) {
    params.set("digest", preview.value.digest);
    if (target) {
      params.set("confirm", "true");
      params.set("previousVersion", preview.value.oldVersion || "");
    } else {
      params.set("appId", appId.value.trim());
      params.set("compatibleLocal", String(localCompatible.value));
    }
  }
  try {
    const result = await request<Preview>(
      (target ? "apps/" + target.ID + "/package?" : "apps?") + params,
      "POST",
      form,
      (n) => (progress.value = n),
    );
    if (step.value === 2) emit("installed");
    else {
      preview.value = result;
      entry.value = result.suggested;
      appId.value = result.manifest?.appId || result.suggestedAppID || "";
      if (result.manifest) {
        name.value = result.manifest.appInfo.appName;
        description.value = result.manifest.appInfo.description || "";
      }
      if (entry.value && result.entries.length === 1) step.value = 2;
    }
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <NModal
    show
    preset="card"
    :title="target ? t('uploadVersion') : site ? t('editSite') : t('add')"
    style="width: min(460px, 94vw)"
    :closable="!busy"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    @update:show="(value) => !value && emit('close')"
  >
    <NForm @submit.prevent="submit()">
      <fieldset :disabled="busy">
        <p v-if="!site" aria-live="polite">{{ step }} / 2</p>
        <div v-show="step === 1 || site">
        <NRadioGroup
          v-if="!site && !target"
          v-model:value="online"
          :disabled="reading || busy"
          style="margin-bottom: 16px"
          @update:value="clear"
        >
          <NRadioButton :value="false">{{ t("localApp") }}</NRadioButton>
          <NRadioButton :value="true">{{ t("online") }}</NRadioButton>
        </NRadioGroup>
        <template v-if="online">
          <NFormItem label="URL" required
            ><NInput
              v-model:value="website"
              placeholder="https://example.org/"
              :maxlength="4096"
          /></NFormItem>
          <NAlert type="info" style="margin-bottom: 12px">{{
            t("siteHint")
          }}</NAlert>
        </template>
        <template v-if="online && site">
          <NFormItem :label="t('compat')" label-placement="left">
            <NSwitch
              v-model:value="trusted"
              :aria-label="t('compat')"
              :disabled="busy"
            />
          </NFormItem>
          <NAlert v-if="trusted" type="warning">{{ t("compatRisk") }}</NAlert>
        </template>
        <template v-if="!online">
          <div
            @drop.capture.stop.prevent="drop"
            @dragover.capture.stop.prevent
            @change.capture.stop="select"
          >
            <NUpload
              :default-upload="false"
              :show-file-list="false"
              :disabled="busy || reading"
              accept=".html,.htm,.zip"
            >
              <NUploadDragger>
                <Icon name="upload" style="font-size: 24px" />
                <div>
                  {{
                    reading
                      ? t("reading")
                      : files.length
                        ? files[0].path.split("/")[0] +
                          " · " +
                          t("files") +
                          " " +
                          files.length
                        : t("drag")
                  }}
                </div>
                <small>{{ t("picker") }}</small>
              </NUploadDragger>
            </NUpload>
            <NUpload
              v-if="!target"
              directory
              :default-upload="false"
              :show-file-list="false"
              :disabled="busy || reading"
              ><NButton text type="primary" :disabled="busy || reading">{{
                t("folder")
              }}</NButton></NUpload
            >
          </div>
          <p>
            {{ t("limits") }}
          </p>
        <label v-if="preview"
          >{{ t("entry")
          }}<select v-model="entry" :disabled="!!preview.manifest || preview.source === 'native'">
            <option value="" disabled>{{ t("selectEntry") }}</option>
            <option v-for="p in preview.entries" :key="p">{{ p }}</option>
          </select></label
        >
        </template>
        </div>
        <div v-if="step === 2 && target && preview">
          <p>{{ target.Name }} · {{ preview.appId }}</p>
          <p>{{ t("packageVersion") }}: {{ preview.oldVersion }} → {{ preview.newVersion }}</p>
          <p>{{ t(preview.source === "native" ? "nativePackage" : "convertedPackage") }}</p>
          <NAlert type="warning">{{ t("packageReloadHint") }}</NAlert>
        </div>
        <div v-if="step === 2 && !target">
        <template v-if="!online && preview">
          <p>{{ t(preview.manifest ? "nativePackage" : "convertedPackage") }} · {{ t("packageVersion") }} {{ preview.manifest?.version || "1.0.0" }}</p>
          <NFormItem label="AppID" required>
            <NInput v-model:value="appId" :disabled="!!preview.manifest" :input-props="{ 'aria-label': 'AppID' }" maxlength="65" />
          </NFormItem>
          <NFormItem :label="t('localPackageCompat')">
            <NSwitch v-model:value="localCompatible" :aria-label="t('localPackageCompat')" />
          </NFormItem>
          <p>{{ t("localPackageCompatHint") }}</p>
        </template>
        <NFormItem :label="t('appName')" required
          ><NInput
            v-model:value="name"
            :maxlength="64"
            :placeholder="t('nameHint')"
        /></NFormItem>
        <NFormItem :label="t('icon')">
          <div style="display: grid; gap: 8px; width: 100%; min-width: 0">
            <NInput v-model:value="icon" :maxlength="8" />
            <input type="file" accept="image/png,image/jpeg" :aria-label="t('apiScopeIcon')" @change="uploadIcon" />
            <div v-if="appIcon(iconID)" style="display: flex; align-items: center; gap: 8px">
              <img :src="appIcon(iconID)" :alt="t('icon')" width="42" height="42" style="object-fit: contain" />
              <NButton size="small" @click="iconID = ''">{{ t("clearIcon") }}</NButton>
            </div>
          </div>
        </NFormItem>
        <NFormItem :label="t('description')"
          ><NInput
            v-model:value="description"
            :maxlength="200"
            :placeholder="t('summary')"
        /></NFormItem>
        </div>
        <template v-if="online && !site && step === 2">
          <p v-if="probe?.result.status === 'unknown'" role="status">{{ t("embedProbeUnknown") }}</p>
          <NFormItem :label="t('compat')" label-placement="left">
            <NSwitch v-model:value="trusted" :aria-label="t('compat')" />
          </NFormItem>
          <NAlert v-if="trusted" type="warning">{{ t("compatRisk") }}</NAlert>
          <NAlert v-else type="info">{{ t("siteHint") }}</NAlert>
        </template>
        <NAlert v-if="preview?.warnings?.includes('NEWER_MANIFEST_MINOR')" type="warning">
          {{ t("newerManifestMinor") }}
        </NAlert>
        <NAlert v-if="preview?.warning" type="warning">{{ t("paths") }}</NAlert>
        <NAlert v-if="error" type="error">
          {{ errorText(error) }}
          <NButton v-if="error === 'duplicateAppID'" text @click="emit('update-existing', appId.trim())">{{ t("uploadVersion") }}</NButton>
        </NAlert>
        <NProgress v-if="busy && !online" type="line" :percentage="progress" />
        <footer style="margin-top: 16px">
          <NButton :disabled="busy" @click="emit('close')">{{
            t("cancel")
          }}</NButton>
          <NButton v-if="step === 2 && !site" :disabled="busy" @click="step = 1; error = ''">{{ t("importBack") }}</NButton>
          <NButton
            type="primary"
            attr-type="submit"
            :loading="busy"
            :disabled="
              (step === 2 && !target && (!name.trim() || (!online && !appId.trim()))) ||
              (online ? !website.trim() : !files.length || (preview && !entry)) ||
              reading
            "
            >{{ step === 1 ? t("importNext") : target ? t("uploadVersion") : site ? t("save") : t("add") }}</NButton
          >
        </footer>
      </fieldset></NForm
    ></NModal
  >
  <NModal v-model:show="embedWarning" preset="dialog" type="warning"
    :title="t('embedProbeBlocked')" style="width: min(440px, 94vw)">
    <p>{{ probe?.result.reason === "csp" ? "CSP: frame-ancestors" :
      probe?.result.reason === "deny" ? "X-Frame-Options: DENY" : "X-Frame-Options: SAMEORIGIN" }}</p>
    <p>{{ t("embedProbeExternal") }}</p>
    <template #action>
      <NButton @click="embedWarning = false">{{ t("cancel") }}</NButton>
      <NButton type="primary" @click="acceptBlockedSite">{{ t("compatContinue") }}</NButton>
    </template>
  </NModal>
  <NModal
    v-model:show="confirming"
    preset="dialog"
    type="warning"
    :title="t('compat')"
    style="width: min(440px, 94vw)"
  >
    <p>{{ t("compatOff") }}</p>
    <p>{{ t("compatRisk") }}</p>
    <template #action>
      <div
        style="
          display: flex;
          gap: 8px;
          flex-wrap: wrap;
          justify-content: flex-end;
        "
      >
        <NButton @click="confirming = false">{{ t("cancel") }}</NButton>
        <NButton @click="confirmSite(true)">{{
          t(site ? "compatEnableSave" : "compatEnable")
        }}</NButton>
        <NButton type="primary" @click="confirmSite(false)">{{
          t(site ? "compatSave" : "compatContinue")
        }}</NButton>
      </div>
    </template>
  </NModal>
</template>
