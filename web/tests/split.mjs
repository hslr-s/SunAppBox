import assert from "node:assert/strict";
export async function dragBar(page, axis, distance, cdp, second = false) {
  const bar = page.locator(".divider." + axis).nth(Number(second));
  const rect = await bar.boundingBox();
  const x = rect.x + rect.width / 2,
    y = rect.y + rect.height / 2;
  const dx = axis === "x" ? distance : 0,
    dy = axis === "y" ? distance : 0;
  const pane = page.locator(
    second ? (axis === "x" ? ".slot2" : ".slot1") : ".slot0",
  );
  const before = await pane.boundingBox();
  if (cdp) {
    for (const [type, touchPoints] of [
      ["touchStart", [{ x, y }]],
      ["touchMove", [{ x: x + dx, y: y + dy }]],
      ["touchEnd", []],
    ]) {
      await cdp.send("Input.dispatchTouchEvent", { type, touchPoints });
    }
  } else {
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + dx, y + dy, { steps: 8 });
    await page.mouse.up();
  }
  const key = axis === "x" ? "width" : "height";
  const after = await pane.boundingBox();
  console.log(cdp ? "touch" : "mouse", key, before[key], after[key]);
  assert(Math.abs(after[key] - before[key] - distance) < 12);
}
export async function fourGrid(page, cdp, frame, chooseApp, click) {
  await chooseApp("build");
  await page
    .frameLocator('.panes article:not(.background-pane) iframe[title="build"]')
    .getByText("Vue build OK")
    .waitFor();
  await click("重置均分");
  const calls = [];
  const track = (req) => {
    if (/\/(api|run)\//.test(req.url())) calls.push(req.resourceType());
  };
  page.on("request", track);
  const geometry = async () =>
    Promise.all(
      [0, 1, 2, 3].map((i) => page.locator(".slot" + i).boundingBox()),
    );
  const close = (a, b) => assert(Math.abs(a - b) < 1, JSON.stringify({ a, b }));
  async function tiled() {
    const [a, b, c, d] = await geometry();
    const grid = await page.locator(".panes").boundingBox();
    for (const [left, right] of [
      [a, b],
      [c, d],
    ]) {
      close(left.x, grid.x);
      close(left.x + left.width + 16, right.x);
      close(right.x + right.width, grid.x + grid.width);
    }
    for (const [top, bottom] of [
      [a, c],
      [b, d],
    ]) {
      close(top.y, grid.y);
      close(top.y + top.height + 16, bottom.y);
      close(bottom.y + bottom.height, grid.y + grid.height);
    }
    assert(
      Math.abs(a.width - c.width) < 1 || Math.abs(a.height - b.height) < 1,
    );
  }
  assert.equal(await page.locator(".divider").count(), 4);
  const aligned = await geometry();
  await dragBar(page, "x", 100);
  await tiled();
  close((await geometry())[2].width, aligned[2].width);
  await dragBar(page, "x", -70, cdp, true);
  await tiled();
  const rows = await geometry();
  assert(rows[0].width - rows[2].width > 140);
  await dragBar(page, "y", 60, null, true);
  await tiled();
  const cols = await geometry();
  close(cols[0].width, cols[2].width);
  close(cols[0].height, aligned[0].height);

  await dragBar(page, "y", -55, cdp);
  await tiled();
  close((await geometry())[1].height, cols[1].height);
  const handle = await page.locator(".junction").boundingBox();
  const first = page.locator(".slot0");
  const before = await first.boundingBox();
  await page.mouse.move(handle.x + 15, handle.y + 15);
  await page.mouse.down();
  await page.mouse.move(handle.x - 42, handle.y + 60, { steps: 6 });
  await page.mouse.up();
  const after = await first.boundingBox();
  assert(after.width < before.width - 40 && after.height > before.height + 35);
  await tiled();
  const restored = await geometry();
  close(restored[0].width, restored[2].width);
  close(restored[0].height, restored[1].height);
  await page.locator(".divider.x").first().press("End");
  const boxes = await page
    .locator(".panes article:visible")
    .evaluateAll((els) => els.map((e) => e.getBoundingClientRect().toJSON()));
  boxes.sort((a, b) => a.y - b.y || a.x - b.x);
  assert.equal(boxes.length, 4);
  assert.equal(boxes[0].x, boxes[2].x);
  assert.equal(boxes[0].y, boxes[1].y);
  const grid = await page.locator(".panes").boundingBox();
  for (const b of boxes) {
    assert(b.width >= 200 && b.height >= 168);
    assert(
      b.right <= grid.x + grid.width + 1 &&
        b.bottom <= grid.y + grid.height + 1,
    );
  }
  await tiled();
  await page.locator(".divider.x.second").press("Home");
  await tiled();
  await click("重置均分");
  for (const bar of await page.locator(".divider").all())
    assert.equal(await bar.getAttribute("aria-valuenow"), "50");
  assert.equal(await frame.evaluate(() => window.stateMarker), 42);
  page.off("request", track);
  assert.deepEqual(calls, []);
  await page.locator(".divider.y.second").press("Shift+ArrowDown");
  const saved = await geometry();
  const nameDesk = async (cmd, name) => {
    await page.locator(".desk-more").click();
    await page.locator(".desk-options").getByText(cmd, { exact: true }).click();
    await page.getByPlaceholder("工作台名称").fill(name);
    await page.locator(".n-modal").getByText("保存", { exact: true }).click();
    // Copying the current unsaved layout creates the copy first, then asks
    // whether to leave the current workspace. The copy itself is already saved.
    const modal = page.locator(".n-modal");
    if ((await modal.count()) && (await modal.innerText()).includes("切换前保存更改？")) {
      await modal.getByText("放弃并切换", { exact: true }).click();
    }
    await page.locator(".n-modal").waitFor({ state: "detached" });
    await page.locator(".desk-name").getByText(name).waitFor();
  };
  await nameDesk("另存为", "Four");
  await page.locator(".desk-more").click();
  await page.locator(".desk-options").getByText("新建工作台", { exact: true }).click();
  await page.locator(".n-modal").waitFor({ state: "detached" });
  const fresh = (await page.locator(".desk-name span:last-child").innerText()).trim();
  assert.match(fresh, /^工作台 \d+$/);
  assert.equal(await page.locator("iframe:visible").count(), 0);
  await page.locator("nav .desktop").getByText("Four", { exact: true }).click();
  if (await page.locator(".n-modal").isVisible())
    await page.locator(".n-modal").getByText("放弃并切换", { exact: true }).click();
  await page.locator(".desk-name").getByText("Four").waitFor();
  await page.locator(".divider.y.second").waitFor();
  assert.deepEqual(await geometry(), saved);
  assert.equal(await frame.evaluate(() => window.stateMarker), 42);
  assert.equal(await page.locator(".deskbar small").count(), 0);
  await click("重置均分");
  console.log(
    "four independent grips, axis alignment, touch, keyboard and workspace restore OK",
  );
  const keepPath = new URL(frame.url()).pathname;
  const slot0Path = new URL(await page.locator(".slot0 iframe").getAttribute("src"), page.url()).pathname;
  const closeSlot = slot0Path === keepPath ? ".slot1" : ".slot0";
  await page.locator(closeSlot).getByLabel("关闭").click();
  assert.equal(await page.locator(".panes article:not(.background-pane) iframe").count(), 3);
  await chooseApp("build");
  const reopenedSlot0Path = new URL(await page.locator(".slot0 iframe").getAttribute("src"), page.url()).pathname;
  await page.locator(reopenedSlot0Path === keepPath ? ".slot1" : ".slot0").getByLabel("关闭").click();
  assert.equal(await frame.evaluate(() => window.stateMarker), 42);
  console.log("4 panes, minimum sizes, reset, no reload, reopen OK");
}
