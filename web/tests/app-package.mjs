import { openFromLibrary } from "./library-open.mjs";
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
  const native = async (version, name, protocol = "1.0") => {
    const dir = join(data, "fixture-" + version);
    await mkdir(dir);
    await writeFile(join(dir, "app.json"), JSON.stringify({
      appJsonVersion: protocol, version, author: "fixture", appId: "fixture.demo",
      ...(protocol !== "1.0" ? { futureField: true } : {}),
      appInfo: { appName: "Native fixture" }, entry: "index.html",
    }));
    await writeFile(join(dir, "index.html"), `<h1>${name}</h1><a id="download" href="data:text/plain,fixture" download="fixture.txt">Save file</a>
      <button id="fullscreen">Fullscreen fixture</button>`);
    const zip = dir + ".zip";
    execFileSync("/usr/bin/zip", ["-q", zip, "app.json", "index.html"], { cwd: dir });
    return zip;
  };
  const first = await native("1.0.0", "Old native", "1.1");
  const next = await native("1.1.0", "New native", "1.10");
  const future = await native("1.2.0", "Future native", "2.0");
  const requiresUpgrade = "此应用需要更高版本的光匣，请升级光匣后再安装";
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
  await button(page, "添加应用").click();
  await source().setInputFiles(future);
  await button(dialog, "下一步").click();
  await dialog.getByText(requiresUpgrade, { exact: true }).waitFor();
  await button(dialog, "取消").click();
  await begin(first);
  await dialog.getByText("此应用使用较新的协议版本，部分功能可能不受支持",{exact:true}).waitFor();
  assert.equal(await dialog.getByLabel("AppID", { exact: true }).inputValue(), "fixture.demo");
  const downloads = dialog.getByRole("switch", { name: "允许下载" });
  assert.equal(await downloads.getAttribute("aria-checked"), "false");
  await downloads.click();
  await button(dialog, "添加应用").click();
  await card("Native fixture").locator(".info h2 + .card-subtitle").getByText("1.0.0", { exact: true }).waitFor();
  assert.equal(await card("Native fixture").locator(".meta .meta-label").textContent(), "本地应用");
  assert.equal(await card("Native fixture").getByText("本地应用", { exact: true }).count(), 1);
  assert.equal(await card("Native fixture").locator(".meta").getByText("1.0.0", { exact: true }).count(), 0);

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
  await openFromLibrary(page, card("keep"));
  await page.locator("nav .n-menu-item").first().click();
  await openFromLibrary(page, card("Native fixture"));
  const keep = page.frameLocator('iframe[title="keep"]').locator("#state");
  await keep.fill("retained");
  const frame = page.frameLocator('iframe[title="Native fixture"]');
  await frame.getByText("Old native").waitFor();
  const iframe = page.locator('iframe[title="Native fixture"]');
  assert.equal(await iframe.getAttribute("sandbox"), null);
  assert.equal(await page.locator('iframe[title="keep"]').getAttribute("sandbox"), null);
  const run = await page.request.get(new URL(await iframe.getAttribute("src"), base).href);
  assert.doesNotMatch(run.headers()["content-security-policy"], /sandbox/);
  const download = page.waitForEvent("download", { timeout: 7000 });
  await frame.getByText("Save file").click();
  assert.equal((await download).suggestedFilename(), "fixture.txt");
  await page.locator("nav .n-menu-item").first().click();
  await card("Native fixture").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("上传新版", {exact:true}).click();
  await source().setInputFiles(future);
  await button(dialog, "下一步").click();
  await dialog.getByText(requiresUpgrade, { exact: true }).waitFor();
  await source().setInputFiles(next);
  await button(dialog, "下一步").click();
  await dialog.getByText(/1\.0\.0 → 1\.1\.0/).waitFor();
  await dialog.getByText("此应用使用较新的协议版本，部分功能可能不受支持",{exact:true}).waitFor();
  await button(dialog, "上传新版").click();
  await dialog.waitFor({ state: "detached" });
  await card("Native fixture").locator(".info h2 + .card-subtitle").getByText("1.1.0", { exact: true }).waitFor();
  await openFromLibrary(page, card("Native fixture"));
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
  await openFromLibrary(page, card("Native fixture"));
  await frame.getByText("New native").waitFor();
  assert.equal(await iframe.getAttribute("sandbox"), null);
  assert.notEqual(await iframe.getAttribute("src"), beforeToggle);
  const revoked = await page.request.get(new URL(beforeToggle, base).href);
  assert.equal(revoked.status(), 403);
  const strict = await page.request.get(new URL(await iframe.getAttribute("src"), base).href);
  assert.doesNotMatch(strict.headers()["content-security-policy"], /sandbox/);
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
  await openFromLibrary(page, card("keep"));
  await page.frameLocator('iframe[title="keep"]').getByText("New plain").waitFor();
  assert.equal(await frame.getByText("New native").getAttribute("data-marker"), "keep-native");
  await page.locator("nav .n-menu-item").first().click();
  await card("keep").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("编辑应用", { exact: true }).click();
  assert.equal(await policy.getAttribute("aria-checked"), "false");
  await policy.click();
  await button(dialog, "保存").click();
  await dialog.waitFor({ state: "detached" });
  await openFromLibrary(page, card("keep"));
  await page.frameLocator('iframe[title="keep"]').getByText("New plain").waitFor();
  assert.equal(await page.locator('iframe[title="keep"]').getAttribute("sandbox"), null);
  assert.equal(await frame.getByText("New native").getAttribute("data-marker"), "keep-native");
  await page.locator("nav .n-menu-item").first().click();
  await openFromLibrary(page, card("Native fixture"));
  await frame.getByText("New native").waitFor();
  assert.equal(await iframe.getAttribute("sandbox"), null);
  assert.equal(await iframe.getAttribute("allow"), null);
  assert.equal(await frame.getByText("New native").getAttribute("data-marker"), "keep-native");

  const site = "https://frame-fixture.example.invalid/";
  await page.route("https://frame-fixture.example.invalid/**", route =>
    route.fulfill({ contentType: "text/html", body: route.request().url() === site
      ? '<form action="/submitted"><button>Submit fixture</button></form>'
      : '<p>Form submitted</p>' }));
  await page.evaluate(async (Website) => {
    const headers = { "X-AppBox": "1", "Content-Type": "application/json" };
    const { csrf } = await (await fetch("/api/session", { headers })).json();
    const saved = await fetch("/api/sites", {
      method: "POST", headers: { ...headers, "X-CSRF": csrf },
      body: JSON.stringify({ Name: "Form fixture", Website }),
    });
    if (!saved.ok) throw Error("site fixture");
    const desk = await fetch("/api/desks", {
      method: "POST", headers: { ...headers, "X-CSRF": csrf },
      body: JSON.stringify({ Name: "Target fixture", Layout: {
        IDs: [], Max: "", Single: false, Grid: { X: 50, Y: 50, Stack: false },
        Columns: { Enabled: false, Widths: {} },
      } }),
    });
    if (!desk.ok) throw Error("desk fixture");
  }, site);
  await page.goto(base);
  await card("Form fixture").waitFor();
  assert.equal(await card("Form fixture").locator(".meta-local").count(), 0);
  await card("Form fixture").locator(".info h2 + .card-subtitle").getByText("在线网站", { exact: true }).waitFor();
  assert.equal(await card("Form fixture").getByText("在线网站", { exact: true }).count(), 1);
  assert.equal(await card("Form fixture").locator(".meta .meta-label").textContent(), "网址");
  assert.equal((await card("Form fixture").locator(".meta-label + .meta-url").textContent()).trim(), site);
  const help = card("Form fixture").locator(".meta-url + .site-info");
  await help.focus();
  await page.getByText(/内容由第三方提供/).waitFor();
  await help.press("Escape");

  const savedNav = page.locator('nav [data-nav^="/desk/"]').filter({ hasText: "Target fixture" });
  await savedNav.waitFor();
  assert.ok(await savedNav.evaluate(el => el.compareDocumentPosition(
    document.querySelector('nav [data-nav="desk:new"]')) & Node.DOCUMENT_POSITION_FOLLOWING));

  for (const [theme, local, online] of [
    ["light", "rgb(39, 100, 69)", "rgb(147, 76, 24)"],
    ["dark", "rgb(155, 215, 173)", "rgb(245, 191, 133)"],
  ]) {
    const colors = await page.evaluate(theme => {
      const root = document.documentElement;
      const previous = root.dataset.theme;
      root.dataset.theme = theme;
      const colors = [".meta-local", ".meta-online"].map(selector =>
        getComputedStyle(document.querySelector(selector)).color);
      root.dataset.theme = previous;
      return colors;
    }, theme);
    assert.deepEqual(colors, [local, online]);
  }
  assert.equal(await page.locator('nav [data-nav="desks"] small').count(), 0);
  await openFromLibrary(page, card("Form fixture"));
  const online = page.frameLocator('iframe[title="Form fixture"]');
  await online.getByRole("button", { name: "Submit fixture" }).click();
  await online.getByText("Form submitted").waitFor();
  assert.equal(await page.locator('iframe[title="Form fixture"]').getAttribute("sandbox"), null);

  // Direct and new-window actions must leave the active workspace mounted.
  await page.setViewportSize({ width: 820, height: 830 });
  await page.locator("nav .n-menu-item").first().click();
  const retained = await page.locator('.workspace iframe[title="Form fixture"]').elementHandle();
  const openMenu = async name => {
    await button(card(name), "打开").click();
    return page.locator(".n-dropdown-menu");
  };
  const menu = await openMenu("Native fixture");
  for (const [first, second] of [["直接打开", "新建工作台"], ["新建工作台", "Target fixture"], ["Target fixture", "新窗口打开"]]) {
    const next = await menu.getByText(second, { exact: true }).elementHandle();
    assert.ok(await menu.getByText(first, { exact: true }).evaluate((el, next) =>
      el.compareDocumentPosition(next) & Node.DOCUMENT_POSITION_FOLLOWING, next));
  }
  await menu.getByText("直接打开", { exact: true }).click();
  await page.locator(".viewer iframe").waitFor();
  assert.equal(await page.locator(".viewer iframe").getAttribute("sandbox"), null);
  assert.equal(await retained.evaluate(el => el.isConnected), true);
  await page.locator(".viewer-tools").getByRole("button", { name: "应用库" }).click();
  await card("Native fixture").waitFor();
  const popupPromise = page.context().waitForEvent("page", { timeout: 7000 });
  await (await openMenu("Native fixture")).getByText("新窗口打开", { exact: true }).click();
  const popup = await popupPromise;
  await popup.setViewportSize({ width: 820, height: 830 });
  popup.setDefaultTimeout(7000);
  await popup.frameLocator(".standalone-view iframe").getByText("New native").waitFor();
  assert.equal(await popup.evaluate(() => window.opener === null), true);
  assert.equal(await popup.locator(".standalone-view iframe").getAttribute("sandbox"), null);
  await popup.close();
  assert.equal(await retained.evaluate(el => el.isConnected), true);
  await page.setViewportSize({ width: 320, height: 740 });
  await button(card("Native fixture"), "打开").click();
  await page.locator(".viewer iframe").waitFor();
  assert.equal(await page.locator(".n-dropdown-menu").count(), 0);
  await page.locator(".viewer-tools").getByRole("button", { name: "应用库" }).click();
  await card("Native fixture").waitFor();

  await page.setViewportSize({ width: 820, height: 830 });
  await (await openMenu("Native fixture")).getByText("Target fixture", { exact: true }).click();
  await page.locator(".workspace .desk-name").getByText("Target fixture", { exact: true }).waitFor();
  await page.locator('.workspace iframe[title="Native fixture"]:visible').waitFor();
  assert.equal(await page.locator('.workspace iframe[title="Form fixture"]:visible').count(), 0);

  await page.setViewportSize({ width: 762, height: 830 });
  const brand = page.locator("nav .brand");
  await brand.getByText("光匣", { exact: true }).waitFor();
  assert.ok(await brand.evaluate(el => {
    const label = el.querySelector("strong");
    const subtitle = el.querySelector(".brand-name span");
    const titleBox = label.getBoundingClientRect(), subtitleBox = subtitle.getBoundingClientRect();
    return titleBox.right <= el.closest("nav").getBoundingClientRect().right &&
      subtitleBox.left === titleBox.left && subtitleBox.top >= titleBox.bottom &&
      getComputedStyle(label).fontSize === "18px" && getComputedStyle(subtitle).fontSize === "12px";
  }));
  await page.locator("nav .fold").click();
  assert.equal(await brand.locator("strong").count(), 0);
  assert.equal(await brand.locator("img").getAttribute("alt"), "SunAppBox（光匣）");
  await page.locator("nav .fold").click();
  await page.getByTestId("language").selectOption("zh-TW");
  await brand.getByText("光匣", { exact: true }).waitFor();
  await page.getByTestId("language").selectOption("en-US");
  await brand.getByText("SunAppBox", { exact: true }).waitFor();
  assert.equal(await brand.locator(".brand-name span").count(), 0);
  await page.getByTestId("language").selectOption("zh-CN");
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto(base);
  await button(card("Form fixture"), "打开").click();
  const directFrame = page.frameLocator(".viewer iframe");
  const submit = directFrame.getByRole("button", { name: "Submit fixture" });
  await submit.evaluate(el => {
    for (const name of ["one", "two", "three"]) {
      const link = document.createElement("a");
      link.href = "#" + name;
      link.textContent = "Jump " + name;
      el.parentNode.after(link);
    }
  });
  for (const [width, theme] of [[320, "light"], [390, "dark"], [820, "dark"], [1440, "light"]]) {
    await page.setViewportSize({ width, height: 830 });
    await page.waitForFunction(phone => document.querySelector(".viewer-tools")?.classList.contains("viewer-tools-phone") === phone, width <= 640);
    const geometry = await page.locator(".viewer-tools").evaluate((bar, theme) => {
      const root = document.documentElement;
      const previous = root.dataset.theme;
      root.dataset.theme = theme;
      const title = bar.querySelector(".viewer-title");
      const result = {
        height: bar.getBoundingClientRect().height,
        colorMatches: getComputedStyle(title).color === getComputedStyle(document.body).color,
        weight: getComputedStyle(title).fontWeight,
        compact: !bar.querySelector(".viewer-library-label"),
        borders: [...bar.querySelectorAll(".n-button__border")].map(el => el.getBoundingClientRect().height),
        divider: bar.querySelector(".viewer-divider")?.getBoundingClientRect().width ?? 0,
      };
      root.dataset.theme = previous;
      return result;
    }, theme);
    assert.ok(geometry.height <= 45);
    assert.equal(geometry.colorMatches, true);
    assert.equal(geometry.weight, "500");
    assert.equal(geometry.compact, width <= 640);
    assert.equal(geometry.divider, width <= 640 ? 0 : 1);
    assert.deepEqual(geometry.borders, [32, 32]);
  }
  await page.setViewportSize({ width: 320, height: 740 });
  const viewerURL = page.url();
  for (const name of ["one", "two", "three"]) {
    await directFrame.getByRole("link", { name: "Jump " + name }).click();
    assert.equal(await submit.evaluate(() => location.hash), "#" + name);
    assert.equal(page.url(), viewerURL);
  }
  const libraryButton = page.locator(".viewer-tools").getByRole("button", { name: "应用库" });
  await libraryButton.click();
  await card("Form fixture").waitFor();
  assert.equal(page.url(), base + "/");
  await page.goto(viewerURL);
  await submit.waitFor();
  await page.reload();
  await submit.waitFor();
  await libraryButton.click();
  await card("Form fixture").waitFor();
  assert.equal(page.url(), base + "/");
  let probes = 0;
  await page.route("**/api/sites/preflight", route => {
    probes++;
    return route.fulfill({ json: { status: "blocked", reason: "deny" } });
  });
  await button(page, "添加应用").click();
  await dialog.getByText("在线网站", { exact: true }).click();
  await dialog.getByPlaceholder("https://example.org/").fill("https://blocked.example.invalid/");
  await button(dialog, "下一步").click();
  const warning = page.locator(".n-dialog");
  await warning.getByText("X-Frame-Options: DENY", { exact: true }).waitFor();
  await button(warning, "取消").click();
  await warning.waitFor({ state: "detached" });
  assert.equal(await dialog.getByPlaceholder("https://example.org/").inputValue(), "https://blocked.example.invalid/");
  await button(dialog, "下一步").click();
  await button(warning, "继续添加").click();
  await warning.waitFor({ state: "detached" });
  await dialog.getByPlaceholder("为应用命名").fill("Blocked fixture");
  await button(dialog, "添加应用").click();
  await button(warning, "继续添加").click();
  await card("Blocked fixture").waitFor();
  assert.equal(probes, 1);
  await page.unroute("**/api/sites/preflight");
  console.log("Site embedding preflight mobile cancel and continue passed");
  console.log("Package browser OK: mobile native import, duplicate guidance, same version refused, download, upgrade, unrelated iframe state retained");
} finally {
  await browser?.close();
  if (server.exitCode === null && !server.signalCode) {
    server.kill();
    await once(server, "exit");
  }
  await rm(data, { force: true, recursive: true });
}
