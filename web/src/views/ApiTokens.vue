<script setup lang="ts">
import { h, onMounted, ref } from "vue";
import {
  NButton,
  NCard,
  NDropdown,
  NEmpty,
  NInput,
  NModal,
  NSelect,
  NSpin,
  NTag,
  NTooltip,
  useMessage,
} from "naive-ui";
import Icon from "../Icon.vue";
import { t, errorText } from "../locales";
import { request } from "../api/client";
import PrincipalDialog from "../PrincipalDialog.vue";

interface Token {
  id: string;
  scopes: string[];
  createdAt: number;
  expiresAt: number;
  revokedAt?: number;
}
interface Principal {
  id: string;
  name: string;
  createdAt: number;
  tokens: Token[];
}
const principals = ref<Principal[]>([]);
const secret = ref(""),
  busy = ref(false),
  loading = ref(false),
  copied = ref(false),
  showSecret = ref(false),
  showCreate = ref(false),
  appendTarget = ref<Principal | null>(null),
  confirmDelete = ref(false),
  confirmRevoke = ref(false),
  pendingPrincipal = ref<Principal | null>(null),
  pendingToken = ref<Token | null>(null);
const message = useMessage();
const rotation = ref<Token | null>(null);
const discard = ref(false);
function requestClose() {
  if (copied.value) closeSecret();
  else discard.value = true;
}

const principalActions = [
  { label: t("apiDeletePrincipal"), key: "delete", icon: () => h(Icon, { name: "deleteDesk" }) },
];

