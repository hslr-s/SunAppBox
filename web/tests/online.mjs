import { createServer } from "node:http";
import { once } from "node:events";
import { checkCapabilities } from "./capabilities.mjs";
import assert from "node:assert/strict";
import { dragBar } from "./split.mjs";

export async function online({ page, card, click, chooseApp, start, stop }) {
  const editSite = async (name) => {
    await card(name).getByLabel("更多").click();
    await page.locator(".n-dropdown-menu").getByText("编辑网站", { exact: true }).click();
  };
  const requests = [];
  let redirect;
  const origin = new URL(page.url()).origin;
  const server = createServer((req, res) => {
    requests.push([req.url, req.headers]);
    if (req.url === "/redirect") {
      res.writeHead(302, { Location: redirect });
      res.end();
      return;
    }
    if (req.url.startsWith("/action")) {
      res.setHeader("Content-Type", "text/html");
      res.end(
        "<button onclick=\"localStorage.setItem('popup','ok');this.textContent='done'\">run</button>",
      );
      return;
    }
    if (req.url === "/deny") res.setHeader("X-Frame-Options", "DENY");
    res.setHeader("Content-Type", "text/html");
    res.end('<input id="state" value="remote">');
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  try {
    const url = "http://localhost:" + server.address().port;
    const dialog = page.locator(".n-modal");
    let patches = 0;
    page.on("request", (r) => {
      if (r.method() === "PATCH") patches++;
    });
    const fill = async (name, path) => {
      await dialog.getByPlaceholder("https://example.org/").fill(url + path);
      if (name === "SiteA") await click("下一步");
      await dialog.getByPlaceholder("为应用命名").fill(name);
      await dialog.getByRole("button", { name: name === "SiteA" ? "添加应用" : "保存", exact: true }).click();
      if (name === "SiteB") {
        await page
          .locator(".n-dialog")
          .getByText("取消", { exact: true })
          .click();
        await page.locator(".n-dialog").waitFor({ state: "detached" });
        assert.equal(
          await dialog.getByPlaceholder("为应用命名").inputValue(),
          name,
        );
        assert.equal(
          await dialog.getByPlaceholder("https://example.org/").inputValue(),
          url + path,
        );
        assert.equal(patches, 0);
        await click("保存");
      }
      await click(name === "SiteA" ? "继续添加" : "继续保存");
      await page.locator(".n-modal").first().waitFor({ state: "detached" });
      await card(name).getByLabel("第三方在线网站").waitFor();
    };
    await click("添加应用");
    await dialog.getByText("在线网站", { exact: true }).click();
    for (const raw of [
      "javascript:alert(1)",
      "http://name:pass@localhost",
      page.url(),
    ]) {
      await dialog.getByPlaceholder("https://example.org/").fill(raw);
      await click("下一步");
      await dialog.getByText(/其他主机/).waitFor();
    }
    const toggle = page.getByRole("switch", { name: "信任模式" });
    await fill("SiteA", "/old");
    await editSite("SiteA");
    await fill("SiteB", "/api/test?source=demo");
    await stop();
    await start();
    await page.goto(new URL("/?private=hidden", page.url()).href);
    await card("SiteB").waitFor();
    await click("在线");
    assert.equal(await page.locator(".grid .n-card").count(), 1);
    await click("全部");
    for (const width of [320, 390, 641, 820, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const metrics = await page.evaluate(() => [
        document.documentElement.scrollWidth,
        ...Array.from(document.querySelectorAll(".app-card"), (el) => [
          el.offsetHeight,
          el.querySelector("footer").scrollWidth -
            el.querySelector("footer").clientWidth,
        ]),
      ]);
      assert.equal(metrics[0], width);
      assert(
        metrics
          .slice(1)
          .every(
            ([h, overflow]) =>
              h === (width <= 640 ? 145 : 153) && overflow <= 1,
          ),
        JSON.stringify({ width, metrics }),
      );
    }
    await card("SiteB").getByLabel("更多").click();
    await page.locator(".n-dropdown-menu").getByText("应用详情").click();
    await dialog.getByText("SiteB").waitFor();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "detached" });
    console.log("library card desktop, tablet, mobile, filters and details OK");
    const tip = page.getByText(/内容由第三方提供/);
    const info = card("SiteB").locator(".site-info");
    await info.hover();
    await tip.waitFor();
    await page.mouse.move(0, 0);
    await tip.waitFor({ state: "hidden" });
    await info.focus();
    await tip.waitFor();
    await page.keyboard.press("Escape");
    await tip.waitFor({ state: "hidden" });
    await page.setViewportSize({ width: 320, height: 760 });
    const cdp = await page.context().newCDPSession(page);
    await info.scrollIntoViewIfNeeded();
    const rect = await info.boundingBox();
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [
        { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 },
      ],
    });
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
    await tip.waitFor();
    await cdp.detach();
    await page.setViewportSize({ width: 1440, height: 900 });
    assert.equal(requests.length, 0);
    await card("SiteB").getByText("在工作台打开", { exact: true }).click();
    const frame = page.frameLocator('iframe[title="SiteB"]').locator("input");
    await frame.fill("retained");
    assert.equal(await frame.evaluate(() => self.origin), "null");
    await checkCapabilities(page, frame, false);
    await click("打开应用");
    await page.locator(".picker .site-info").click();
    await tip.waitFor();
    await dialog.getByPlaceholder("搜索应用").click();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "detached" });
    await chooseApp("folder");
    await dragBar(page, "x", 60);
    assert.equal(await frame.inputValue(), "retained");
    assert.deepEqual(
      requests.map((r) => r[0]),
      ["/api/test?source=demo"],
    );
    const open = async (link, path) => {
      const pending = page.context().waitForEvent("page", { timeout: 5000 });
      await link.click();
      const popup = await pending;
      await popup.locator("input").waitFor({ timeout: 5000 });
      assert.equal(popup.url(), url + path);
      assert(await popup.evaluate(() => !opener && !document.referrer));
      await popup.close();
    };
    await open(
      page
        .locator("article")
        .filter({ has: page.locator('iframe[title="SiteB"]') })
        .getByLabel("新窗口打开"),
      "/api/test?source=demo",
    );
    await page.locator("nav .n-menu-item").first().click();
    await editSite("SiteB");
    const blocked = page.waitForEvent(
      "requestfailed",
      (r) => r.url() === url + "/deny",
    );
    await fill("SiteC", "/deny");
    await blocked;
    await open(card("SiteC").locator("a"), "/deny");
    await card("SiteC").getByLabel("更多").click();
    await page
      .locator(".n-dropdown-menu")
      .getByText("移除网站", { exact: true })
      .click();
    await dialog.getByText("移除网站", { exact: true }).last().click();
    await card("SiteC").waitFor({ state: "detached" });
    await page.reload();
    await card("folder").waitFor();
    assert.equal(await card("SiteC").count(), 0);
    await click("添加应用");
    await dialog.getByText("在线网站", { exact: true }).click();
    await dialog.getByPlaceholder("https://example.org/").fill(url + "/compat");
    await click("下一步");
    assert.equal(await toggle.getAttribute("aria-checked"), "false");
    await dialog.getByPlaceholder("为应用命名").fill("TestCompat");
    await dialog.getByRole("button", { name: "添加应用", exact: true }).click();
    await click("开启并添加");
    await card("TestCompat").waitFor();
    await stop();
    await start();
    await page.reload();
    await card("TestCompat").getByText("在工作台打开", { exact: true }).click();
    const remote = page
      .frameLocator('iframe[title="TestCompat"]')
      .locator("input");
    await remote.waitFor();
    assert(
      await remote.evaluate(() => {
        localStorage.setItem("fixture", "ok");
        try {
          void parent.document;
          return false;
        } catch {}
        return (
          self.origin === location.origin &&
          !window.credentialless &&
          localStorage.getItem("fixture") === "ok"
        );
      }),
    );
    await chooseApp("folder");
    const run = await page
      .locator('iframe[title="folder"]')
      .getAttribute("src");
    assert.equal(
      await page.locator('iframe[title="folder"]').getAttribute("sandbox"),
      "allow-scripts",
    );
    await checkCapabilities(
      page,
      page.frameLocator('iframe[title="folder"]').locator("body"),
      false,
    );
    await checkCapabilities(page, remote, true);
    const asset = await page.locator("script[src]").first().getAttribute("src");
    for (const path of [
      "/",
      "/workspace",
      "/api/apps",
      asset,
      "/missing",
      "/run/missing",
      run,
    ]) {
      redirect = new URL(path, origin).href;
      const response = page.waitForResponse(
        (r) => r.url() === redirect && r.request().isNavigationRequest(),
      );
      const blocked = page.waitForEvent(
        "requestfailed",
        (r) => r.url() === redirect,
      );
      await remote.evaluate(() => location.assign("/redirect"));
      const res = await response;
      assert.equal(
        res.headers()["x-frame-options"],
        "DENY",
        path.split("/")[1],
      );
      assert.match(
        res.headers()["content-security-policy"],
        /frame-ancestors 'none'/,
      );
      assert(!(await res.request().allHeaders()).cookie);
      await blocked;
      await page.reload();
      await chooseApp("TestCompat");
      await remote.waitFor();
    }
    await page.locator("nav .n-menu-item").first().click();
    await editSite("TestCompat");
    assert.equal(await toggle.getAttribute("aria-checked"), "true");
    await toggle.click();
    await click("保存");
    await click("继续保存");
    await dialog.waitFor({ state: "detached" });
    await card("TestCompat").getByText("在工作台打开", { exact: true }).click();
    await remote.waitFor();
    assert.equal(await remote.evaluate(() => self.origin), "null");
    await page.locator("nav .n-menu-item").first().click();
    await editSite("TestCompat");
    assert.equal(await toggle.getAttribute("aria-checked"), "false");
    await click("保存");
    await click("开启并保存");
    await dialog.waitFor({ state: "detached" });
    await page.reload();
    await card("TestCompat").getByText("在工作台打开", { exact: true }).click();
    await remote.waitFor();
    assert.equal(await remote.evaluate(() => self.origin), url);
    assert.equal(patches, 4);
    console.log("edit cancel, strict save and enable + save persisted OK");
    console.log(
      "trust toggle, browser storage, restart and 7 redirect targets OK",
    );
    for (const [path, h] of requests) {
      assert(
        [
          "/action",
          "/action?",
          "/compat",
          "/redirect",
          "/favicon.ico",
          "/api/test?source=demo",
          "/deny",
        ].includes(path),
      );
      if (
        !path.startsWith("/action") &&
        path !== "/favicon.ico" &&
        path !== "/redirect"
      )
        assert(!h.referer);
      assert(!h.cookie && !h["x-csrf"] && !h["x-appbox"]);
    }
    console.log(
      "online CRUD, restart, isolation, split, XFO and direct tabs OK",
    );
  } finally {
    server.close();
    server.closeAllConnections();
  }
}
