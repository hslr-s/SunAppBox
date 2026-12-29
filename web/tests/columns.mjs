import { exchange } from "./swap.mjs";
// Exercise a production build with isolated application and runtime responses.
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { join } from "node:path";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 },
  });
  page.setDefaultTimeout(4000);
  const apps = Array.from({ length: 9 }, (_, i) => ({
    ID: String(i),
    Name: "App" + i,
    URL: "/run/" + i,
  }));
  let requests = 0;
  await page.route("**/*", (r) => {
    const path = new URL(r.request().url()).pathname;
    if (path.startsWith("/api/") || path.startsWith("/run/")) requests++;
    if (path.startsWith("/api/"))
      return r.fulfill({
        json: path.endsWith("apps") ? apps : { csrf: "fixture" },
      });
    if (path.startsWith("/run/"))
      return r.fulfill({
        contentType: "text/html",
        body: "<input><p>" + path + "</p>",
      });
    return r.fulfill({
      path: join("dist", path.startsWith("/assets/") ? path : "index.html"),
    });
  });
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
    await page.getByRole("button", { name, exact: true }).click();
  };
  async function open(i) {
    await click("打开应用");
    await page
      .locator(".picker")
      .getByText("App" + i, { exact: true })
      .click();
    await page.locator(".n-modal").waitFor({ state: "detached" });
    await page
      .frameLocator('iframe[title="App' + i + '"]')
      .getByText("/run/" + i)
      .waitFor();
  }
  const panes = page.locator(".panes article:visible");
  const sizes = () =>
    panes.evaluateAll((els) =>
      els
        .map((el) => el.getBoundingClientRect())
        .sort((a, b) => a.x - b.x)
        .map((r) => [r.x, r.y, r.width]),
    );
  async function check(n) {
    await page.locator('.parallel[data-count="' + n + '"]').waitFor();
    const boxes = await sizes();
    assert.equal(boxes.length, n);
    for (let i = 0; i < n; i++) {
      assert.equal(boxes[i][1], boxes[0][1]);
      assert(boxes[i][2] >= 255.9);
      if (i) assert(boxes[i][0] >= boxes[i - 1][0] + boxes[i - 1][2] + 15);
    }
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    console.log(
      "columns",
      n,
      boxes.map((b) => Math.round(b[2])),
    );
  }
  await page.goto("http://fixture.test/workspace");
  await open(0);
  await open(1);
  await exchange(page, 2, () => requests);
  await open(2);
  await exchange(page, 3, () => requests, true);
  await open(3);
  await exchange(page, 4, () => requests);
  await page.setViewportSize({ width: 1024, height: 768 });
  const tabletRequests = requests;
  const tile = async (i) => page.locator(".slot" + i).boundingBox();
  const bottom = page.locator(".divider.x.second");
  await bottom.press("Shift+ArrowLeft");
  const top = await tile(0),
    lower = await tile(2);
  assert(lower.width < top.width - 60);
  const grip = await bottom.boundingBox();
  assert(Math.abs(grip.x - lower.x - lower.width) < 1);
  assert(Math.abs(grip.y + grip.height / 2 - lower.y - lower.height / 2) < 1);
  await page.locator(".slot0 .pane-title").dblclick();
  await page.locator(".slot0 .pane-title").dblclick();
  assert.deepEqual(await tile(2), lower);
  await page.setViewportSize({ width: 820, height: 1024 });
  await page.locator('.panes[data-count="2"]').waitFor();
  await page.setViewportSize({ width: 1024, height: 768 });
  await bottom.waitFor();
  assert.deepEqual(await tile(2), lower);
  await page.locator(".junction").press("ArrowRight");
  assert.equal((await tile(0)).width, (await tile(2)).width);
  assert.equal(requests, tabletRequests);
  await click("重置均分");
  await page.setViewportSize({ width: 1440, height: 900 });
  console.log(
    "tablet handle alignment, maximize, rotation and center keyboard OK",
  );
  await page.locator(".slot0").getByLabel("关闭").click();
  await page.locator(".slot0").getByLabel("关闭").click();
  await click("并列竖窗");
  await open(2);
  await check(3);
  await page.setViewportSize({ width: 1920, height: 940 });
  for (let i = 3; i < 6; i++) {
    await open(i);
    await check(i + 1);
  }
  await page.setViewportSize({ width: 2560, height: 1080 });
  await open(6);
  await check(7);
  await exchange(page, 7, () => requests, true);
  assert.equal(await page.locator("iframe").count(), 7);
  const frame = page.frames().find((f) => f.url().endsWith("/run/0"));
  await frame.evaluate(() => (window.marker = 42));
  const initial = requests;
  const bars = page.locator(".divider.x");
  async function transparent(bar) {
    assert(
      await bar.evaluate((el) => {
        const style = getComputedStyle(el),
          handle = getComputedStyle(el, "::after");
        return (
          getComputedStyle(el, "::before").content === "none" &&
          style.outlineStyle === "none" &&
          style.boxShadow === "none" &&
          style.borderWidth === "0px" &&
          style.backgroundColor === "rgba(0, 0, 0, 0)" &&
          handle.height === "42px" &&
          el.offsetWidth === 16
        );
      }),
    );
  }
  for (let i = 0; i < 6; i++) {
    const bar = bars.nth(i);
    await transparent(bar);
    const rect = await bar.boundingBox(),
      x = rect.x + 8,
      y = rect.y + rect.height / 2;
    await page.mouse.move(x, y);
    await transparent(bar);
    const before = await sizes();
    await page.mouse.down();
    await page.mouse.move(x + 22, y, { steps: 5 });
    await transparent(bar);
    await page.mouse.up();
    const after = await sizes();
    for (let j = 0; j < 7; j++)
      assert(
        Math.abs(
          after[j][2] - before[j][2] - (j === i ? 22 : j === i + 1 ? -22 : 0),
        ) < 1,
      );
    await page.mouse.move(10, 10);
    await bar.press("ArrowLeft");
    await transparent(bar);
    assert.equal(
      await bar.evaluate((el) => getComputedStyle(el, "::after").outlineWidth),
      "2px",
    );
  }
  const cdp = await page.context().newCDPSession(page);
  const r = await bars.first().boundingBox();
  const x = r.x + 8,
    y = r.y + 100;
  const before = await sizes();
  for (const [type, touchPoints] of [
    ["touchStart", [{ x, y }]],
    ["touchMove", [{ x: x + 30, y }]],
    ["touchEnd", []],
  ])
    await cdp.send("Input.dispatchTouchEvent", { type, touchPoints });
  assert((await sizes())[0][2] > before[0][2] + 24);
  const prior = await sizes();
  const order = () => page.locator(".tabs button").allTextContents();
  const names = await order();
  const app5 = page.locator('[data-pane="5"]');
  const field = page.frameLocator('iframe[title="App5"]').locator("input");
  await field.fill("retained");
  await page.evaluate(
    () =>
      (window.framesBefore = Array.from(document.querySelectorAll("iframe"))),
  );
  await click("App5");
  await app5.evaluate((el) => (window.first = el.getAnimations()[0]));
  assert(
    await app5.evaluate(
      (el) => !!window.first && getComputedStyle(el).boxShadow !== "none",
    ),
  );
  await click("App5");
  assert(
    await app5.evaluate(
      (el) =>
        el.getAnimations()[0] !== window.first &&
        window.first.playState === "idle",
    ),
  );
  assert.deepEqual(await order(), names);
  assert.deepEqual(await sizes(), prior);
  await app5.evaluate((el) => el.getAnimations()[0].finished.then(() => true));
  assert.equal(await app5.evaluate((el) => el.getAnimations().length), 0);

  await page.locator(".slot2 .pane-title").dblclick();
  assert.equal(await panes.count(), 1);
  await page.locator(".slot2 footer").dblclick({ position: { x: 130, y: 18 } });
  assert.deepEqual(await sizes(), prior);
  await page.frameLocator('iframe[title="App0"]').locator("p").dblclick();
  assert.equal(await panes.count(), 7);
  await page.locator(".slot0 .controls").dispatchEvent("dblclick");
  assert.equal(await panes.count(), 7);
  await page.locator(".slot0").getByLabel("放大").click();
  assert.equal(await panes.count(), 1);
  await page.locator(".slot0").getByLabel("还原").click();
  await check(7);
  await click("网格");
  assert.equal(await panes.count(), 4);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await click("App5");
  assert(
    await app5.evaluate(
      (el) =>
        new Set(
          el
            .getAnimations()[0]
            .effect.getKeyframes()
            .map((f) => f.boxShadow),
        ).size === 1,
    ),
  );
  assert.deepEqual(await order(), names);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.locator(".slot2 .pane-title").dblclick();
  async function checkHighlight(id) {
    const active = await panes.evaluateAll((els) =>
      els.flatMap((el) =>
        el
          .getAnimations()
          .map((a) => [el.dataset.pane, a.effect.getTiming().duration]),
      ),
    );
    assert.deepEqual(active, [[id, 1500]]);
  }
  await click("App4");
  await checkHighlight("4");
  assert.deepEqual(await order(), names);
  await click("App5");
  await page.locator(".slot0.zoomed[data-pane='5']").waitFor();
  await checkHighlight("5");
  await page.locator(".slot0 .pane-title").dblclick();
  await click("App1");
  await page.locator(".slot0[data-pane='1']").waitFor();
  await checkHighlight("1");
  await click("单窗");
  await click("App2");
  await page.locator(".slot0[data-pane='2']").waitFor();
  await checkHighlight("2");
  await click("分屏");
  await click("并列竖窗");
  await check(7);
  await page.setViewportSize({ width: 1440, height: 900 });
  await check(4);
  await click("App0");
  await page.locator(".slot0[data-pane='0']").waitFor();
  await checkHighlight("0");
  await check(4);
  await page.setViewportSize({ width: 320, height: 760 });
  await page.locator(".grid").waitFor();
  assert.equal(await panes.count(), 0);
  assert.equal(await page.locator(".deskbar:visible,.tabs:visible").count(), 0);
  await page.setViewportSize({ width: 1440, height: 900 });
  await check(4);
  assert.equal(await field.inputValue(), "retained");
  assert(
    await page.evaluate(() =>
      window.framesBefore.every(
        (el, i) => el === document.querySelectorAll("iframe")[i],
      ),
    ),
  );
  console.log(
    "tab position, repeat, reduced motion, maximized, single and mobile OK",
  );
  await page.setViewportSize({ width: 1520, height: 900 });
  await check(4);
  await click("收起侧栏");
  await check(5);
  await click("展开侧栏");
  await check(4);
  assert.equal(await frame.evaluate(() => window.marker), 42);
  assert.equal(requests, initial);
  await bars.first().press("ArrowRight");
  const saved = await sizes();
  await page.reload();
  for (let i = 0; i < 4; i++) await open(i);
  await check(4);
  assert.deepEqual(await sizes(), saved);
  await click("重置均分");
  await page.locator(".slot0").getByLabel("关闭").click();
  await check(3);
  await open(3);
  await check(4);
  console.log(
    "transparent tracks, drag, touch, keyboard, persistence and iframe continuity OK",
  );
} finally {
  await browser.close();
}
