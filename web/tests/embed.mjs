import { openFromLibrary } from "./library-open.mjs";
// Run from web after building ../bin/sun-appbox and dist.
// Simulates a Sun-Panel style popup embedding AppBox from another port on the
// same LAN IP, plus an unauthorized origin on the same IP.
import { chromium } from "playwright-core";
const hdr = (res, key) => Object.entries(res.headers).find(([k]) => k.toLowerCase() === key.toLowerCase())?.[1];
import { spawn } from "node:child_process";
import {
  mkdtempSync,
  rmSync,
  writeFileSync,
  realpathSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { once } from "node:events";
import { createServer } from "node:net";
import { createServer as createHTTPServer } from "node:http";
import assert from "node:assert/strict";

const data = mkdtempSync(join(realpathSync(tmpdir()), "appbox-embed-"));
async function freePort() {
  const srv = createServer();
  srv.listen(0, "127.0.0.1");
  await once(srv, "listening");
  const port = srv.address().port;
  srv.close();
  await once(srv, "close");
  return port;
}
const appPort = await freePort();
const base = "http://127.0.0.1:" + appPort;
let proc, browser;
const servers = [];

function parentServer(iframeSrc) {
  return createHTTPServer((req, res) => {
    res.writeHead(200, {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "no-store",
    });
    res.end(
      `<!doctype html><title>Sun-Panel popup</title><h1>Sun-Panel</h1><iframe id="box" src="${iframeSrc}" style="width:900px;height:700px;border:0"></iframe>`,
    );
  });
}
async function startParent(htmlServer) {
  htmlServer.listen(0, "127.0.0.1");
  await once(htmlServer, "listening");
  servers.push(htmlServer);
  return "http://127.0.0.1:" + htmlServer.address().port;
}

async function watchNetwork(page, match) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Page.enable");
  await cdp.send("Network.enable");
  const responses = [];
  const failures = [];
  cdp.on("Network.responseReceived", (e) => {
    if (match(e.response.url)) responses.push(e.response);
  });
  cdp.on("Network.loadingFailed", (e) => failures.push(e));
  return { responses, failures, cdp };
}

async function frameLoaded(page) {
  for (const frame of page.frames()) {
    if (!frame.url().startsWith(base)) continue;
    try {
      const ok = await frame.evaluate(
        () => !!document.querySelector("nav,.login,.panel"),
      );
      if (ok) return frame;
    } catch {}
  }
  return null;
}