function dateOf(sec: number) {
  return new Date(sec * 1000).toLocaleDateString();
}
function status(tk: Token) {
  if (tk.revokedAt) return { key: "revoked", type: "error" as const, label: "apiRevoked" };
  if (tk.expiresAt * 1000 < Date.now())
    return { key: "expired", type: "warning" as const, label: "apiExpired" };
  return { key: "active", type: "success" as const, label: "apiActive" };
}
const scopeLabels: Record<string, string> = {
  "app:create": "apiScopeCreate",
  "app:update": "apiScopeUpdate",
  "app:read": "apiScopeRead",
  "app:package:update": "apiScopePackage",
  "app:compatibility:configure": "apiScopeCompatibility",
  "app:network:configure": "apiScopeNetwork",
  "app:delete": "apiScopeDelete",
  "icon:upload": "apiScopeIcon",
};
function tokenGroups(tokens: Token[]) {
  return [
    { key: "active", tokens: tokens.filter(token => status(token).key === "active") },
    { key: "expired", tokens: tokens.filter(token => status(token).key === "expired") },
    { key: "revoked", tokens: tokens.filter(token => status(token).key === "revoked") },
  ].filter(group => group.tokens.length);
}
async function load() {
  loading.value = true;
  try {
    principals.value = await request<Principal[]>("principals");
  } catch (e) {
    message.error(errorText((e as Error).message));
  } finally {
    loading.value = false;
  }
}
onMounted(load);
function openCreate() {
  appendTarget.value = null;
  showCreate.value = true;
}
function openAppend(p: Principal) {
  appendTarget.value = p;
  showCreate.value = true;
}
function closeDialog() {
  showCreate.value = false;
  appendTarget.value = null;
}
async function onDialogDone(value: string) {
  secret.value = value;
  copied.value = false;
  showSecret.value = true;
  await load();
}
function closeSecret() {
  discard.value = false;
  showSecret.value = false;
  secret.value = "";
  copied.value = false;
}
async function rotate() {
  if (busy.value || !rotation.value) return;
  const token = rotation.value;
  rotation.value = null;
  busy.value = true;
  try {
    const res = await request<{ token: string }>(
      "tokens/" + token.id + "/rotate",
      "POST",
      {},
    );
    secret.value = res.token;
    copied.value = false;
    showSecret.value = true;
    await load();
  } catch (e) {
    message.error(errorText((e as Error).message));
  } finally {
    busy.value = false;
  }
}
function askDelete(p: Principal) {
  pendingPrincipal.value = p;
  confirmDelete.value = true;
}
async function removePrincipal() {
  const p = pendingPrincipal.value;
  if (!p || busy.value) return;
  busy.value = true;
  try {
    await request("principals/" + p.id, "DELETE");
    confirmDelete.value = false;
    pendingPrincipal.value = null;
    await load();
  } catch (e) {
    message.error(errorText((e as Error).message));
  } finally {
    busy.value = false;
  }
}
function askRevoke(token: Token) {
  pendingToken.value = token;
  confirmRevoke.value = true;
}
async function revoke() {
  const tk = pendingToken.value;
  if (!tk || busy.value) return;
  busy.value = true;
  try {
    await request("tokens/" + tk.id + "/revoke", "POST", {});
    confirmRevoke.value = false;
    pendingToken.value = null;
    await load();
  } catch (e) {
    message.error(errorText((e as Error).message));
  } finally {
    busy.value = false;
  }
}
async function copy() {
  const value = secret.value;
  try {
    await navigator.clipboard.writeText(value);
    if (secret.value === value) copied.value = true;
  } catch {
    if (secret.value !== value) return;
    copied.value = false;
    message.error(t("copyFailure"));
  }
}
</script>
<template>
  <header>
    <div class="library-heading">
      <h1>{{ t("apiTokens") }}</h1>
      <span v-if="!loading">{{
        t("apiPrincipalCount", { count: principals.length })
      }}</span>
    </div>
    <div class="page-actions">
      <NButton type="primary" :disabled="busy" @click="openCreate">
        <template #icon><Icon name="add" /></template>{{ t("apiNewPrincipal") }}
      </NButton>
    </div>
  </header>

  <div class="api-intro">
    <Icon name="info" /><span>{{ t("apiHint") }}</span>
  </div>

  <NSpin :show="loading">
    <NCard v-if="!principals.length && !loading" class="empty-card">
      <div class="empty-art"><Icon name="key" /></div>
      <h2>{{ t("apiNoPrincipal") }}</h2>
      <p>{{ t("apiEmptyHint") }}</p>
      <NButton type="primary" @click="openCreate">
        <template #icon><Icon name="add" /></template>{{ t("apiNewPrincipal") }}
      </NButton>
    </NCard>

    <section v-else class="grid">
      <NCard v-for="p in principals" :key="p.id" class="app-card principal-card">
        <div class="card-head">
          <div class="app-art" aria-hidden="true">
            {{ Array.from(p.name)[0] }}
          </div>
          <div class="info">
            <h2 :title="p.name">{{ p.name }}</h2>
            <NTooltip style="max-width: min(340px, 80vw)">
              <template #trigger
                ><p class="principal-id" tabindex="0">{{ p.id }}</p></template
              >{{ p.id }}
            </NTooltip>
          </div>
          <NDropdown
            trigger="click"
            placement="bottom-end"
            :options="principalActions"
            @select="(key) => key === 'delete' && askDelete(p)"
          >
            <NButton
              quaternary
              size="small"
              :title="t('more')"
              :aria-label="t('more')"
              ><template #icon><Icon name="more" /></template></NButton
            >
          </NDropdown>
        </div>
        <div class="meta">
          <Icon name="key" />
          <span>{{ t("apiTokenCount", { count: p.tokens.length }) }}</span>
          <span class="meta-sep">·</span>
          <span>{{ t("apiCreatedAt", { date: dateOf(p.createdAt) }) }}</span>
        </div>
        <div class="token-list">
          <component
            :is="group.key === 'revoked' ? 'details' : 'div'"
            v-for="group in tokenGroups(p.tokens)"
            :key="group.key"
          >
            <summary v-if="group.key === 'revoked'">{{ t("apiRevoked") }} ({{ group.tokens.length }})</summary>
          <div v-for="tk in group.tokens" :key="tk.id" class="token-item">
            <div class="token-top">
              <code class="token-id">{{ tk.id.slice(0, 8) }}</code>
              <NTag size="tiny" :type="status(tk).type" secondary>{{
                t(status(tk).label)
              }}</NTag>
              <div v-if="status(tk).key === 'active'" class="token-actions">
                <NButton
                  size="tiny"
                  tertiary
                  :disabled="busy"
                  @click="rotation = tk"
                  >{{ t("apiRotate") }}</NButton
                >
                <NButton
                  size="tiny"
                  tertiary
                  type="error"
                  :disabled="busy"
                  @click="askRevoke(tk)"
                  >{{ t("apiRevoke") }}</NButton
                >
              </div>
            </div>
            <div class="token-scopes">
              <NTooltip v-for="scope in tk.scopes" :key="scope" trigger="focus">
                <template #trigger>
                  <NTag size="tiny" secondary :type="['app:delete', 'app:network:configure'].includes(scope) ? 'warning' : 'info'"
                    tabindex="0" :title="scopeLabels[scope] ? t(scopeLabels[scope]) : scope">
                    {{ scope }}
                  </NTag>
                </template>
                {{ scopeLabels[scope] ? t(scopeLabels[scope]) : scope }}
              </NTooltip>
              <span v-if="!tk.scopes.length" class="token-noscope">{{
                t("apiNoScope")
              }}</span>
            </div>
            <div class="token-dates">
              <span>{{ t("apiCreatedAt", { date: dateOf(tk.createdAt) }) }}</span>
              <span>{{ t("apiExpiresAt", { date: dateOf(tk.expiresAt) }) }}</span>
            </div>
          </div>
          </component>
          <p v-if="!p.tokens.length" class="token-empty">{{
            t("apiNoTokens")
          }}</p>
        </div>
        <footer>
          <NButton
            size="small"
            text
            type="primary"
            :disabled="busy"
            @click="openAppend(p)"
          >
            <template #icon><Icon name="add" /></template>{{ t("apiAddToken") }}
          </NButton>
        </footer>
      </NCard>
    </section>
  </NSpin>

  <NModal
    v-model:show="confirmDelete"
    preset="dialog"
    type="warning"
    :title="t('apiDeletePrincipal')"
    style="width: min(420px, 94vw)"
  >
    <p>{{
      t("apiDeletePrincipalQuestion", { name: pendingPrincipal?.name })
    }}</p>
    <template #action>
      <NButton @click="confirmDelete = false">{{ t("cancel") }}</NButton>
      <NButton type="error" :loading="busy" @click="removePrincipal">{{
        t("apiConfirmDelete")
      }}</NButton>
    </template>
  </NModal>
  <NModal
    v-model:show="confirmRevoke"
    preset="dialog"
    type="warning"
    :title="t('apiRevoke')"
    style="width: min(420px, 94vw)"
  >
    <p>{{ t("apiRevokeQuestion") }}</p>
    <template #action>
      <NButton @click="confirmRevoke = false">{{ t("cancel") }}</NButton>
      <NButton type="error" :loading="busy" @click="revoke">{{
        t("apiConfirmRevoke")
      }}</NButton>
    </template>
  </NModal>

  <NModal
    :show="showSecret"
    preset="card"
    :title="t('apiSecretOnce')"
    style="width: min(460px, 94vw)"
    @update:show="(v) => !v && requestClose()"
  >
    <div class="secret-row">
      <NInput
        :value="secret"
        readonly
        type="password"
        show-password-on="click"
        autofocus
      />
      <NButton type="primary" @click="copy">
        <template #icon><Icon name="copyDesk" /></template>{{
          copied ? t("apiCopied") : t("apiCopy")
        }}
      </NButton>
    </div>
    <template #footer>
      <footer class="secret-footer">
        <NButton type="primary" @click="closeSecret">{{
          copied ? t("apiDone") : t("savedSecret")
        }}</NButton>
      </footer>
    </template>
  </NModal>

  <NModal
    :show="!!rotation" preset="dialog" type="warning"
    :title="t('apiRotate')" :negative-text="t('cancel')" :positive-text="t('apiRotate')"
    @update:show="(show) => !show && (rotation = null)" @positive-click="rotate"
  >{{ t("rotateWarning") }}</NModal>
  <NModal
    v-model:show="discard" preset="dialog" type="warning"
    :title="t('close')" :negative-text="t('cancel')" :positive-text="t('discardSecret')"
    @positive-click="closeSecret"
  >{{ t("discardWarning") }}</NModal>

  <PrincipalDialog
    :show="showCreate"
    :principal="appendTarget"
    @done="onDialogDone"
    @close="closeDialog"
  />
