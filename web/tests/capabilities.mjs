import assert from "node:assert/strict";

// Exercise browser capabilities via real user clicks inside disposable frames.
export async function checkCapabilities(page, anchor, enabled, popupFixture = true) {
  const before = page.url();
  const handle = await anchor.elementHandle();
  const frame = await handle.ownerFrame();
  const buttons = frame.locator("#fixture");
  await anchor.evaluate(() => {
    const root = document.createElement("div");
    root.id = "fixture";
    root.style.cssText =
      "position:fixed;top:0;left:0;background:white;z-index:9999";
    root.innerHTML =
      '<button>popup</button><a href="/action" target="_blank">link</a><button>modal</button><a download="fixture.txt" href="data:text/plain,example">download</a><button>top</button><form target="result" action="/action"><button>submit</button></form><iframe name="result" hidden></iframe>';
    root.children[0].onclick = () => window.open("/action");
    root.children[2].onclick = () => alert("fixture");
    root.children[4].onclick = () => {
      try {
        top.location.href = location.origin + "/action";
      } catch {
        root.dataset.blocked = "yes";
      }
    };
    document.body.append(root);
  });
  const click = (name) => buttons.getByText(name, { exact: true }).click();
  const pages = page.context().pages().length;
  for (const name of ["popup", "link"]) {
    if (!enabled) {
      await click(name);
      continue;
    }
    const pending = page.context().waitForEvent("page", { timeout: 5000 }).catch(() => null);
    await click(name);
    const popup = await pending;
    if (!popup) continue;
    try {
      if (popupFixture) {
        await popup.getByText("run").click({ timeout: 4000 });
        assert(
          await popup.evaluate(
            () =>
              !window.credentialless &&
              localStorage.getItem("popup") === "ok",
          ),
        );
      }
    } finally {
      await popup.close();
    }
  }
  let modal = false,
    download;
  const onDialog = (d) => {
    modal = true;
    void d.dismiss();
  };
  const onDownload = (d) => {
    download = d;
  };
  page.on("dialog", onDialog);
  page.on("download", onDownload);
  try {
    await click("modal");
    const pending = enabled
      ? page.waitForEvent("download", { timeout: 4000 })
      : null;
    await click("download");
    if (pending) {
      const file = await pending;
      assert.equal(file.suggestedFilename(), "fixture.txt");
      await file.delete();
    }
    await click("submit");
    if (enabled) {
      if (popupFixture)
        await buttons
          .frameLocator("iframe")
          .getByText("run")
          .waitFor({ state: "attached" });
    } else {
      await page.waitForTimeout(250);
      assert(!modal && !download);
      assert.equal(
        await buttons.frameLocator("iframe").getByText("run").count(),
        0,
      );
    }
    assert.equal(page.context().pages().length, pages);
    assert.equal(page.url(), before);
    console.log(
      "capabilities",
      enabled,
      "modal",
      modal,
      "download",
      !!download,
      "top blocked",
    );
  } finally {
    page.off("dialog", onDialog);
    page.off("download", onDownload);
    await buttons.evaluate((el) => el.remove());
  }
}
