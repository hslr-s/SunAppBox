export type { Card, Preview, Session, EmbedConfig, NetworkPolicy } from "./types";
let csrf = "";
export function setToken(value: string) {
  csrf = value;
}
export function request<T>(
  path: string,
  method = "GET",
  body?: object,
  progress?: (n: number) => void,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, "/api/" + path);
    xhr.setRequestHeader("X-AppBox", "1");
    if (csrf) xhr.setRequestHeader("X-CSRF", csrf);
    xhr.responseType = "json";
    xhr.onload = () => {
      if (xhr.status === 401 && path !== "session")
        window.dispatchEvent(new Event("expired"));
      if (xhr.status >= 200 && xhr.status < 300) resolve(xhr.response);
      else reject(new Error(xhr.response?.code || `HTTP ${xhr.status}`));
    };
    xhr.onerror = () => reject(new Error("network"));
    if (progress)
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable)
          progress(Math.round((100 * e.loaded) / e.total));
      };
    if (body instanceof File) {
      xhr.setRequestHeader("Content-Type", body.type);
      xhr.send(body);
    } else if (body instanceof FormData) xhr.send(body);
    else {
      xhr.setRequestHeader("Content-Type", "application/json");
      xhr.send(JSON.stringify(body));
    }
  });
}

// Use the browser's canonical URL (including IDN conversion) for both saving
// and navigation. A catalog may later be served on a different hostname.
export function siteUrl(raw: string) {
  if (
    !/^https?:\/\/[^/?#]+/i.test(raw) ||
    /[\s\\\x00-\x1f\x7f]/.test(raw) ||
    raw.split(/[/?#]/)[2].includes("@")
  )
    return "";
  try {
    const u = new URL(raw);
    const host = u.hostname.replace(/\.$/, "");
    if (
      !host ||
      host === location.hostname.replace(/\.$/, "") ||
      u.username ||
      u.password ||
      u.port === "0" ||
      u.href.length > 4096
    )
      return "";
    if (
      !host.startsWith("[") &&
      (host.length > 253 ||
        host
          .split(".")
          .some((x) => !/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(x)))
    )
      return "";
    return u.href;
  } catch {
    return "";
  }
}

export function appIcon(id?: string) {
  return id && /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/.test(id)
    ? "/api/icons/" + id + ".png"
    : undefined;
}

export async function networkRequest(id: string, key: string, request: object, signal: AbortSignal) {
  const response = await fetch("/api/apps/" + encodeURIComponent(id) + "/network", {
    method: "POST",
    headers: { "X-AppBox": "1", "X-CSRF": csrf, "Content-Type": "application/json" },
    credentials: "same-origin",
    redirect: "error",
    signal,
    body: JSON.stringify({ runtimeKey: key, request }),
  });
  const result = await response.json();
  if (!response.ok) throw new Error(result.code || "networkFailed");
  return { status: result.status as number, body: result.body as string };
}

export function appWindowUrl(a: import("./types").Card) {
  return a.Kind === "online" ? siteUrl(a.URL) : "/workspace?app=" + encodeURIComponent(a.ID);
}
