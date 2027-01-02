import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, realpathSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright-core";

const probe = createServer();
probe.listen(0, "127.0.0.1");
await once(probe, "listening");
const addr = "127.0.0.1:" + probe.address().port;
await new Promise((done) => probe.close(done));
const origin = "http://" + addr;
const root = mkdtempSync(join(realpathSync(tmpdir()), "appbox-community-"));
let child;
let browser;
async function start() {
  child = spawn(process.env.APPBOX_TEST_BIN || "../bin/sun-appbox", [], {
    env: { ...process.env, APPBOX_ADDR: addr, APPBOX_DATA: root, APPBOX_WEB_DIR: resolve("dist"),
      APPBOX_MYSQL_DSN: "", APPBOX_STORE_CATALOG: "", APPBOX_STORE_ACCELERATOR: "", GIN_MODE: "release" },
    stdio: "inherit",
  });
  for (let i = 0; i < 60; i++) {
    if ((await fetch(origin + "/api/health").catch(() => null))?.ok) return;
    await new Promise((done) => setTimeout(done, 100));
  }
  throw Error("preview startup timed out");
}
async function stop() {
  if (child && child.exitCode === null && !child.signalCode) {
    child.kill();
    await once(child, "exit");
  }
}
try {
  await start();
  browser = await chromium.launch({ channel: "chrome" });
  const page = await browser.newPage({ locale: "zh-CN", viewport: { width: 1440, height: 900 } });
  page.setDefaultTimeout(8000);
  page.on("pageerror", (error) => console.error(error));
  page.on("console", (msg) => { if (msg.type() === "error") console.error(msg.text()); });
  await page.goto(origin + "/store");
  await page.getByLabel("用户名").fill("fixture");
  await page.getByLabel("密码").fill("123");
  await page.getByRole("button", { name: "创建并进入" }).click();
  await page.locator("nav").waitFor({ timeout: 5000 });
  await page.locator(".community-store .store-card, .community-store .n-empty").first().waitFor();
  if (process.env.APPBOX_TEST_SCREENS) {
    await page.screenshot({path: join(process.env.APPBOX_TEST_SCREENS,"official-empty.png")});
  }
  await page.goto(origin + "/settings");
  const settings = page.getByRole("region", {name:"应用商店"});
  const source = settings.getByText("官方索引", {exact:true});
  await source.click();
  await page.getByText("自定义索引", {exact:true}).click();
  const url = settings.getByRole("textbox",{name:"索引 HTTPS 地址"});
  await url.fill("https://example.org/catalog.json");
  const toggle = settings.getByRole("switch",{name:"下载加速"});
  await toggle.click();
  const proxy = settings.getByRole("textbox",{name:"加速 HTTPS 地址"});
  await proxy.fill("https://example.org/download");
  await settings.getByRole("button",{name:"保存",exact:true}).click();
  await page.getByText("商店设置已保存").waitFor();
  await stop();
  await start();
  await page.reload();
  await url.waitFor();
  assert.equal(await url.inputValue(),"https://example.org/catalog.json");
  assert.equal(await proxy.inputValue(),"https://example.org/download");
  await settings.getByRole("button",{name:"恢复默认"}).click();
  await source.waitFor();
  assert.equal(await settings.getByRole("textbox",{name:"索引 HTTPS 地址"}).inputValue(),
    "https://sunappbox.github.io/store/catalog.json");
  assert.equal(await toggle.getAttribute("aria-checked"),"false");
  if (process.env.APPBOX_TEST_SCREENS) {
    await settings.screenshot({path: join(process.env.APPBOX_TEST_SCREENS,"store-settings.png")});
    await page.setViewportSize({width:390,height:850});
    await settings.screenshot({path: join(process.env.APPBOX_TEST_SCREENS,"store-settings-phone.png")});
    await page.setViewportSize({width:1440,height:900});
  }
  await page.goto(origin + "/store");
  await page.locator(".community-store .store-card, .community-store .n-empty").first().waitFor();
  const entry = {
    appId: "fixture.example", name: "Community Fixture", author: "fixture", description: "fixture text",
    version: "1.0.0", sha256: "a".repeat(64),
    url: "https://github.com/fixture/sunappbox-app-example/releases/download/v1/sunappbox-app.zip",
  };
  let installed;
  let installs = 0;
  await page.route(/\/api\/community(?:\/.*)?$/, async (route) => {
    if (route.request().url().endsWith("/install")) {
      installs++;
      const input = route.request().postDataJSON();
      assert(input.trusted);
      assert.equal(input.sha256, entry.sha256);
      if (installed) assert.equal(input.previousVersion, installed);
      installed = entry.version;
      return route.fulfill({ json: { id: "fixture-installation", warnings: ["NEWER_MANIFEST_MINOR"] } });
    }
    return route.fulfill({ json: { cached: true, stale: false, apps: [{
      ...entry, installationId: installed ? "fixture-installation" : undefined,
      installedVersion: installed, updatable: !!installed && installed !== entry.version,
    }] } });
  });
  await page.reload();
  await page.getByText("Community Fixture", { exact: true }).waitFor();
  await page.locator('[data-nav="/"]').click();
  await page.waitForURL(origin + "/");
  await page.locator('[data-nav="/store"]').click();
  await page.waitForURL(origin + "/store");
  await page.getByText("Community Fixture", { exact: true }).waitFor();
  await page.evaluate(() => localStorage.setItem("appbox.dark", "true"));
  await page.reload();
  await page.locator('html[data-theme="dark"]').waitFor({ state: "attached" });
  await page.getByText("Community Fixture", { exact: true }).waitFor();
  for (const width of [820, 390, 320, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  }
  await page.setViewportSize({ width: 390, height: 850 });
  await page.getByRole("link", { name: "应用库" }).click();
  await page.getByRole("link", { name: "应用商店" }).click();
  await page.getByText("Community Fixture", { exact: true }).waitFor();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("textbox", { name: "搜索应用" }).fill("absent");
  await page.getByText("没有匹配的应用").waitFor();
  await page.getByRole("textbox", { name: "搜索应用" }).fill("fixture");
  await page.getByRole("button", { name: "详情", exact: true }).click();
  await page.getByRole("link", { name: "GitHub 来源" }).waitFor();
  await page.getByRole("button", { name: "安装", exact: true }).click();
  await page.getByRole("button", { name: "取消", exact: true }).click();
  assert.equal(installs, 0);
  await page.getByRole("button", { name: "安装", exact: true }).click();
  await page.getByRole("button", { name: "确认信任并继续" }).click();
  await page.getByText("此应用使用较新的协议版本，部分功能可能不受支持", { exact: true }).first().waitFor();
  await page.locator(".store-modal").getByText("安装版本 1.0.0").waitFor();
  await page.keyboard.press("Escape");
  entry.version = "1.1.0";
  entry.sha256 = "b".repeat(64);
  await page.getByRole("button", { name: "刷新索引" }).click();
  await page.getByText("1.1.0", { exact: true }).waitFor();
  await page.getByRole("button", { name: "详情", exact: true }).click();
  await page.getByRole("button", { name: "更新", exact: true }).click();
  await page.getByRole("button", { name: "确认信任并继续" }).click();
  await page.getByText("此应用使用较新的协议版本，部分功能可能不受支持", { exact: true }).first().waitFor();
  await page.locator(".store-modal").getByText("安装版本 1.1.0").waitFor();
  assert.equal(installs, 2);
  console.log("Community UI: official index, persisted settings across restart, restore defaults, responsive grid, search, trust, install and update controls passed");
} finally {
  await browser?.close();
  await stop();
  rmSync(root, { recursive: true, force: true });
}
