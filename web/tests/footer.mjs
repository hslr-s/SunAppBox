// Run from web with APPBOX_TEST_BIN and APPBOX_TEST_WEB pointing to the matched build.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium } from "playwright-core";

const data = mkdtempSync(join(tmpdir(), "appbox-footer-"));
const probe = createServer();
probe.listen(0, "127.0.0.1");
await once(probe, "listening");
const address = "127.0.0.1:" + probe.address().port;
await new Promise(resolve => probe.close(resolve));
const base = "http://" + address;
let proc, browser;
async function start() {
  proc = spawn(process.env.APPBOX_TEST_BIN || "../bin/sun-appbox", [], {
    env: {
      ...process.env, APPBOX_DATA: data, APPBOX_ADDR: address,
      APPBOX_WEB_DIR: process.env.APPBOX_TEST_WEB || "dist",
      APPBOX_MYSQL_DSN: "", APPBOX_ALLOWED_HOSTS: "", GIN_MODE: "release",
    },
    stdio: "inherit",
  });
  for (let i = 0; i < 60; i++) {
    assert.equal(proc.exitCode, null);
    if ((await fetch(base + "/api/health").catch(() => null))?.ok) return;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw new Error("server startup timeout");
}
async function stop() {
  if (proc?.exitCode === null && !proc.signalCode) {
    const ended = once(proc, "exit");
    proc.kill();
    await ended;
  }
}

try {
  await start();
  browser = await chromium.launch({ channel: "chrome" });
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  await page.addInitScript(() => localStorage.setItem("appbox.locale", "en-US"));
  await page.route(/^https?:\/\//, route =>
    new URL(route.request().url()).origin === base ? route.continue() : route.abort());
  await page.goto(base + "/settings");
  const footer = page.locator("footer.custom-footer");
  await page.locator(".login").waitFor();
  assert.equal(await footer.count(), 0);
  await page.getByLabel("Username", { exact: true }).fill("fixture");
  await page.getByLabel("Password", { exact: true }).fill("fixture");
  await page.locator(".login button[type=submit]").click();
  const panel = page.getByRole("region", { name: "Custom footer" });
  const save = panel.getByRole("button", { name: "Save", exact: true });
  const text = panel.getByRole("textbox", { name: "Footer text" });
  const url = panel.getByRole("textbox", { name: "Footer link (optional)" });
  const rawText = '<img src=x onerror="window.footerUnsafe=true"> Example';
  await text.waitFor();
  assert.equal(await footer.count(), 0);
  await text.fill(rawText);
  await url.fill("javascript:alert(1)");
  await save.click();
  await panel.getByRole("alert").waitFor();
  assert.equal(await footer.count(), 0);
  await url.fill("https://example.org/about?lang=en#footer");
  await save.click();
  const link = footer.getByRole("link");
  await link.waitFor();
  assert.equal(await link.innerText(), rawText);
  assert.equal(await footer.locator("img").count(), 0);
  assert.equal(await link.getAttribute("target"), "_blank");
  assert.equal(await link.getAttribute("rel"), "noopener noreferrer");
  assert.equal(await link.getAttribute("href"), "https://example.org/about?lang=en#footer");
  await page.goto(base + "/workspace");
  await footer.waitFor();
  const pane = await page.locator(".workspace").boundingBox();
  const row = await footer.boundingBox();
  assert.ok(row.y >= pane.y + pane.height - 1 && row.y + row.height <= 900);
  assert.ok(row.height <= 25);
  await stop();
  await start();
  await page.goto(base + "/");
  await footer.waitFor();
  assert.equal(await link.innerText(), rawText);
  await page.setViewportSize({ width: 320, height: 720 });
  await page.evaluate(() => localStorage.setItem("appbox.dark", "true"));
  await page.reload();
  await footer.waitFor();
  assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  const guest = await browser.newPage();
  await guest.goto(base);
  await guest.locator(".login").waitFor();
  assert.equal(await guest.locator("footer.custom-footer").count(), 0);
  await page.goto(base + "/settings");
  await panel.getByRole("button", { name: "Clear and hide" }).click();
  await footer.waitFor({ state: "detached" });
  await page.reload();
  await text.waitFor();
  assert.equal(await text.inputValue(), "");
  assert.equal(await url.inputValue(), "");
  assert.equal(await footer.count(), 0);
  console.log("Footer desktop/mobile, authentication, restart, safe link, text rendering, and clear passed");
} finally {
  await browser?.close();
  await stop();
  rmSync(data, { recursive: true, force: true });
}
