<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";
import { networkRequest, siteUrl, type Card } from "./api/client";
import { t } from "./locales";
const props = defineProps<{ a: Card }>();
const frame = ref<HTMLIFrameElement>();
let pending: AbortController | undefined;
function resetBridge() { pending?.abort(); pending = undefined; }
watch(() => [props.a.URL, props.a.NetworkPolicy], resetBridge);
function receive(event: MessageEvent) {
  if (props.a.Kind !== "local" || !frame.value || event.source !== frame.value.contentWindow) return;
  const call = event.data;
  if (call?.type !== "appbox.network.request" || event.ports.length !== 1) return;
  const port = event.ports[0];
  const finish = (value: object) => { port.postMessage(value); port.close(); };
  const key = /^\/run\/[^/]+\/([a-f0-9]{64})\//.exec(props.a.URL)?.[1];
  if (!key || call.runtimeKey !== key || pending) {
    finish({ ok: false, error: pending ? "busy" : "networkDenied" });
    return;
  }
  const input = call.request;
  if (!input || typeof input.targetUrl !== "string" || input.targetUrl.length > 4096 ||
      (input.method !== undefined && (typeof input.method !== "string" || input.method.length > 8)) ||
      (input.body !== undefined && (typeof input.body !== "string" || input.body.length > 65536))) {
    finish({ ok: false, error: "invalidNetworkRequest" });
    return;
  }
  const headers: Record<string, string> = {};
  if (input.headers !== undefined) {
    if (!input.headers || typeof input.headers !== "object" || Object.keys(input.headers).length > 4) {
      finish({ ok: false, error: "invalidNetworkRequest" });
      return;
    }
    for (const [name, value] of Object.entries(input.headers)) {
      if (!["authorization", "accept", "content-type"].includes(name.toLowerCase()) || typeof value !== "string" || value.length > 4096) {
        finish({ ok: false, error: "invalidNetworkRequest" });
        return;
      }
      headers[name.toLowerCase()] = value;
    }
  }
  const controller = new AbortController();
  pending = controller;
  void networkRequest(props.a.ID, key, {
    targetUrl: input.targetUrl, method: input.method, body: input.body, headers,
  }, controller.signal).then(result => {
    if (!controller.signal.aborted) finish({ ok: true, ...result });
    else port.close();
  }).catch(error => {
    if (!controller.signal.aborted) finish({ ok: false, error: error.message });
    else port.close();
  }).finally(() => {
    if (pending === controller) pending = undefined;
  });
}
onMounted(() => window.addEventListener("message", receive));
onBeforeUnmount(() => {
  window.removeEventListener("message", receive);
  resetBridge();
});
</script>
<template>
  <p v-if="a.Kind === 'online' && !siteUrl(a.URL)">
    {{ t("invalidSite") }}
  </p>
  <iframe
    v-else
    ref="frame"
    @load="resetBridge"
    :title="a.Name"
    :key="a.ID + '|' + a.URL"
    :src="a.Kind === 'online' ? siteUrl(a.URL) : a.URL"
  ></iframe>
</template>
