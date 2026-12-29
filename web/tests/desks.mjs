import assert from "node:assert/strict";
export async function desks({
  page,
  browser,
  base,
  start,
  stop,
  chooseApp,
  click,
}) {
  const menu = (p = page) => p.locator(".desk-more").click();
  const option = async (name, p = page) => {
    if (name === "并列竖窗") await p.locator(".desk-layout").click();
    else await menu(p);
    await p
      .locator(".desk-options")
      .getByRole("button", { name, exact: true })
      .click();
  };
  const dialog = page.locator(".n-modal");
  const action = (name) =>
    dialog.getByRole("button", { name, exact: true }).click();
  const done = (p = page) =>
    p.locator(".n-modal").first().waitFor({ state: "detached" });
  async function named(cmd, value) {
    await option(cmd);
    await dialog.getByPlaceholder("工作台名称").fill(value);
    await action("保存");
    if ((await dialog.count()) && (await dialog.innerText()).includes("切换前保存更改？")) {
      await action("放弃并切换");
    }
    await done();
    await page.locator(".desk-name").getByText(value).waitFor();
  }
  async function select(name, p = page) {
    await p.locator(p !== page ? ".n-dropdown-menu" : "nav .desktop").getByText(name, { exact: true }).click();
  }
  const order = (p) => p.locator(".tabs button").allTextContents();
  const requests = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/api/desks")) requests.push(r.method());
  });
  await page.goto(base + "/workspace");
  await chooseApp("folder");
  await chooseApp("renamed");
  await chooseApp("build");
  const original = await order(page);
  await click("并列竖窗");
  await page.locator(".divider.x").first().press("ArrowRight");
  const ratio = await page
    .locator(".divider.x")
    .first()
    .getAttribute("aria-valuenow");
  await page.locator(".slot1 .pane-title").dblclick();
  await named("另存为", "Alpha");
  assert.equal((await page.locator(".deskbar").boundingBox()).height, 49);
  assert((await page.title()).includes("工作台 / Alpha"));
  await page.locator("nav .desktop").getByText("Alpha").waitFor();
  const alphaPath = new URL(page.url()).pathname;
  assert.match(alphaPath, /^\/desk\/\d+$/);
  assert.equal(
    await page.locator('nav .sidebar-label:has-text("Alpha") small').innerText(),
    "3",
  );
  await page.locator("nav .action svg").waitFor();
  await page.locator("[data-nav=desks]").press("Enter");
  await page.locator("nav").getByText("Alpha").waitFor({state:"hidden"});
  await page.locator("[data-nav=desks]").press("Enter");
  await select("Alpha");
  assert.deepEqual(requests, ["GET", "POST", "GET"]);
  assert.equal(await page.locator(".zoomed").count(), 0, "temporary maximize is not restored from a saved desk");
  const frame = await page
    .locator('[data-pane] iframe[title="folder"]')
    .elementHandle();
  const originalFrame = await frame.contentFrame();
  await originalFrame.getByText("MODULE OK").waitFor();
  await originalFrame.evaluate(() => {
    location.hash = "in-progress";
    document.body.innerHTML = '<input><div style="height:4000px"></div>';
    window.ticks = 0;
    setInterval(() => {
      window.ticks++;
      if (window.ticks < 15) fetch("./sub/main.js?poll=" + window.ticks);
    }, 150);
  });
  await originalFrame.locator("input").fill("alpha");
  await originalFrame.evaluate(() => scrollTo(0, 140));
  assert.equal(await originalFrame.evaluate(() => scrollY), 140);
  const ticks = await originalFrame.evaluate(() => window.ticks);
  const loads = [];
  page.on("request", (r) => {
    if (r.isNavigationRequest() && r.url().includes("/run/"))
      loads.push(r.url());
  });
  await page.locator('[data-nav="desk:new"]').click();
  await dialog.getByPlaceholder("工作台名称").fill("Blank");
  await action("保存");
  await done();
  await page.locator(".desk-name").getByText("Blank").waitFor();
  assert.equal(await page.locator("iframe:visible").count(), 0);
  assert.equal(await page.locator(".background-pane iframe").count(), 3);
  await page.waitForResponse((r) => r.url().includes("main.js?poll="));
  await chooseApp("folder");
  await page
    .frameLocator('[data-pane] iframe[title="folder"]')
    .getByText("MODULE OK")
    .waitFor();
  assert.equal(await originalFrame.locator("input").inputValue(), "alpha");
  assert((await originalFrame.evaluate(() => window.ticks)) > ticks);
  assert(originalFrame.url().endsWith("#in-progress"));
  const alphaSnapshot = await page.evaluate(async () => {
    const session = await (await fetch("/api/session", { headers: { "X-AppBox": "1" } })).json();
    const rows = await (await fetch("/api/desks", { headers: { "X-AppBox": "1", "X-CSRF": session.csrf } })).json();
    return rows.find(d => d.Name === "Alpha");
  });
  const alphaMenu = () => page.locator('.sidebar-label[title="Alpha"] .desk-context-button');
  await alphaMenu().click();
  await page.locator(".n-dropdown-menu").getByText("改名", { exact: true }).click();
  await page.getByPlaceholder("工作台名称").fill("Alpha Renamed");
  await page.locator(".n-modal .desk-actions").getByRole("button", { name: "保存", exact: true }).click();
  await done();
  assert.equal((await page.locator(".desk-name").innerText()).replace(/\s+/g, " ").trim(), "工作台 / Blank");
  assert.equal(await originalFrame.locator("input").inputValue(), "alpha");
  const renamedMenu = () => page.locator('.sidebar-label[title="Alpha Renamed"] .desk-context-button');
  await renamedMenu().click();
  await page.locator(".n-dropdown-menu").getByText("另存为", { exact: true }).click();
  await page.getByPlaceholder("工作台名称").fill("Alpha Copy");
  await page.locator(".n-modal .desk-actions").getByRole("button", { name: "保存", exact: true }).click();
  await page.getByText("切换前保存更改？").waitFor();
  await action("取消");
  await done();
  const copied = await page.evaluate(async () => {
    const session = await (await fetch("/api/session", { headers: { "X-AppBox": "1" } })).json();
    const rows = await (await fetch("/api/desks", { headers: { "X-AppBox": "1", "X-CSRF": session.csrf } })).json();
    return rows.find(d => d.Name === "Alpha Copy");
  });
  assert(copied);
  assert.deepEqual(copied.Layout.IDs, alphaSnapshot.Layout.IDs, "copy uses the target workspace's saved windows");
  assert.equal((await page.locator(".desk-name").innerText()).replace(/\s+/g, " ").trim(), "工作台 / Blank");
  await page.locator('.sidebar-label[title="Alpha Copy"] .desk-context-button').click();
  await page.locator(".n-dropdown-menu").getByText("删除工作台", { exact: true }).click();
  await page.getByText("仅删除已保存的布局，保留应用和当前窗口。").waitFor();
  await page.locator(".n-modal .desk-actions button").last().click();
  await done();
  assert.equal(await page.evaluate(async () => {
    const session = await (await fetch("/api/session", { headers: { "X-AppBox": "1" } })).json();
    const rows = await (await fetch("/api/desks", { headers: { "X-AppBox": "1", "X-CSRF": session.csrf } })).json();
    return rows.some(d => d.Name === "Alpha Copy");
  }), false);
  assert.equal((await page.locator(".desk-name").innerText()).replace(/\s+/g, " ").trim(), "工作台 / Blank");
  const beforeReturn = loads.length;
  await select("Alpha Renamed");
  await action("取消");
  await done();
  assert.deepEqual(await order(page), ["folder"]);
  await select("Alpha Renamed");
  await action("保存");
  await done();
  assert.deepEqual(await order(page), original);
  assert.equal(await page.locator(".zoomed").count(), 0);
  assert.equal(loads.length, beforeReturn);
  assert(await frame.evaluate((el) => !!el.closest("[data-pane]")));
  assert.equal(await originalFrame.locator("input").inputValue(), "alpha");
  assert.equal(await originalFrame.evaluate(() => scrollY), 140);
  await page.locator(".slot1 .pane-title").dblclick();
  assert.equal(await page.locator(".deskbar small").count(), 0);
  await page.locator(".zoomed .pane-title").waitFor();
  await page.locator(".zoomed .pane-title").dblclick();
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    ratio,
  );
  await click("网格");
  await option("保存");
  await page.locator(".deskbar small").waitFor({ state: "detached" });
  await named("另存为", "Beta");
  await named("改名", "Gamma");
  const gammaPath = new URL(page.url()).pathname;
  assert.match(gammaPath, /^\/desk\/\d+$/);
  await page.locator(".slot1").getByLabel("关闭").click();
  await select("Alpha Renamed");
  await action("放弃并切换");
  await done();
  assert.deepEqual(await order(page), original);
  assert.equal(new URL(page.url()).pathname, alphaPath);
  await page.locator("nav .n-menu-item").first().click();
  assert.equal(new URL(page.url()).pathname, "/");
  await select("Gamma");
  await page.locator(".desk-name").getByText("Gamma").waitFor();
  assert.equal(new URL(page.url()).pathname, gammaPath);
  await done();
  await option("删除工作台");
  await action("删除工作台");
  await done();
  assert.equal(new URL(page.url()).pathname, "/workspace");
  assert.deepEqual(await order(page), []);
  assert.equal(await page.locator("iframe").count(), 4);
  await page.goto(base + alphaPath);
  await page.locator(".desk-name").getByText("Alpha Renamed").waitFor();
  assert.equal(new URL(page.url()).pathname, alphaPath);
  assert.deepEqual(await order(page), original);
  await click("退出");
  await page
    .locator(".n-dialog")
    .getByRole("button", { name: "退出", exact: true })
    .click();
  await page.locator(".login").waitFor();
  assert.equal(await page.locator("iframe").count(), 0);
  await stop();
  await start();
  const mobile = await browser.newPage({
    hasTouch: true,
    viewport: { width: 390, height: 780 },
  });
  mobile.setDefaultTimeout(5000);
  try {
    await mobile.goto(base + "/workspace");
    await mobile.getByLabel("用户名").fill("test");
    await mobile.getByLabel("密码").fill("光🌞1");
    await mobile.getByRole("button", { name: "登录", exact: true }).click();
    await mobile.locator("nav").waitFor();
    await mobile.goto(base + "/workspace");
    const mobileDeskRequests = [];
    mobile.on("request", (r) => {
      if (r.url().endsWith("/api/desks")) mobileDeskRequests.push(r.method());
    });
    const library = mobile.locator(".grid h2").filter({ hasText: "folder" });
    for (const [width, height] of [
      [320, 760],
      [390, 844],
      [844, 390],
    ]) {
      await mobile.setViewportSize({ width, height });
      await library.waitFor();
      assert.equal(
        await mobile
          .locator(".deskbar:visible,.tabs:visible,nav .n-menu-item:visible")
          .count(),
        0,
      );
      assert.equal(await mobile.locator("iframe").count(), 0);
      await library.click();
      const viewer = mobile.locator(".viewer iframe");
      await viewer.waitFor();
      if (width === 390) await mobile.reload();
      await mobile
        .frameLocator(".viewer iframe")
        .getByText("MODULE OK")
        .waitFor();
      const rect = await viewer.boundingBox();
      console.log("phone viewport", width, height, rect);
      assert.equal(rect.width, width);
      assert(rect.height >= height - 48);
      assert(
        await mobile.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      assert.equal(
        await mobile.locator(".viewer a").getAttribute("rel"),
        "noopener noreferrer",
      );
      if (width === 320) await mobile.goBack();
      else if (width === 390) await mobile.keyboard.press("Escape");
      else await mobile.locator(".viewer button").first().click();
      await library.waitFor();
    }
    assert.deepEqual(mobileDeskRequests, []);
    await mobile.setViewportSize({ width: 820, height: 900 });
    await mobile.locator(".fold").click();
    await mobile.locator("[data-nav=desks]").press("Enter");
    await select("Alpha Renamed", mobile);
    await mobile.locator(".fold").click();
    await mobile.locator(".desk-name").getByText("Alpha Renamed").waitFor();
    assert.deepEqual(await order(mobile), original);
    await option("保存", mobile);
    await mobile.getByText("工作台已保存").waitFor();
    await mobile.setViewportSize({ width: 1440, height: 900 });
    await mobile.locator('.panes[data-count="3"]').waitFor();
    await option("并列竖窗", mobile);
    assert.equal(
      await mobile.locator(".divider.x").first().getAttribute("aria-valuenow"),
      ratio,
    );

    await mobile.locator("nav .desktop").getByText("Blank").waitFor();
    assert.equal(
      await mobile.locator("nav .desktop").getByText("Gamma").count(),
      0,
    );
  } finally {
    await mobile.close();
  }
  console.log(
    "workspace copy/new/save/rename/delete, dirty cancel/save/discard, restart, 2nd browser mobile and widths OK",
  );
}
