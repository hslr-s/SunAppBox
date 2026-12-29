import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright-core";

const bundle = resolve(process.argv[2]);
const data = await mkdtemp(join(tmpdir(), "appbox-package-"));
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
  page.setDefaultTimeout(7000);
  const button = (p, name) => p.getByRole("button", { name, exact: true });
  const card = name => page.locator(".app-card").filter({ has: page.getByRole("heading", { name, exact: true }) });
  const dialog = page.locator(".n-modal");
  const source = () => dialog.locator('input[type=file][accept=".html,.htm,.zip"]');
  const native = async (version, name) => {
    const dir = join(data, "fixture-" + version);
    await mkdir(dir);
    await writeFile(join(dir, "app.json"), JSON.stringify({
      appJsonVersion: "1.0", version, author: "fixture", appId: "fixture.demo",
      appInfo: { appName: "Native fixture" }, entry: "index.html",
    }));
    await writeFile(join(dir, "index.html"), `<h1>${name}</h1><a id="download" href="data:text/plain,fixture" download="fixture.txt">Save file</a>`);
    const zip = dir + ".zip";
    execFileSync("/usr/bin/zip", ["-q", zip, "app.json", "index.html"], { cwd: dir });
    return zip;
  };
  const first = await native("1.0.0", "Old native");
  const next = await native("1.1.0", "New native");
  await page.goto(base);
  await page.locator(".login").getByLabel("用户名", { exact: true }).fill("fixture");
  await page.locator(".login").getByLabel("密码", { exact: true }).fill("test-123");
  await button(page, "创建并进入").click();
  await page.locator("nav").waitFor();

  async function begin(file) {
    await button(page, "添加应用").click();
    await source().setInputFiles(file);
    await button(dialog, "下一步").click();
    await dialog.getByLabel("AppID", { exact: true }).waitFor();
  }
  await begin(first);
  assert.equal(await dialog.getByLabel("AppID", { exact: true }).inputValue(), "fixture.demo");
  const downloads = dialog.getByRole("switch", { name: "允许下载" });
  assert.equal(await downloads.getAttribute("aria-checked"), "false");
  await downloads.click();
  await button(dialog, "添加应用").click();
  await card("Native fixture").waitFor();

  await begin(first);
  await button(dialog, "添加应用").click();
  await dialog.getByText(/应用 ID 已存在/).waitFor().catch(async err => {
    console.error(await dialog.innerText());
    throw err;
  });
  await button(dialog, "上传新版").click();
  await source().setInputFiles(first);
  await button(dialog, "下一步").click();
  await dialog.getByText("新版版本必须更高。", { exact: true }).waitFor();
  await button(dialog, "取消").click();

  await begin({name:"keep.html",mimeType:"text/html",buffer:Buffer.from('<input id="state" value="original">')});
  await button(dialog, "添加应用").click();
  await card("keep").waitFor();
  await page.setViewportSize({ width: 1440, height: 900 });
  await button(card("keep"), "在工作台打开").click();
  await page.locator("nav .n-menu-item").first().click();
  await button(card("Native fixture"), "在工作台打开").click();
  const keep = page.frameLocator('iframe[title="keep"]').locator("#state");
  await keep.fill("retained");
  const frame = page.frameLocator('iframe[title="Native fixture"]');
  await frame.getByText("Old native").waitFor();
  const iframe = page.locator('iframe[title="Native fixture"]');
  assert.equal(await iframe.getAttribute("sandbox"), "allow-scripts allow-downloads");
  assert.equal(await page.locator('iframe[title="keep"]').getAttribute("sandbox"), "allow-scripts");
  const run = await page.request.get(new URL(await iframe.getAttribute("src"), base).href);
  assert.match(run.headers()["content-security-policy"], /^sandbox allow-scripts allow-downloads;/);
  const download = page.waitForEvent("download", { timeout: 7000 });
  await frame.getByText("Save file").click();
  assert.equal((await download).suggestedFilename(), "fixture.txt");
  await page.locator("nav .n-menu-item").first().click();
  await card("Native fixture").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("上传新版", {exact:true}).click();
  await source().setInputFiles(next);
  await button(dialog, "下一步").click();
  await dialog.getByText(/1\.0\.0 → 1\.1\.0/).waitFor();
  await button(dialog, "上传新版").click();
  await dialog.waitFor({ state: "detached" });
  await button(card("Native fixture"), "在工作台打开").click();
  await frame.getByText("New native").waitFor();
  assert.equal(await keep.inputValue(), "retained");
  const beforeToggle = await iframe.getAttribute("src");
  await page.locator("nav .n-menu-item").first().click();
  await card("Native fixture").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("编辑应用", { exact: true }).click();
  const policy = dialog.getByRole("switch", { name: "允许下载" });
  assert.equal(await policy.getAttribute("aria-checked"), "true");
  await policy.click();
  await dialog.getByText(/更新会重新加载/).waitFor();
  await button(dialog, "保存").click();
  await dialog.waitFor({ state: "detached" });
  await button(card("Native fixture"), "在工作台打开").click();
  await frame.getByText("New native").waitFor();
  assert.equal(await iframe.getAttribute("sandbox"), "allow-scripts");
  assert.notEqual(await iframe.getAttribute("src"), beforeToggle);
  const revoked = await page.request.get(new URL(beforeToggle, base).href);
  assert.equal(revoked.status(), 403);
  const strict = await page.request.get(new URL(await iframe.getAttribute("src"), base).href);
  assert.match(strict.headers()["content-security-policy"], /^sandbox allow-scripts;/);
  assert.equal(await keep.inputValue(), "retained");
  await frame.getByText("New native").evaluate(el => { el.dataset.marker = "keep-native"; });
  await page.locator("nav .n-menu-item").first().click();
  await card("keep").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("上传新版", { exact: true }).click();
  await source().setInputFiles({ name: "keep.html", mimeType: "text/html", buffer: Buffer.from("<p>New plain</p>") });
  await button(dialog, "下一步").click();
  await dialog.getByText(/1\.0\.0 → 1\.0\.1/).waitFor();
  await button(dialog, "上传新版").click();
  await dialog.waitFor({ state: "detached" });
  await button(card("keep"), "在工作台打开").click();
  await page.frameLocator('iframe[title="keep"]').getByText("New plain").waitFor();
  assert.equal(await frame.getByText("New native").getAttribute("data-marker"), "keep-native");
  await page.locator("nav .n-menu-item").first().click();
  await card("keep").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("编辑应用", { exact: true }).click();
  assert.equal(await policy.getAttribute("aria-checked"), "false");
  await policy.click();
  await button(dialog, "保存").click();
  await dialog.waitFor({ state: "detached" });
  await button(card("keep"), "在工作台打开").click();
  await page.frameLocator('iframe[title="keep"]').getByText("New plain").waitFor();
  assert.equal(await page.locator('iframe[title="keep"]').getAttribute("sandbox"), "allow-scripts allow-downloads");
  assert.equal(await frame.getByText("New native").getAttribute("data-marker"), "keep-native");
  console.log("Package browser OK: mobile native import, duplicate guidance, same version refused, sandbox download, upgrade, unrelated iframe state retained");
} finally {
  await browser?.close();
  if (server.exitCode === null && !server.signalCode) {
    server.kill();
    await once(server, "exit");
  }
  await rm(data, { force: true, recursive: true });
}
