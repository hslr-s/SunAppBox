import { openFromLibrary } from "./library-open.mjs";
// Chromium sees two non-secure LAN origins. All sockets stay on loopback.
import { chromium } from "playwright-core";
import { createServer, request } from "node:http";
import { once } from "node:events";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
const data = mkdtempSync(join(tmpdir(), "trust-"));
async function listen(server) {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  return server.address().port;
}
const probe = createServer();
const port = await listen(probe);
probe.close();
const host = "192.168.50.10";
const base = "http://" + host + ":" + port;
const site = "http://192.168.50.11:" + port;
let hits = 0;
const proxy = createServer((req, res) => {
  const u = new URL(req.url);
  if (u.origin === base) {
    const upstream = request(
      {
        hostname: "127.0.0.1",
        port,
        path: u.pathname + u.search,
        method: req.method,
        headers: req.headers,
      },
      (r) => {
        res.writeHead(r.statusCode, r.headers);
        r.pipe(res);
      },
    );
    upstream.on("error", () => {
      res.writeHead(502);
      res.end();
    });
    req.pipe(upstream);
  } else if (u.origin === site) {
    hits++;
    if (u.pathname === "/redirect") {
      res.writeHead(302, { Location: base + "/" });
      res.end();
      return;
    }
    res.setHeader("Content-Type", "text/html");
    res.end("<input><button onclick=\"window.open('/popup')\">test</button>");
  } else {
    res.writeHead(403);
    res.end();
  }
});
proxy.on("connect", (_, socket) => socket.destroy());
const proxyPort = await listen(proxy);
const proc = spawn("../bin/sun-appbox", [], {
  env: {
    ...process.env,
    APPBOX_ADDR: "127.0.0.1:" + port,
    APPBOX_DATA: data,
    APPBOX_WEB_DIR: "dist",
    APPBOX_ALLOWED_HOSTS: host,
    GIN_MODE: "release",
  },
});
let browser;
try {
  for (let k = 0; k < 80; k++) {
    if (
      await fetch("http://127.0.0.1:" + port + "/api/health").catch(() => null)
    )
      break;
    await new Promise((r) => setTimeout(r, 100));
  }
  browser = await chromium.launch({
    channel: "chrome",
    ignoreDefaultArgs: ["--disable-popup-blocking"],
    proxy: { server: "http://127.0.0.1:" + proxyPort },
  });
  const page = await browser.newPage({ locale: "zh-CN" });
  page.setDefaultTimeout(5000);
  await page.goto(base);
  assert.equal(await page.evaluate(() => isSecureContext), false);
  await page.getByLabel("用户名").fill("test");
  await page.getByLabel("密码").fill("fixture");
  await page.getByText("创建并进入").click();
  await page.locator("nav").waitFor();
  await page.evaluate(async (Website) => {
    const headers = { "X-AppBox": "1", "Content-Type": "application/json" };
    const { csrf } = await (await fetch("/api/session", { headers })).json();
    const saved = await fetch("/api/sites", {
      method: "POST",
      headers: { ...headers, "X-CSRF": csrf },
      body: JSON.stringify({ Name: "Fixture", Website, Compatible: true }),
    });
    if (!saved.ok) throw Error("fixture");
  }, site + "/");
  await page.reload();
  const card = page.locator(".grid .n-card");
  await openFromLibrary(page, card);
  const iframe = page.locator(".panes iframe");
  await iframe.waitFor();
  assert.equal(await iframe.getAttribute("credentialless"), null);
  assert.equal(await iframe.getAttribute("sandbox"), null);
  const input = page.frameLocator(".panes iframe").locator("input");
  await input.waitFor();
  assert(
    await input.evaluate(() => {
      localStorage.setItem("test", "persist");
      try {
        void parent.document;
        return false;
      } catch {}
      return self.origin === location.origin && !window.credentialless &&
        localStorage.getItem("test") === "persist";
    }),
  );
  const opened = page.context().waitForEvent("page", { timeout: 5000 });
  await page.frameLocator(".panes iframe").getByText("test").click();
  const popup = await opened;
  await popup.locator("input").waitFor({ timeout: 5000 });
  assert.equal(new URL(page.url()).origin, base);
  await popup.close();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(base);
  await card.locator("h2").click();
  const mobile = page.frameLocator(".viewer iframe").locator("input");
  await mobile.waitFor();
  assert(
    await mobile.evaluate(
      () =>
        !isSecureContext &&
        !window.credentialless &&
        localStorage.getItem("test") === "persist",
    ),
  );
  console.log("HTTP unsandboxed: desktop + phone, storage and popup OK");
} finally {
  await browser?.close();
  proc.kill();
  proxy.close();
  proxy.closeAllConnections();
  rmSync(data, { recursive: true, force: true });
}
