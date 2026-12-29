import assert from "node:assert/strict";
export async function exchange(page, n, requests, touch = false) {
  const slot = (i) => page.locator(".slot" + i);
  const id = (i) => slot(i).getAttribute("data-pane");
  const first = await id(0),
    last = await id(n - 1);
  const input = page.frameLocator(".slot0 iframe").locator("input");
  await input.fill("keep " + first);
  await page.evaluate(() => {
    window.nodes = Array.from(document.querySelectorAll("iframe"));
  });
  const before = requests();
  const handle = slot(0).locator(".move-pane");
  const center = async (item) => {
    const { x, y, width, height } = await item.boundingBox();
    return { x: x + width / 2, y: y + height / 2 };
  };
  const a = await center(handle),
    b = await center(slot(n - 1));
  const cdp = await page.context().newCDPSession(page);
  const send = (type, ...touchPoints) =>
    cdp.send("Input.dispatchTouchEvent", { type, touchPoints });
  async function move() {
    if (touch) {
      await send("touchStart", a);
      await send("touchMove", b);
    } else {
      await page.mouse.move(a.x, a.y);
      await page.mouse.down();
      await page.mouse.move(b.x, b.y, { steps: 6 });
    }
    await page.locator(".slot" + (n - 1) + ".destination").waitFor();
    assert.equal(await id(0), first);
  }
  await move();
  if (touch) await send("touchCancel");
  else {
    await page.keyboard.press("Escape");
    await page.mouse.up();
  }
  await page.locator(".destination").waitFor({ state: "detached" });
  assert.equal(await id(0), first);
  await move();
  if (touch) await send("touchEnd");
  else await page.mouse.up();
  await page.locator('.slot0[data-pane="' + last + '"]').waitFor();
  assert.equal(await id(n - 1), first);
  assert.equal(
    await page
      .frameLocator(".slot" + (n - 1) + " iframe")
      .locator("input")
      .inputValue(),
    "keep " + first,
  );
  await slot(n - 1)
    .locator(".move-pane")
    .press("ArrowRight");
  assert.equal(await id(0), first);
  assert.equal(await input.inputValue(), "keep " + first);
  assert(
    await page.evaluate(() =>
      window.nodes.every(
        (node, i) => node === document.querySelectorAll("iframe")[i],
      ),
    ),
  );
  assert.equal(requests(), before);
  await cdp.detach();
  console.log(
    "swap + cancel + keyboard, identity, input and requests OK",
    n,
    touch ? "touch" : "mouse",
  );
}
