// Run after pnpm build. Hold responses until Chrome paints each intermediate state.
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { join } from "node:path";
import { readFileSync } from "node:fs";
const dist = process.argv[2] || "dist";
const boot = readFileSync(join(dist, "index.html"), "utf8").match(
  /src="(\/assets\/index-[^"]+\.js)"/,
)[1];
const browser = await chromium.launch({ channel: "chrome" });
const errors = [];
try {
  for (const [width, left, dark, appsFirst] of [
    [1440, 210, true, false],
    [1440, 72, false, true],
    [820, 204, false, true],
    [820, 72, true, false],
    [320, 0, true, false],
    [390, 0, false, true],
  ]) {
    const page = await browser.newPage({ viewport: { width, height: 800 } });
    page.setDefaultTimeout(4000);
    let refreshing = false;
    const held = new Map();
    await page.route("**/*", async (route) => {
      const path = new URL(route.request().url()).pathname;
      const key = path === boot
        ? "boot"
        : /^\/assets\/Sidebar-.*\.js$/.test(path)
          ? "nav"
          : path === "/api/apps"
            ? "list"
            : null;
      if (refreshing && key)
        await new Promise((resolve) => held.set(key, resolve));
      if (path.startsWith("/api/"))
        return route.fulfill({
          json:
            key === "list"
              ? [{ ID: "fixture", Name: "Demo" }]
              : { csrf: "fixture" },
        });
      return route.fulfill({
        path: join(dist, path === "/" ? "index.html" : path),
      });
    });
    await page.addInitScript(
      ({ dark, left }) => {
        localStorage.setItem("appbox.dark", String(dark));
        localStorage.setItem("appbox.collapsed", String(left === 72));
        window.samples = [];
        function sample() {
          if (document.body) {
            const rect = document
              .querySelector("main")
              ?.getBoundingClientRect();
            window.samples.push({
              bg: getComputedStyle(document.body).backgroundColor,
              left: rect?.left,
              width: rect?.width,
              empty:
                document.body.textContent.includes("添加你的第一个网页应用"),
            });
          }
          requestAnimationFrame(sample);
        }
        requestAnimationFrame(sample);
      },
      { dark, left },
    );
    await page.goto("http://fixture.test/");
    await page.locator("nav").waitFor();
    await page.locator(".grid .n-card").waitFor();
    refreshing = true;
    await page.reload({ waitUntil: "commit" });
    const paint = () =>
      page.evaluate(
        () =>
          new Promise((done) =>
            requestAnimationFrame(() => requestAnimationFrame(() => done())),
          ),
      );
    async function release(key) {
      for (let n = 0; n < 30 && !held.has(key); n++) await paint();
      assert(held.has(key), key);
      await paint();
      held.get(key)();
    }
    await page.locator("body").waitFor({ state: "attached" });
    await release("boot");
    await page.locator("main").waitFor();
    for (const key of appsFirst ? ["list", "nav"] : ["nav", "list"]) {
      await release(key);
      await page
        .locator(key === "nav" ? "nav" : ".grid .n-card")
        .first()
        .waitFor();
    }
    await paint();
    const samples = await page.evaluate(() => window.samples);
    const bg = dark ? "rgb(21, 24, 25)" : "rgb(255, 241, 212)";
    const summary = {
      width,
      left,
      frames: samples.length,
      widths: [...new Set(samples.map((x) => x.width).filter(Boolean))],
      empty: samples.some((x) => x.empty),
      colors: [...new Set(samples.map((x) => x.bg))],
    };
    console.log(JSON.stringify(summary));
    if (
      samples.some(
        (x) =>
          x.bg !== bg ||
          x.empty ||
          (x.width !== undefined &&
            (x.left !== left || x.width !== width - left)),
      )
    )
      errors.push(width);
    await page.close();
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
