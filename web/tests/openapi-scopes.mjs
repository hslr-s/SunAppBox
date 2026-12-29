import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright-core";

const bundle = resolve(process.argv[2]);
const data = await mkdtemp(join(tmpdir(), "appbox-api-scope-"));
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
  await page.goto(base);
  await page.locator(".login").getByLabel("用户名", { exact: true }).fill("fixture");
  await page.locator(".login").getByLabel("密码", { exact: true }).fill("test-123");
  await page.getByRole("button", { name: "创建并进入", exact: true }).click();
  await page.locator("nav").waitFor();
  await page.goto(base + "/tokens");
  await page.getByRole("button", { name: "新建调用主体", exact: true }).first().click();
  const dialog=page.locator(".n-modal");
  for (const scope of ["app:read","app:package:update","app:compatibility:configure","app:network:configure"]) {
    const checkbox=dialog.getByRole("checkbox",{name:new RegExp(scope)});
    assert.equal(await checkbox.getAttribute("aria-checked"),"false");
  }
  const network=dialog.getByRole("checkbox",{name:/app:network:configure/});
  assert.match(await network.innerText(),/局域网/);
  await network.click();
  assert.equal(await network.getAttribute("aria-checked"),"true");
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await dialog.getByRole("button",{name:"取消",exact:true}).click();
  console.log("OpenAPI scopes UI: mobile, four new scopes default unchecked, LAN warning and opt-in");
} finally {
  await browser?.close();
  if (server.exitCode === null && !server.signalCode) {
    server.kill();
    await once(server, "exit");
  }
  await rm(data, { force: true, recursive: true });
}