</template>
<style scoped>
.api-intro {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-top: 18px;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: 11px;
  background: var(--surface);
  color: var(--muted);
  font-size: 12px;
  line-height: 19px;
}
.api-intro svg {
  flex: none;
  font-size: 15px;
  color: var(--accent);
  margin-top: 2px;
}
.secret-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.secret-row .n-input {
  flex: 1;
  min-width: 0;
}
.secret-footer {
  display: flex;
  justify-content: flex-end;
}
.empty-card {
  margin-top: 18px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: var(--surface);
  text-align: center;
  padding: 34px 20px;
}
.empty-card :deep(.n-card__content) {
  display: flex;
  flex-direction: column;
  align-items: center;
}
.empty-art {
  width: 48px;
  height: 48px;
  border-radius: 12px;
  background: var(--soft);
  color: var(--accent);
  display: grid;
  place-items: center;
  font-size: 22px;
  margin-bottom: 14px;
}
.empty-card h2 {
  margin: 0 0 4px;
}
.empty-card p {
  max-width: 380px;
  margin: 0 0 18px;
}
.grid {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 350px), 1fr));
  gap: 13px;
  margin-top: 18px;
}
.principal-card {
  height: auto;
  min-height: 240px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: var(--surface);
}
.principal-card :deep(.n-card__content) {
  padding: 14px 14px 9px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.principal-card:is(:hover, :focus-within) {
  border-color: var(--accent);
}
.card-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
}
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
.info h2 {
  font-size: 15px;
  margin: 0;
  line-height: 21px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.principal-id {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  line-height: 17px;
  color: var(--muted);
  margin: 3px 0 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.meta {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 11px;
  line-height: 18px;
  margin: 11px 0 9px;
}
.meta svg {
  flex: none;
  font-size: 13px;
}
.meta-sep {
  opacity: 0.6;
}
.token-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
}
.token-item {
  border: 1px solid var(--line);
  border-radius: 9px;
  padding: 10px 11px;
  background: color-mix(in srgb, var(--soft) 24%, var(--surface));
}
.token-top {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}
.token-id {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}
.token-actions {
  margin-left: auto;
  display: flex;
  gap: 2px;
}
.token-scopes {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 8px;
}
.token-noscope {
  font-size: 11px;
  color: var(--muted);
}
.token-dates {
  display: flex;
  flex-wrap: wrap;
  column-gap: 14px;
  row-gap: 2px;
  margin-top: 8px;
  font-size: 11px;
  line-height: 17px;
  color: var(--muted);
}
.token-empty {
  margin: 0;
  padding: 18px 0;
  text-align: center;
  font-size: 12px;
  color: var(--muted);
}
.principal-card footer {
  display: flex;
  justify-content: flex-end;
  border-top: 1px solid var(--line);
  margin-top: 10px;
  padding-top: 6px;
}
@media (max-width: 640px) {
  .grid {
    grid-template-columns: 1fr;
  }
  .secret-row {
    flex-wrap: wrap;
  }
  .secret-row .n-button {
    flex: 1;
  }
}
</style>
