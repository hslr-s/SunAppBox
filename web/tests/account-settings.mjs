import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright-core";

const bundle = resolve(process.argv[2]);
const data = await mkdtemp(join(tmpdir(), "appbox-account-"));
const probe = createServer().listen(0, "127.0.0.1");
await once(probe, "listening");
const address = "127.0.0.1:" + probe.address().port;
await new Promise(resolve => probe.close(resolve));
const base = "http://" + address;
const server = spawn(join(bundle, "sun-appbox"), [], {
  env: { PATH: process.env.PATH, APPBOX_DATA: data, APPBOX_ADDR: address, APPBOX_WEB_DIR: join(bundle, "dist"), GIN_MODE: "release" },
  stdio: "inherit",
});
let browser;
try {
  for (let i = 0; i < 60; i++) {
    if (await fetch(base + "/api/health").then(r => r.ok).catch(() => false)) break;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  browser = await chromium.launch({ channel: "chrome" });
  const page = await browser.newPage({ viewport: { width: 320, height: 760 } });
  const other = await browser.newPage();
  const button = (p, name) => p.getByRole("button", { name, exact: true });
  async function login(p, user, password, setup = false, valid = true) {
    await p.locator(".login").getByLabel("用户名", { exact: true }).fill(user);
    await p.locator(".login").getByLabel("密码", { exact: true }).fill(password);
    const response = p.waitForResponse(r => r.url().endsWith("/api/session") && r.request().method() === "POST");
    await button(p, setup ? "创建并进入" : "登录").click();
    assert.equal((await response).status(), valid ? 200 : 401);
    if (valid) await p.locator("nav").waitFor();
  }
  async function api(p, path, method = "GET", body, csrf = true) {
    return p.evaluate(async ({ path, method, body, csrf }) => {
      const headers = { "X-AppBox": "1", "Content-Type": "application/json" };
      const session = await (await fetch("/api/session", { headers })).json();
      if (csrf) headers["X-CSRF"] = session.csrf;
      const response = await fetch("/api/" + path, { method, headers, body: JSON.stringify(body) });
      return { status: response.status, data: response.status === 204 ? null : await response.json() };
    }, { path, method, body, csrf });
  }
  async function settings() {
    await page.goto(base + "/settings");
    await page.getByRole("heading", { name: "设置", exact: true }).waitFor();
    await page.getByRole("heading", { name: "内嵌设置", exact: true }).waitFor();
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  }
  const field = name => page.locator(".account-settings").getByLabel(name, { exact: true });
  const save = () => button(page.locator(".account-settings"), "保存").click();
  await page.goto(base);
  await login(page, "fixture", "old-pass", true);
  const embed = await api(page, "embed");
  await other.goto(base);
  await login(other, "fixture", "old-pass");
  assert.equal((await api(page, "account", "PUT", {}, false)).status, 403);
  await settings();
  const language = page.getByTestId("language");
  for (const locale of ["en-US", "zh-TW", "ja-JP", "ko-KR", "es-ES", "fr-FR", "ru-RU", "zh-CN"]) {
    const messages = JSON.parse(await readFile(new URL("../src/locales/" + locale + ".json", import.meta.url)));
    await language.selectOption(locale);
    await page.getByRole("heading", { name: messages.accountSecurity, exact: true }).waitFor();
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), locale);
  }
  await field("用户名").fill("fixture-new");
  await field("当前密码").fill("wrong-pass");
  await save();
  await page.getByText("当前密码错误。", { exact: true }).waitFor();
  await field("当前密码").fill("old-pass");
  await save();
  await page.locator(".login").waitFor();
  assert.equal((await api(other, "account")).status, 401);
  await login(page, "fixture", "old-pass", false, false);
  await login(page, "fixture-new", "old-pass");
  await page.setViewportSize({ width: 1440, height: 900 });
  await settings();
  await field("当前密码").fill("old-pass");
  for (const invalid of ["光🌞", "光".repeat(25)]) {
    await field("新密码").fill(invalid);
    await save();
    await page.locator(".account-settings").getByRole("alert").waitFor();
  }
  await field("新密码").fill("new-pass");
  await field("确认新密码").fill("mismatch");
  await save();
  await page.getByText("新密码不一致。", { exact: true }).waitFor();
  await field("确认新密码").fill("new-pass");
  await save();
  await page.locator(".login").waitFor();
  await login(page, "fixture-new", "old-pass", false, false);
  await login(page, "fixture-new", "new-pass");
  assert.deepEqual(await api(page, "embed"), embed);
  console.log("Account settings browser OK: 320/1440, CSRF, validation, rename, password change, revoked session, preserved embed settings");
} finally {
  await browser?.close();
  if (server.exitCode === null && !server.signalCode) {
    server.kill();
    await once(server, "exit");
  }
  await rm(data, { force: true, recursive: true });
}
