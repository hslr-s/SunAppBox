import { openFromLibrary } from "./library-open.mjs";
import { desks } from "./desks.mjs";
import { online } from "./online.mjs";
import { dragBar, fourGrid } from "./split.mjs";
import { checkLocales } from "./locales.mjs";
import { realpathSync } from "node:fs";
// Run from web after building ../bin/sun-appbox and dist. Uses disposable data.
import { build } from "vite";
import { createRequire } from "node:module";
import { chromium } from "playwright-core";
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { once } from "node:events";
import { createServer } from "node:net";
import assert from "node:assert/strict";
const data = mkdtempSync(join(realpathSync(tmpdir()), "appbox-"));
const probe = createServer();
probe.listen(0, "127.0.0.1");
await once(probe, "listening");
const address = "127.0.0.1:" + probe.address().port;
probe.close();
const backend = "http://" + address;
let base = backend,
  vite;
let proc, browser;
async function start() {
  proc = spawn(process.env.APPBOX_TEST_BIN || "../bin/sun-appbox", [], {
    env: {
      ...process.env,
      APPBOX_DATA: join(data, "data"),
      APPBOX_ADDR: address,
      APPBOX_WEB_DIR: "dist",
      GIN_MODE: "release",
    },
    stdio: "inherit",
  });
  for (let i = 0; i < 60; i++) {
    await new Promise((r) => setTimeout(r, 100));
    assert.equal(proc.exitCode, null);
    if (await fetch(backend + "/api/health").catch(() => null)) return;
  }
  throw Error("startup timeout");
}
async function stop() {
  if (proc && proc.exitCode === null && !proc.signalCode) {
    proc.kill();
    await once(proc, "exit");
  }
}
try {
  await start();
  if (process.env.TEST_VITE) {
    process.env.APPBOX_API = backend;
    const { createServer } = await import("vite");
    probe.listen(0, "127.0.0.1");
    await once(probe, "listening");
    const port = probe.address().port;
    probe.close();
    vite = await createServer({ server: { port, open: false } });
    await vite.listen();
    base = "http://127.0.0.1:" + vite.httpServer.address().port;
  }
  assert.equal(
    (await fetch(base + "/api/apps", { headers: { "X-AppBox": "1" } })).status,
    401,
  );
  browser = await chromium.launch({
    channel: "chrome",
    headless: true,
    ignoreDefaultArgs: ["--disable-popup-blocking"],
  });
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 },
  });
  page.setDefaultTimeout(5000);
  page.on("pageerror", (e) => console.log(e.message));

  const click = async (name) => {
    if (
      [
        "并列竖窗",
        "网格",
        "单窗",
        "分屏",
        "重置均分",
        "上下分屏",
        "左右分屏",
      ].includes(name)
    )
      await page.locator(".desk-layout").click();
    const tab = page.locator(".tabs button[title=" + JSON.stringify(name) + "]");
    if (await tab.count()) {
      assert((await tab.getAttribute("aria-label")).endsWith(": " + name));
      await tab.click();
    } else {
      await page.getByRole("button", { name, exact: true }).click();
    }
  };
  async function login(first) {
    await page.goto(base);
    if (first) await checkLocales(page, "setup");
    const loginHeading = await page.locator(".login h1").innerText();
    assert((await page.title()).includes(loginHeading), "login route sets the document title");
    await page.getByLabel("用户名").fill("test");
    const password = page.getByLabel("密码");
    const placeholder = await password.getAttribute("placeholder");
    assert(first ? /3/.test(placeholder) && /72/.test(placeholder) : !/3|72/.test(placeholder), "only setup shows password rules");
    if (first) {
      for (const invalid of ["光🌞", "光".repeat(24) + "a"]) {
        await password.fill(invalid);
        await click("创建并进入");
        await page.getByText("密码至少 3 个字符，最多 72 字节").waitFor();
      }
    }
    await password.fill("光🌞1");
    await click(first ? "创建并进入" : "登录");
    await page.locator("nav").waitFor();
    const heading = await page.locator("header h1").first().innerText();
    assert((await page.title()).includes(heading), "current route sets the document title");
  }
  await page.setViewportSize({ width: 320, height: 760 });
  await login(true);
  await checkLocales(page, "library");
  await click("退出");
  await page
    .locator(".n-dialog")
    .getByRole("button", { name: "退出", exact: true })
    .click();
  await page.locator(".n-dialog").waitFor({ state: "detached" });
  await login(false);
  const tokenNav = page.locator('nav a[href="/tokens"]');
  await tokenNav.click();
  await page.waitForURL("**/tokens");
  assert((await page.title()).includes((await tokenNav.innerText()).trim()));
  const settingsNav = page.locator('nav a[href="/settings"]');
  await settingsNav.click();
  await page.waitForURL("**/settings");
  assert((await page.title()).includes((await settingsNav.innerText()).trim()));
  await page.locator('nav a[href="/"]').click();
  await page.waitForURL("**/");
  console.log("setup, logout, login OK");
  const file = (p, s) => writeFileSync(join(data, p), s);
  file("one.html", "<h1>ONE</h1>");
  mkdirSync(join(data, "folder/sub"), { recursive: true });
  file(
    "folder/index.html",
    '<body><script type="module" src="./sub/main.js"></script>',
  );
  file("folder/sub/main.js", 'document.body.innerText="MODULE OK"');
  file("folder/sub/other.html", "other");
  file("custom.htm", "<body>ZIP OK</body>");
  file("other.html", '<img src="/fixed/image.png">');
  execFileSync("zip", ["-q", "three.zip", "custom.htm", "other.html"], {
    cwd: data,
  });
  const cdp = await page.context().newCDPSession(page);
  async function drag(path) {
    const zone = page.locator(".n-upload-dragger");
    await zone.scrollIntoViewIfNeeded();
    await page.waitForTimeout(350);
    const { x, y, width, height } = await zone.boundingBox();
    for (const type of ["dragEnter", "dragOver", "drop"]) {
      await cdp.send("Input.dispatchDragEvent", {
        type,
        x: x + width / 2,
        y: y + height / 2,
        data: { items: [], files: [join(data, path)], dragOperationsMask: 1 },
      });
    }
  }
  async function install(mode, path, name, drop = false) {
    await click("添加应用");
    if (drop) await drag(path);
    else
      await page
        .locator(
          mode === "folder"
            ? "input[webkitdirectory]"
            : "input[type=file]:not([webkitdirectory])",
        )
        .setInputFiles(join(data, path));
    await click("下一步");
    const dialog = page.locator(".n-modal");
    const entry = dialog.getByLabel("HTML 入口");
    if (path === "three.zip") {
      await entry.waitFor();
      await page.getByText(/检测到固定路径/).waitFor();
      assert.equal(await entry.inputValue(), "");
      await entry.selectOption("custom.htm");
      await click("下一步");
    }
    const metadata = dialog.getByPlaceholder("为应用命名");
    await metadata.or(entry).and(page.locator(":visible")).waitFor();
    if (await entry.isVisible()) await click("下一步");
    await metadata.waitFor();
    await metadata.fill(name);
    await click("上一步");
    if (mode === "folder") assert.equal(await entry.inputValue(), "folder/index.html");
    if (path === "build.zip") assert.equal(await entry.inputValue(), "site/index.html");
    await click("下一步");
    assert.equal(await metadata.inputValue(), name);
    if (mode === "folder") {
      const png = await page.evaluate(() => document.createElement("canvas").toDataURL().split(",")[1]);
      await dialog.locator('input[accept="image/png,image/jpeg"]').setInputFiles({
        name: "fixture.png", mimeType: "image/png", buffer: Buffer.from(png, "base64"),
      });
      await dialog.locator("img").waitFor();
    }
    await dialog.getByRole("button", { name: "添加应用", exact: true }).click();
    await page.locator(".n-modal").waitFor({ state: "detached" });
    await page.getByRole("heading", { name, exact: true }).waitFor();
    if (mode === "folder") {
      await page.locator(".app-card").filter({ hasText: name }).locator("img").evaluate(img => img.decode());
    }
  }
  file("bad.zip", "invalid archive");
  await click("添加应用");

  await page
    .locator("input[type=file]")
    .first()
    .setInputFiles(join(data, "bad.zip"));
  await click("下一步");
  await page.getByText(/ZIP 损坏/).waitFor();
  await click("取消");
  await page.locator(".n-modal").waitFor({ state: "detached" });
  await install("html", "one.html", "one");
  await page.setViewportSize({ width: 1440, height: 900 });
  for (const width of [820, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await click("收起侧栏");
    await page.locator(".shell.collapsed").waitFor();
    await click("展开侧栏");
  }
  assert.equal(await page.locator(".theme-toggle").innerText(), "");
  await page.locator(".theme-toggle svg").waitFor();
  await click("深色");
  await page.reload();
  await page.locator("html[data-theme=dark] nav").waitFor();
  await click("浅色");
  await page.locator("html[data-theme=light] nav").waitFor();
  await click("深色");
  await install("folder", "folder", "folder", true);
  await install("zip", "three.zip", "three", true);
  file("drag.html", "<p>drag</p>");
  await install("html", "drag.html", "drag", true);
  await page
    .locator(".grid .n-card")
    .filter({ hasText: "drag" })
    .getByLabel("更多")
    .click();
  await page
    .locator(".n-dropdown-menu")
    .getByText("卸载", { exact: true })
    .click();
  await click("确认卸载");
  await page
    .locator(".grid .n-card")
    .filter({ hasText: "drag" })
    .waitFor({ state: "detached" });
  await click("添加应用");
  await page
    .locator("input[webkitdirectory]")
    .setInputFiles(join(data, "folder"));
  await click("下一步");
  await page.getByLabel("HTML 入口").or(page.getByPlaceholder("为应用命名")).and(page.locator(":visible")).waitFor();
  if (await page.getByPlaceholder("为应用命名").isVisible()) await click("上一步");
  assert.equal(
    await page.getByLabel("HTML 入口").inputValue(),
    "folder/index.html",
  );
  await click("取消");
  await page.locator(".n-modal").waitFor({ state: "detached" });
  console.log("themes, sidebar, drag HTML/ZIP/directory, original pickers OK");
  file(
    "index.html",
    '<div id="root"></div><script type="module" src="./entry.js"></script>',
  );
  file(
    "entry.js",
    'import {createApp,h} from "vue";createApp({render:()=>h("h1","Vue build OK")}).mount("#root")',
  );
  await build({
    root: data,
    configFile: false,
    base: "./",
    logLevel: "error",
    resolve: {
      alias: {
        vue: createRequire(import.meta.url).resolve(
          "vue/dist/vue.runtime.esm-browser.prod.js",
        ),
      },
    },
    build: { outDir: "site" },
  });
  execFileSync("zip", ["-qr", "build.zip", "site"], { cwd: data });
  await install("zip", "build.zip", "build");
  await openFromLibrary(page, page
    .locator(".grid .n-card")
    .filter({ hasText: "build" }));
  await page.locator(".desk-name").getByText("工作台 1").waitFor();
  assert.match(new URL(page.url()).pathname, /^\/desk\/-\d+$/);
  await page
    .frameLocator('.panes article:not(.background-pane) iframe[title="build"]')
    .getByText("Vue build OK")
    .waitFor();
  console.log(
    "invalid ZIP rejected, three modes and Vue/Vite relative build OK",
  );
  const getSession = () =>
    page.evaluate(
      async () =>
        (
          await (
            await fetch("/api/session", { headers: { "X-AppBox": "1" } })
          ).json()
        ).csrf,
    );
  const csrf = await getSession();
  assert(csrf);
  await stop();
  await start();
  await page.reload();
  await page.locator(".desk-name").getByText("工作台 1").waitFor();
  await page.locator('.panes article:not(.background-pane) iframe[title="build"]').waitFor();
  assert.equal(await page.locator("nav .sidebar-label[title='工作台 1'] small").innerText(), "1");
  await page.locator("nav .n-menu-item").first().click();
  await page.getByRole("heading", { name: "build", exact: true }).waitFor();
  assert((await getSession()) === csrf, "CSRF changed after restart");
  assert.equal(
    await page.evaluate(
      async () =>
        (
          await fetch("/api/apps", {
            headers: { "X-AppBox": "1", "X-CSRF": "invalid" },
          })
        ).status,
    ),
    403,
  );
  console.log("same browser session and CSRF survived server restart");
  assert.equal(await page.locator(".grid .n-card").count(), 4);
  const card = (name) =>
    page.locator(".grid .n-card").filter({ hasText: name });
  await page.locator(".library-sort").click();
  await page.getByText("最近添加", { exact: true }).click();
  assert.equal(await page.locator(".grid h2").first().innerText(), "build");
  await page.getByPlaceholder("搜索应用").fill("BuIL");
  assert.equal(await page.locator(".grid .n-card").count(), 1);
  await click("在线");
  await page.getByText("未找到匹配的应用").waitFor();
  await click("本地");
  await page.getByPlaceholder("搜索应用").fill("");
  await click("全部");
  assert.equal(await page.locator(".grid .n-card").count(), 4);
  await card("one").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("编辑应用", { exact: true }).click();
  await page.getByPlaceholder("应用名称").fill("renamed");
  await click("保存");
  await card("renamed").waitFor();
  const chooseApp = async (name) => {
    await page
      .getByRole("button", { name: "打开应用", exact: true })
      .press("Enter");
    const search = page.locator(".n-modal").getByPlaceholder("搜索应用");
    await search.fill(name);
    await search.press("Enter");
    await page.locator(".n-modal").waitFor({ state: "detached" });
    await page.locator('[data-pane] iframe[title="' + name + '"]').waitFor();
    assert.match(new URL(page.url()).pathname, /^\/(workspace|desk\/-?\d+)$/);
  };
  await page.locator('[data-nav="desk:new"]').click();
  await page.locator(".desk-name").getByText("工作台 2").waitFor();
  await page.locator("nav .n-menu-item").first().click();
  await openFromLibrary(page, card("renamed"));
  await page.locator(".slot0").getByLabel("放大").click();
  await chooseApp("three");
  assert.equal(await page.locator("iframe:visible").count(), 2);
  await dragBar(page, "x", 90);
  await click("上下分屏");
  await dragBar(page, "y", 55, cdp);
  await click("左右分屏");
  await click("重置均分");
  await click("单窗");
  await chooseApp("folder");
  console.log("keyboard workspace picker restores split mode");
  await page
    .frameLocator('.panes article:not(.background-pane) iframe[title="folder"]')
    .getByText("MODULE OK")
    .waitFor();
  assert.equal(await page.locator("iframe:visible").count(), 3);
  await page.getByTestId("language").selectOption("en-US");
  await page.locator(".deskbar").waitFor();
  await page.locator(".slot0").getByLabel("Maximize").waitFor();
  await page.getByRole("button", { name: "Open app" }).click();
  await page.locator(".picker").getByText("three").click();
  await page.locator(".n-modal").waitFor({ state: "detached" });
  assert.equal(await page.locator(".panes article:not(.background-pane) iframe").count(), 3);
  await click("folder");
  await page
    .frameLocator('.panes article:not(.background-pane) iframe[title="folder"]')
    .getByText("MODULE OK")
    .waitFor();
  await page.getByTestId("language").selectOption("zh-CN");
  await click("单窗");
  assert.equal(await page.locator("iframe:visible").count(), 1);
  await click("分屏");
  await dragBar(page, "x", 65);
  await click("重置均分");
  await page.locator(".divider.x").press("Shift+ArrowRight");
  assert.equal(
    JSON.parse(await page.evaluate(() => localStorage.getItem("appbox.split")))
      .x,
    60,
  );
  const frame = page
    .frames()
    .find((f) => f.url().endsWith("folder/index.html"));
  const pane = page.locator('.panes article:not(.background-pane):has(iframe[title="folder"])');
  await frame.evaluate(() => (window.stateMarker = 42));
  await pane.getByLabel("放大").click();
  assert.equal(await page.locator("iframe:visible").count(), 1);
  await pane.getByLabel("还原").click();
  assert.equal(await page.locator("iframe:visible").count(), 3);
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    "60",
  );
  assert.equal(await frame.evaluate(() => window.stateMarker), 42);
  const popupPromise = page.context().waitForEvent("page");
  await pane.getByLabel("新窗口打开").click();
  const popup = await popupPromise;
  await popup.frameLocator("iframe").getByText("MODULE OK").waitFor();
  assert.equal(await popup.evaluate(() => window.opener), null);
  assert.equal(
    await popup.locator("iframe").getAttribute("sandbox"),
    null,
  );
  await popup.close();
  await pane.getByLabel("放大").click();
  await page.locator("nav .n-menu-item").first().click();
  await card("three").getByText("已打开", { exact: true }).waitFor();
  assert.equal(await card("three").getByRole("button", { name: "打开", exact: true }).count(), 1);
  await card("three").getByLabel("更多").click();
  await page.locator(".n-dropdown-menu").getByText("应用详情", { exact: true }).click();
  const detailsText = await page.locator(".n-modal").innerText();
  assert(detailsText.includes("custom.htm"), "details show the actual local entry");
  assert(detailsText.includes("尚未保存到工作台"), "details accurately report no saved workspace");
  await page.keyboard.press("Escape");
  await page.locator(".n-modal").waitFor({ state: "detached" });
  await openFromLibrary(page, card("three"));
  await page.locator('.panes article:not(.background-pane) iframe[title="three"]').waitFor();
  await page.locator('iframe[title="three"]:visible').waitFor();
  assert.equal(await page.locator(".zoomed").count(), 0, "showing a background app exits temporary maximize");
  await click("folder");
  assert.equal(await frame.evaluate(() => window.stateMarker), 42);
  console.log("maximize, restore and isolated tab OK");
  await fourGrid(page, cdp, frame, chooseApp, click);
  const other = page
    .frames()
    .find((f) => f.url().endsWith("one.html"))
    .url();
  assert.equal(
    await frame.evaluate(() => {
      try {
        void parent.document;
        return true;
      } catch {}
      return false;
    }),
    true,
  );
  const direct = await browser.newPage();
  assert.equal((await direct.goto(other)).status(), 403);
  await direct.close();
  for (const [width, n] of [
    [820, 2],
    [641, 2],
  ]) {
    await page.setViewportSize({ width, height: 780 });
    await page.locator('.panes[data-count="' + n + '"]').waitFor();
    assert.equal(await page.locator("iframe:visible").count(), n);
    const overflow = await page.evaluate(() => ({ width: innerWidth, scroll: document.documentElement.scrollWidth, body: document.body.scrollWidth, elements: [...document.querySelectorAll("body *")].map(el => ({ tag: el.tagName, cls: typeof el.className === "string" ? el.className : "", right: Math.round(el.getBoundingClientRect().right), width: Math.round(el.getBoundingClientRect().width) })).filter(el => el.right > innerWidth + 1).sort((a,b) => b.right-a.right).slice(0,8) }));
    assert(overflow.scroll <= overflow.width, JSON.stringify(overflow));
  }
  await page.locator(".slot0").getByLabel("放大").click();
  await page.locator(".slot0").getByLabel("还原").click();
  await page.setViewportSize({ width: 320, height: 760 });
  await card("three").locator("h2").click();
  await page.frameLocator(".viewer iframe").getByText("ZIP OK").waitFor();
  assert.equal(await page.locator("iframe:visible").count(), 1);
  await page.goBack();
  await card("three").waitFor();
  console.log("phone viewer back OK");
  await card("three").getByLabel("更多").click();
  await page
    .locator(".n-dropdown-menu")
    .getByText("卸载", { exact: true })
    .click();
  await click("确认卸载");
  await card("three").waitFor({ state: "detached" });
  assert.equal(await page.locator(".panes article:not(.background-pane) iframe").count(), 2);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.locator('nav .sidebar-label[title="Four"]').click();
  await page.locator(".slot0").getByLabel("关闭").click();
  assert.equal(await page.locator(".panes article:not(.background-pane) iframe").count(), 1);
  await page.setViewportSize({ width: 1440, height: 900 });
  await chooseApp("build");
  await page.locator(".divider.x").press("Shift+ArrowLeft");
  // Temporary workspaces auto-save their layout across switches and reloads.
  await page.locator('[data-nav="desk:new"]').click();
  if (await page.locator(".n-modal").isVisible()) {
    await page.locator(".n-modal").getByText("放弃并切换", { exact: true }).click();
    await page.locator(".n-modal").waitFor({ state: "detached" });
  }
  const freshName = (await page.locator(".desk-name span:last-child").innerText()).trim();
  assert.match(freshName, /^工作台 \d+$/);
  await chooseApp("folder");
  await chooseApp("renamed");
  file("fourth.html", "<p>fourth synthetic app</p>");
  await page.locator("nav .n-menu-item").first().click();
  await install("html", "fourth.html", "fourth");
  await openFromLibrary(page, card("fourth"));
  await chooseApp("build");
  await page.locator(".divider.x").first().press("Shift+ArrowLeft");
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    "40",
  );
  await page.reload();
  await page.locator(".desk-name").getByText(freshName).waitFor();
  assert.equal(await page.locator(".panes[data-count='4']").count(), 1);
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    "40",
  );
  console.log("temporary workspace auto-save and split restored after reload");
  file("fifth.html", '<input id="state" value="kept"><script>window.kept=0;setInterval(()=>window.kept++,100)</script>');
  await page.locator("nav .n-menu-item").first().click();
  await install("html", "fifth.html", "fifth");
  await openFromLibrary(page, card("fifth"));
  await page.locator(".desk-more").click();
  await page.locator(".desk-options").getByRole("button", { name: "保存", exact: true }).click();
  await page.locator(".n-modal").getByPlaceholder("工作台名称").fill("FocusFive");
  await page.locator(".n-modal").getByRole("button", { name: "保存", exact: true }).click();
  await page.locator(".n-modal").waitFor({ state: "detached" });
  assert.equal(await page.locator(".panes[data-count='4']").count(), 1);
  assert.equal(await page.locator(".panes article:not(.background-pane) iframe").count(), 5);
  const slots = async () => Promise.all([0, 1, 2, 3].map(i => page.locator(".slot" + i + " iframe").getAttribute("title")));
  const visibleBefore = await slots();
  const hidden = (await page.locator(".tabs button").evaluateAll(els => els.map(el => el.title)))
    .find(name => !visibleBefore.includes(name));
  assert(hidden, "one opened app is kept in the background");
  const hiddenFrame = page.locator('.panes article:not(.background-pane) iframe[title=' + JSON.stringify(hidden) + ']');
  await hiddenFrame.evaluate(el => { el.dataset.stableIdentity = "same"; });
  const hiddenContent = await hiddenFrame.elementHandle().then(el => el.contentFrame());
  await hiddenContent.evaluate(() => { window.keptMarker = "same runtime"; });
  await page.locator(".tabs button[title=" + JSON.stringify(visibleBefore[1]) + "]").click();
  const deskSnapshot = await page.evaluate(async () => JSON.stringify(await (await fetch("/api/desks", { headers: { "X-AppBox": "1" } })).json()));
  const requestsDuringFocus = [];
  const trackDesks = r => { if (r.url().includes("/api/desks")) requestsDuringFocus.push(r.method()); };
  page.on("request", trackDesks);
  await click(hidden);
  const visibleAfter = await slots();
  assert.deepEqual(visibleAfter.filter((_, i) => i !== 1), visibleBefore.filter((_, i) => i !== 1));
  assert.equal(visibleAfter[1], hidden, "hidden tab replaces the focused slot only");
  assert.equal(await hiddenFrame.getAttribute("data-stable-identity"), "same");
  assert.equal(await hiddenContent.evaluate(() => window.keptMarker), "same runtime");
  assert.equal(await page.locator(".deskbar small").count(), 0, "temporary display does not mark layout dirty");
  assert.deepEqual(requestsDuringFocus, [], "temporary display does not save a workspace");
  assert.equal(await page.evaluate(async () => JSON.stringify(await (await fetch("/api/desks", { headers: { "X-AppBox": "1" } })).json())), deskSnapshot);
  await click(hidden);
  assert.deepEqual(await slots(), visibleAfter, "clicking visible tab only focuses it");
  const moving = page.locator(".slot0 .move-pane");
  const destination = page.locator(".slot1");
  const handleBox = await moving.boundingBox(), destinationBox = await destination.boundingBox();
  await page.mouse.move(handleBox.x + handleBox.width / 2, handleBox.y + handleBox.height / 2);
  await page.mouse.down();
  await page.mouse.move(destinationBox.x + destinationBox.width / 2, destinationBox.y + destinationBox.height / 2, { steps: 8 });
  await page.mouse.up();
  await page.waitForTimeout(50);
  assert.equal(await page.locator(".deskbar small").count(), 1, "real pane drag marks the layout dirty");
  await page.locator(".deskbar").getByRole("button", { name: "放弃修改" }).click();
  await page.getByText("放弃当前布局及窗口修改？").waitFor();
  await page.locator(".n-modal").getByRole("button", { name: "放弃修改" }).click();
  await page.locator(".n-modal").waitFor({ state: "detached" });
  assert.deepEqual(await slots(), visibleBefore, "discard restores the saved window order");
  assert(!requestsDuringFocus.some(method => method !== "GET"), "discarding local changes does not write the workspace");
  assert.equal(await hiddenContent.evaluate(() => window.keptMarker), "same runtime");
  page.off("request", trackDesks);
  console.log("5-app temporary focus, stable iframe, no-save, real drag and discard OK");
  let deletes = 0;
  page.on("request", (r) => {
    if (r.method() === "DELETE" && r.url().endsWith("/api/session")) deletes++;
  });
  await page.evaluate(
    () =>
      (window.savedFrames = Array.from(document.querySelectorAll("iframe"))),
  );
  for (const escape of [true, false]) {
    await click("退出");
    await page.getByText("是否退出登录？").waitFor();
    if (escape) await page.keyboard.press("Escape");
    else await click("取消");
    await page.locator(".n-dialog").waitFor({ state: "detached" });
    assert.equal(deletes, 0);
    assert(
      await page.evaluate(
        () =>
          window.savedFrames.length > 0 &&
          window.savedFrames.every(
            (el, i) => el === document.querySelectorAll("iframe")[i],
          ),
      ),
    );
  }
  await click("退出");
  await page
    .locator(".n-dialog")
    .getByRole("button", { name: "退出", exact: true })
    .click();
  await page.locator(".n-dialog").waitFor({ state: "detached" });
  await page.locator(".login").waitFor();
  assert.equal(deletes, 1);
  console.log("logout cancel, Escape, iframe identity and one DELETE OK");
  assert.equal((await fetch(other)).status, 403);
  console.log("uninstall and capability revocation OK");
  await login(false);
  await online({ page, card, click, chooseApp, start, stop });
  await desks({ page, browser, base, start, stop, chooseApp, click });
} finally {
  await browser?.close();
  await vite?.close();
  await stop();
  rmSync(data, { recursive: true, force: true });
}