try {
  proc = spawn("../bin/sun-appbox", [], {
    env: {
      ...process.env,
      APPBOX_DATA: join(data, "data"),
      APPBOX_ADDR: "127.0.0.1:" + appPort,
      APPBOX_WEB_DIR: "dist",
      GIN_MODE: "release",
    },
    stdio: "inherit",
  });
  for (let i = 0; i < 60; i++) {
    await new Promise((r) => setTimeout(r, 100));
    assert.equal(proc.exitCode, null);
    if (await fetch(base + "/api/health").catch(() => null)) break;
  }
  const allowedParent = await startParent(parentServer(base + "/"));
  const deniedParent = await startParent(parentServer(base + "/"));
  const allowedOrigin = allowedParent; // same IP, different port

  browser = await chromium.launch({ channel: "chrome", headless: true });
  const context = await browser.newContext({
    viewport: { width: 1280, height: 900 },
  });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);

  // 1. Default OFF: X-Frame-Options DENY + CSP frame-ancestors 'none'.
  const blocked = await watchNetwork(page, (u) => u === base + "/");
  await page.goto(allowedParent);
  await page.waitForTimeout(600);
  assert.equal(await frameLoaded(page), null, "default policy must block iframe");
  assert(blocked.responses.length > 0, "no AppBox document response");
  assert.equal(
    hdr(blocked.responses[0], "X-Frame-Options"),
    "DENY",
    "default XFO",
  );
  assert(
    hdr(blocked.responses[0], "Content-Security-Policy").includes(
      "frame-ancestors 'none';",
    ),
    "default CSP",
  );
  console.log("default framing protection OK");

  // 2. Configure via the Naive UI settings page in a top-level tab.
  await page.goto(base + "/settings");
  await page.getByLabel("用户名").fill("test");
  await page.getByLabel("密码").fill("光🌞1");
  await page.getByRole("button", { name: "创建并进入" }).click();
  await page.locator("nav").waitFor();
  await page.getByRole("heading", { name: "内嵌设置", exact: true }).waitFor();
  await page.getByText("点击劫持").first().waitFor();
  assert.equal(await page.locator(".n-switch").getAttribute("aria-checked"), "false");
  await page.getByPlaceholder("例如 http://192.168.1.10:8080 或 https://panel.example.com").fill(allowedOrigin);
  await page.getByRole("button", { name: "添加来源" }).click();
  await page.locator(".n-switch").click();
  await page.getByRole("button", { name: "保存设置" }).click();
  await page.getByText("内嵌设置已保存").waitFor();
  await page.reload();
  await page.locator(".n-switch").waitFor();
  assert.equal(await page.locator(".n-switch").getAttribute("aria-checked"), "true");
  await page.getByText(allowedOrigin, { exact: true }).waitFor();
  console.log("settings UI, persistence and risk notice OK");

  // 3. Install a local app to verify internal iframes while embedded.
  const login = await fetch(base + "/api/session", {
    method: "POST",
    headers: { "X-AppBox": "1", "Content-Type": "application/json" },
    body: JSON.stringify({ user: "test", password: "光🌞1" }),
  });
  assert.equal(login.status, 200);
  const { csrf } = await login.json();
  const cookie = login.headers.get("set-cookie").split(";")[0];
  const form = new FormData();
  form.append(
    "index.html",
    new Blob(["<!doctype html><title>InnerApp</title><p>hello from inner app</p>"], {
      type: "text/html",
    }),
    "index.html",
  );
  const install = await fetch(
    base + "/api/apps?mode=html&name=Inner&icon=&description=&entry=index.html",
    {
      method: "POST",
      headers: { "X-AppBox": "1", "X-CSRF": csrf, Cookie: cookie },
      body: form,
    },
  );
  assert.equal(install.status, 201, await install.text());

  // 4. Authorized Sun-Panel popup: login inside iframe and open an internal app.
  const panelCtx = await browser.newContext({
    viewport: { width: 1280, height: 900 },
  });
  const panel = await panelCtx.newPage();
  panel.setDefaultTimeout(8000);
  const allowedNet = await watchNetwork(
    panel,
    (u) => u.startsWith(base + "/") || u.includes("/run/"),
  );
  await panel.goto(allowedParent);
  assert(await frameLoaded(panel), "authorized origin must load AppBox iframe");
  const box = panel.frameLocator("#box");
  assert.equal(
    hdr(allowedNet.responses.find((r) => r.url === base + "/"), "X-Frame-Options"),
    undefined,
    "XFO must be omitted when embedding is allowed",
  );
  assert(
    hdr(allowedNet.responses.find((r) => r.url === base + "/"), "Content-Security-Policy").includes(
        "frame-ancestors " + allowedOrigin,
      ),
    "CSP must list only allowed origin",
  );

  // Login inside the embedded AppBox (same-site LAN, different port).
  await box.getByLabel("用户名").fill("test");
  await box.getByLabel("密码").fill("光🌞1");
  await box.getByRole("button", { name: "登录", exact: true }).click();
  await box.locator("nav").waitFor();
  const cookies = await panelCtx.cookies();
  const sessionCookie = cookies.find((c) => c.name === "appbox");
  assert(sessionCookie, "session cookie set inside iframe");
  assert.equal(sessionCookie.sameSite, "Strict", "SameSite must stay Strict");
  assert.equal(sessionCookie.httpOnly, true);
  assert.equal(sessionCookie.path, "/api");
  console.log("authorized popup login and SameSite=Strict OK");

  // Open the installed local app from the library inside the embedded AppBox.
  await box.getByText("Inner", { exact: true }).first().waitFor();
  await openFromLibrary(box, box.locator(".app-card").first());
  await box.frameLocator('iframe[src*="/run/"]').getByText("hello from inner app").waitFor();
  const run = allowedNet.responses.find((r) => r.url.includes("/run/"));
  assert(run, "no /run response observed");
  assert.equal(hdr(run, "X-Frame-Options"), undefined, "inner XFO omitted");
  assert(
    !hdr(run, "Content-Security-Policy").includes("sandbox"),
    "inner sandbox removed",
  );
  assert(
    hdr(run, "Content-Security-Policy").includes(
      "frame-ancestors 'self' " + allowedOrigin,
    ),
    "inner frame-ancestors must cover outer ancestor chain",
  );
  console.log("internal app inside embedded AppBox OK");

  // 5. Unauthorized origin on the same IP is blocked even with a valid session.
  const denied = await panelCtx.newPage();
  const deniedNet = await watchNetwork(denied, (u) => u === base + "/");
  await denied.goto(deniedParent);
  await denied.waitForTimeout(600);
  assert.equal(
    await frameLoaded(denied),
    null,
    "unauthorized origin must be blocked",
  );
  const deniedResponse = deniedNet.responses.find((r) => r.url === base + "/");
  assert(deniedResponse, "no response for denied parent");
  assert(
    hdr(deniedResponse, "Content-Security-Policy").includes(
      "frame-ancestors " + allowedOrigin,
    ),
    "CSP must not include denied origin",
  );
  assert(
    !hdr(deniedResponse, "Content-Security-Policy").includes(
      "frame-ancestors " + deniedParent,
    ),
    "denied origin must not be in CSP",
  );
  console.log("unauthorized origin blocked OK");

  // 6. Other security headers and API guards remain intact.
  const health = await fetch(base + "/api/health");
  assert.equal(health.headers.get("cross-origin-opener-policy"), "same-origin");
  const crossed = await fetch(base + "/api/apps", {
    headers: {
      "X-AppBox": "1",
      "X-CSRF": csrf,
      Cookie: cookie,
      Origin: allowedOrigin,
      "Sec-Fetch-Site": "cross-site",
    },
  });
  assert.equal(crossed.status, 403, "cross-site API must stay blocked");
  console.log("security isolation preserved OK");
} finally {
  if (browser) await browser.close();
  for (const srv of servers) {
    srv.close();
    await once(srv, "close");
  }
  if (proc && proc.exitCode === null && !proc.signalCode) {
    proc.kill();
    await once(proc, "exit");
  }
  rmSync(data, { recursive: true, force: true });
}
