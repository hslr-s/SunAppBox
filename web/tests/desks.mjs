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
  const tempNames = () => page.locator('nav .n-menu-item[data-nav^="/desk/-"]').evaluateAll(
    (items) => items.map((item) => item.getAttribute("data-nav")),
  );
  const requests = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/api/desks")) requests.push(r.method());
  });
  const getSavedDesks = () => page.evaluate(async () => {
    const session = await (await fetch("/api/session", { headers: { "X-AppBox": "1" } })).json();
    return (await (await fetch("/api/desks", { headers: { "X-AppBox": "1", "X-CSRF": session.csrf } })).json());
  });
  const getTemps = () => page.evaluate(() => JSON.parse(localStorage.getItem("appbox.tempDesks") || "[]"));

  // Start with a clean set of temporary workspaces; existing saved ones stay.
  await page.evaluate(() => {
    localStorage.removeItem("appbox.tempDesks");
    localStorage.removeItem("appbox.tempDeskSeq");
  });
  await page.goto(base + "/workspace");
  await page.locator(".desk-name").getByText("工作台 1").waitFor();
  assert.match(new URL(page.url()).pathname, /^\/desk\/-\d+$/);
  assert.equal(await dialog.count(), 0, "creating a temporary workspace does not ask for a name");
  assert.equal(await page.locator("nav").getByText("临时", { exact: false }).count(), 0);
  assert.equal((await getTemps()).length, 1);
  assert.equal((await tempNames()).length, 1);
  const savedBefore = await getSavedDesks();
  assert(savedBefore.length > 0, "existing saved workspaces are preserved");
  assert.ok(
    await page.locator('nav [data-nav="/desk/' + savedBefore[0].ID + '"]').evaluate((el, nav) =>
      el.compareDocumentPosition(document.querySelector(nav)) & Node.DOCUMENT_POSITION_FOLLOWING,
      'nav [data-nav^="/desk/-"]',
    ),
    "temporary workspaces are listed below saved ones",
  );

  await chooseApp("folder");
  await chooseApp("renamed");
  await chooseApp("build");
  const original = await order(page);
  const twoApps = original.filter((n) => n !== "renamed");
  await click("并列竖窗");
  await page.locator(".divider.x").first().press("ArrowRight");
  const ratio = await page
    .locator(".divider.x")
    .first()
    .getAttribute("aria-valuenow");
  await page.locator(".slot1 .pane-title").dblclick();
  await page.locator(".zoomed").waitFor();
  assert.equal(await getTemps().then((t) => t[0].Layout.Max), "", "temporary maximize is not saved in the layout");
  await page.locator(".zoomed .pane-title").dblclick();
  assert.equal(await page.locator(".deskbar small").count(), 0, "temporary workspaces are always auto-saved");
  assert.equal(await getTemps().then((t) => t[0].Layout.IDs.length), 3);

  const frame = await page
    .locator('[data-pane] iframe[title="folder"]')
    .elementHandle();
  let originalFrame = await frame.contentFrame();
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

  // Create a second temporary workspace without a dialog.
  await page.locator('[data-nav="desk:new"]').click();
  await page.locator(".desk-name").getByText("工作台 2").waitFor();
  assert.equal(await dialog.count(), 0);
  assert.equal(await page.locator("iframe:visible").count(), 0);
  assert.deepEqual(await tempNames(), ["/desk/-1", "/desk/-2"]);
  const hiddenTicks = await originalFrame.evaluate(() => window.ticks);
  await page.waitForTimeout(350);
  assert((await originalFrame.evaluate(() => window.ticks)) > hiddenTicks, "hidden iframes keep running");

  // Switching back restores layout and keeps iframe instances running.
  await select("工作台 1");
  assert.deepEqual(await order(page), original);
  assert.equal(await page.locator(".zoomed").count(), 0);
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    ratio,
  );
  assert(await frame.evaluate((el) => !!el.closest("[data-pane]")));
  assert.equal(await originalFrame.locator("input").inputValue(), "alpha");
  assert((await originalFrame.evaluate(() => window.ticks)) > ticks);
  assert(originalFrame.url().endsWith("#in-progress"));
  assert.equal(loads.length, 0, "switching workspaces does not reload iframes");

  // Refresh and logout/login keep temporary workspaces.
  await page.reload();
  await page.locator(".desk-name").getByText("工作台 1").waitFor();
  assert.deepEqual(await order(page), original);
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    ratio,
  );
  await click("退出");
  await page
    .locator(".n-dialog")
    .getByRole("button", { name: "退出", exact: true })
    .click();
  await page.locator(".login").waitFor();
  await page.getByLabel("用户名").fill("test");
  await page.getByLabel("密码").fill("光🌞1");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.locator(".desk-name").getByText("工作台 1").waitFor();
  assert.deepEqual(await order(page), original);
  assert.equal((await tempNames()).length, 2);
  // Full reload and re-login recreate DOM frames; layout and apps stay intact.
  const reloadedFrame = await page
    .locator('.panes article:not(.background-pane) iframe[title="folder"]')
    .elementHandle();
  originalFrame = await reloadedFrame.contentFrame();
  await originalFrame.getByText("MODULE OK").waitFor();
  await originalFrame.evaluate(() => (window.stateMarker = "same"));

  // Saving a temporary workspace asks for a name and converts it in place.
  const beforeConvert = loads.length;
  const savedIDs = (await getTemps())[0].Layout.IDs;
  await option("保存");
  await dialog.getByPlaceholder("工作台名称").fill("Alpha");
  await action("保存");
  await done();
  await page.locator(".desk-name").getByText("Alpha").waitFor();
  const alphaPath = new URL(page.url()).pathname;
  assert.match(alphaPath, /^\/desk\/\d+$/);
  assert.deepEqual(await order(page), original);
  assert.equal(
    await page.locator(".divider.x").first().getAttribute("aria-valuenow"),
    ratio,
  );
  assert.equal(loads.length, beforeConvert, "conversion keeps iframe instances");
  assert.equal(await originalFrame.evaluate(() => window.stateMarker), "same");
  assert.equal((await getTemps()).length, 1, "converted desk is no longer temporary");
  assert.equal((await tempNames()).length, 1);
  assert.equal(
    await page.locator('nav .sidebar-label:has-text("Alpha") small').innerText(),
    "3",
  );
  const alphaSnapshot = (await getSavedDesks()).find((d) => d.Name === "Alpha");
  assert.deepEqual(alphaSnapshot.Layout.IDs, savedIDs);
  assert.deepEqual(await order(page), original);

  // Formal workspaces still use explicit manual save.
  await page.locator(".slot1").getByLabel("关闭").click();
  assert.equal(await page.locator(".deskbar small").count(), 1);
  await option("保存");
  await page.locator(".deskbar small").waitFor({ state: "detached" });
  assert.equal(
    (await getSavedDesks()).find((d) => d.Name === "Alpha").Layout.IDs.length,
    2,
  );
  const alphaMenu = () => page.locator('.sidebar-label[title="Alpha"] .desk-context-button');
  const renameItem = () => page.locator(".n-dropdown-menu").getByText("改名", { exact: true });
  await alphaMenu().click();
  await renameItem().waitFor({ state: "visible" });
  await page.locator(".desk-name").click();
  await renameItem().waitFor({ state: "hidden" });
  await alphaMenu().click();
  await alphaMenu().click();
  await renameItem().waitFor({ state: "hidden" });
  await alphaMenu().click();
  await renameItem().click();
  await dialog.getByPlaceholder("工作台名称").fill("Alpha Renamed");
  await page.locator(".n-modal .desk-actions").getByRole("button", { name: "保存", exact: true }).click();
  await done();
  assert.equal((await page.locator(".desk-name").innerText()).replace(/\s+/g, " ").trim(), "工作台 / Alpha Renamed");
  assert.equal(await originalFrame.evaluate(() => window.stateMarker), "same");
  await page.locator(".divider.x").first().press("ArrowLeft");
  await page.locator('.sidebar-label[title="Alpha Renamed"] .desk-context-button').click();
  await page.locator(".n-dropdown-menu").getByText("另存为", { exact: true }).click();
  await dialog.getByPlaceholder("工作台名称").fill("Alpha Copy");
  await page.locator(".n-modal .desk-actions").getByRole("button", { name: "保存", exact: true }).click();
  await page.getByText("切换前保存更改？").waitFor();
  await action("取消");
  await done();
  const copied = (await getSavedDesks()).find((d) => d.Name === "Alpha Copy");
  assert(copied);
  const alphaRenamed = (await getSavedDesks()).find((d) => d.Name === "Alpha Renamed");
  assert.deepEqual(copied.Layout.IDs, alphaRenamed.Layout.IDs, "copy uses the target workspace's saved windows");
  await option("保存");
  await page.locator(".deskbar small").waitFor({ state: "detached" });
  await page.locator('.sidebar-label[title="Alpha Copy"] .desk-context-button').click();
  await page.locator(".n-dropdown-menu").getByText("删除工作台", { exact: true }).click();
  await page.getByText("仅删除已保存的布局，保留应用和当前窗口。").waitFor();
  await page.locator(".n-modal .desk-actions button").last().click();
  await done();
  assert.equal((await getSavedDesks()).some((d) => d.Name === "Alpha Copy"), false);
  assert.equal((await page.locator(".desk-name").innerText()).replace(/\s+/g, " ").trim(), "工作台 / Alpha Renamed");

  // Unsaved formal changes are confirmed before switching.
  const beforeReturn = loads.length;
  await page.locator(".divider.x").first().press("ArrowLeft");
  await select("工作台 2");
  await action("取消");
  await done();
  assert.equal(await page.locator(".deskbar small").count(), 1);
  await select("工作台 2");
  await action("保存");
  await done();
  await select("Alpha Renamed");
  assert.deepEqual(await order(page), twoApps);
  assert.equal(await originalFrame.evaluate(() => window.stateMarker), "same");

  // Library "open" menu starts with "+ 新建工作台" and reuses an empty one or creates + opens.
  await page.locator("nav .n-menu-item").first().click();
  await page.locator(".grid .n-card").filter({ hasText: "folder" }).getByRole("button", { name: "打开", exact: true }).click();
  const openMenu = page.locator(".n-dropdown-menu");
  await openMenu.getByText("新建工作台", { exact: true }).waitFor();
  await openMenu.getByText("Alpha Renamed", { exact: true }).waitFor();
  await openMenu.getByText("工作台 2", { exact: true }).waitFor();
  assert.ok(
    await openMenu.getByText("新建工作台", { exact: true }).evaluate((el, next) =>
      el.compareDocumentPosition(next) & Node.DOCUMENT_POSITION_FOLLOWING,
      (await openMenu.getByText("Alpha Renamed", { exact: true }).elementHandle()),
    ),
  );
  await openMenu.getByText("新建工作台", { exact: true }).click();
  await page.locator(".desk-name").getByText("工作台 2").waitFor();
  assert.equal(new URL(page.url()).pathname, "/desk/-2", "reuses the empty temporary workspace");
  assert.deepEqual(await order(page), ["folder"]);
  assert.equal((await getTemps()).length, 1, "no extra empty workspace is created");

  // Deleting a temporary workspace requires confirmation and never calls the API.
  const deletesBefore = requests.filter((m) => m === "DELETE").length;
  await page.locator('.sidebar-label[title="工作台 2"] .desk-context-button').click();
  await page.locator(".n-dropdown-menu").getByText("删除工作台", { exact: true }).click();
  await page.getByText("仅删除此工作台，不影响应用和其他工作台。").waitFor();
  await action("取消");
  await done();
  assert.equal((await getTemps()).some((d) => d.Name === "工作台 2"), true);
  await page.locator('.sidebar-label[title="工作台 2"] .desk-context-button').click();
  await page.locator(".n-dropdown-menu").getByText("删除工作台", { exact: true }).click();
  await action("删除工作台");
  await done();
  assert.equal((await getTemps()).some((d) => d.Name === "工作台 2"), false);
  assert.equal(requests.filter((m) => m === "DELETE").length, deletesBefore);
  assert.equal((await getTemps()).length, 0);

  // Deleting temporary workspaces must not reuse their numbers or IDs.
  await page.locator('[data-nav="desk:new"]').click();
  const nextName = (await page.locator(".desk-name span:last-child").innerText()).trim();
  assert.equal(nextName, "工作台 3", "new temporary workspace continues the sequence");
  assert.deepEqual((await getTemps()).map((d) => [d.ID, d.Name]), [[-3, "工作台 3"]]);
  await option("删除工作台");
  await page.waitForFunction(() => JSON.parse(localStorage.getItem("appbox.tempDesks") || "[]").length === 0);
  assert.equal(await dialog.count(), 0, "empty workspace deletes without confirmation");
  assert.equal((await getTemps()).length, 0);

  await page.goto(base + alphaPath);
  await page.locator(".desk-name").getByText("Alpha Renamed").waitFor();
  assert.equal(new URL(page.url()).pathname, alphaPath);
  assert.deepEqual(await order(page), twoApps);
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
    assert.deepEqual(await order(mobile), twoApps);
    await option("保存", mobile);
    await mobile.getByText("工作台已保存").waitFor();
    await mobile.setViewportSize({ width: 1440, height: 900 });
    await mobile.locator('.panes[data-count="2"]').waitFor();
    await option("并列竖窗", mobile);
    await mobile.locator(".panes.parallel").waitFor();
    await mobile.locator(".desk-layout").click();
    await mobile.locator(".desk-options").getByRole("button", { name: "网格", exact: true }).click();
    await mobile.locator("nav .desktop").getByText("Alpha Renamed").waitFor();
  } finally {
    await mobile.close();
  }
  console.log(
    "multiple temporary desks auto-name/auto-save, switch/reload/relogin, save-to-formal, library new, delete confirm, formal manual save and mobile OK",
  );
}
