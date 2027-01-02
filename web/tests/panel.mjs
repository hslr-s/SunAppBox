// Browser fixture for the Panel modal and AppBox policy. Panel API contract is
// independently verified in internal/server/panel_test.go.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium } from "playwright-core";
const artifact = resolve(process.argv[2]);
const ip = process.env.APPBOX_TEST_PANEL_IP || "127.0.0.1";
const data = await mkdtemp(join(tmpdir(), "panel-fixture-"));
async function listen(server) {
  server.listen(0, ip);
  await once(server, "listening");
  return "http://" + ip + ":" + server.address().port;
}
let cardURL = "";
let readOnlyChecks = 0;
const panelServer = createServer((req, res) => {
  if (req.url === "/openapi/v2/me") {
    assert.equal(req.method, "GET");
    assert.equal(req.headers.authorization, "Bearer isolated-token");
    assert.equal(req.headers.cookie, undefined);
    readOnlyChecks++;
    res.setHeader("Content-Type", "application/json");
    res.end('{"id":1}');
    return;
  }
  res.setHeader("Content-Type", "text/html");
  res.end('<button id="open">Open card</button><script>document.getElementById("open").onclick=()=>{' +
    'const frame=document.createElement("iframe");frame.id="app";' +
    'frame.style="width:1000px;height:700px";frame.src=' + JSON.stringify(cardURL) +
    ';document.body.append(frame);}</script>');
});
const panel = await listen(panelServer);
const probe = createServer();
const base = await listen(probe);
await new Promise(resolve => probe.close(resolve));
const proc = spawn(join(artifact, "sun-appbox"), [], {
  env: { PATH:process.env.PATH, GIN_MODE:"release", APPBOX_ADDR:base.slice(7), APPBOX_WEB_DIR:join(artifact,"dist"), APPBOX_DATA:data, APPBOX_ALLOWED_HOSTS:ip === "127.0.0.1" ? "" : ip },
  stdio: "inherit",
});
let browser;
try {
  for (let i=0;i<50;i++) {
    if (await fetch(base + "/api/health").then(r=>r.ok).catch(()=>false)) break;
    await new Promise(resolve=>setTimeout(resolve,100));
  }
  browser=await chromium.launch({ channel:"chrome" });
  const context=await browser.newContext();
  const page=await context.newPage();
  page.setDefaultTimeout(7000);
  await page.goto(base + "/settings");
  await page.getByLabel("用户名",{exact:true}).fill("fixture");
  await page.getByLabel("密码",{exact:true}).fill("fixture-password");
  await page.getByRole("button",{name:"创建并进入"}).click();
  const settings=page.locator(".panel-settings");
  await settings.getByRole("textbox").nth(0).fill(ip === "127.0.0.1" ? "https://panel.example.invalid" : base + "/");
  await settings.getByRole("textbox").nth(1).fill(panel);
  await settings.locator('input[type="password"]').fill("isolated-token");
  if (ip !== "127.0.0.1") {
    await settings.getByRole("button",{name:"保存",exact:true}).click();
    await settings.getByText(/不能指向光匣自身/).waitFor();
    await settings.getByRole("textbox").nth(0).fill(panel + "/");
  }
  await settings.getByRole("button",{name:"保存",exact:true}).click();
  if (ip !== "127.0.0.1") {
    await settings.getByText(/令牌在传输中未加密/).waitFor();
    await settings.getByRole("button",{name:"测试已保存连接"}).click();
    await page.getByText("Sun-Panel 连接正常",{exact:true}).waitFor();
    assert.equal(readOnlyChecks, 1);
  }
  await settings.getByText("需要允许此 Sun-Panel 来源才能在弹窗中内嵌。",{exact:false}).waitFor();
  await settings.getByRole("button",{name:"允许此来源",exact:true}).click();
  await settings.getByRole("button",{name:"允许此来源",exact:true}).waitFor({state:"detached"});
  const id=await page.evaluate(async () => {
    const headers={"X-AppBox":"1","Content-Type":"application/json"};
    const {csrf}=await (await fetch("/api/session",{headers})).json();
    const cfg=await (await fetch("/api/panel",{headers:{...headers,"X-CSRF":csrf}})).text();
    if (cfg.includes("isolated-token") || !JSON.parse(cfg).allowed) throw Error("unsafe config");
    const form=new FormData();
    form.append("index.html",new File(["<h1>Stable app first version</h1>"],"index.html",{type:"text/html"}));
    const installed=await fetch("/api/apps?mode=html&name=Integration&entry=index.html",{
      method:"POST",headers:{"X-AppBox":"1","X-CSRF":csrf},body:form,
    });
    if (installed.status!==201) throw Error(await installed.text());
    const apps=await (await fetch("/api/apps",{headers:{...headers,"X-CSRF":csrf}})).json();
    return apps[0].ID;
  });
  await page.route("**/api/panel/groups",route=>route.fulfill({json:[{id:1,title:"First group"},{id:2,title:"Fixture group"}]}));
  let creates=0;
  await page.route("**/api/panel/cards",route=>{
    assert.deepEqual(route.request().postDataJSON(),{appId:id,group:2,origin:panel,cardSize:"2x2"});
    if (!cardURL) cardURL=base+"/workspace?app="+encodeURIComponent(id)+"&panel=1";
    const existing=creates++>0;
    return route.fulfill({json:{existing}});
  });
  await page.goto(base);
  for (let i=0;i<2;i++) {
    await page.locator(".app-card").getByLabel("更多").click();
    await page.getByText("添加到 Sun-Panel",{exact:true}).click();
    const modal=page.locator(".n-modal");
    const groups = modal.locator(".n-select").first();
    await groups.getByText(i === 0 ? "First group" : "Fixture group", {exact:true}).waitFor();
    if (i === 0) {
      await groups.click();
      await page.getByText("Fixture group",{exact:true}).last().click();
    }
    const picker = modal.locator(".n-select").nth(1);
    await picker.getByText(i === 0 ? "1 × 1" : "2 × 2", { exact:true }).waitFor();
    if (i === 0) {
      await picker.click();
      await page.getByText("2 × 2",{exact:true}).last().click();
    }
    await modal.getByRole("button",{name:"添加到 Sun-Panel",exact:true}).click();
    await modal.waitFor({state:"detached"});
  }
  assert.equal(creates,2);
  await page.locator(".app-card").getByLabel("更多").click();
  await page.getByText("添加到 Sun-Panel",{exact:true}).click();
  const cancelledModal=page.locator(".n-modal");
  const cancelledSize=cancelledModal.locator(".n-select").nth(1);
  await cancelledModal.locator(".n-select").first().click();
  await page.getByText("First group", {exact:true}).last().click();
  await cancelledSize.click();
  await page.getByText("1 × 2",{exact:true}).last().click();
  await cancelledModal.getByRole("button",{name:"取消",exact:true}).click();
  await cancelledModal.waitFor({state:"detached"});
  assert.equal(await page.evaluate(() => localStorage.getItem("appbox.panel.cardSize")), "2x2");

  assert.equal(await page.evaluate(() => JSON.parse(localStorage.getItem("appbox.panel.lastGroup")).id), 2);
  await page.unroute("**/api/panel/groups");
  await page.route("**/api/panel/groups",route=>route.fulfill({json:[{id:1,title:"First group"}]}));
  await page.locator(".app-card").getByLabel("更多").click();
  await page.getByText("添加到 Sun-Panel",{exact:true}).click();
  const removedModal=page.locator(".n-modal");
  await removedModal.locator(".n-select").first().getByText("First group",{exact:true}).waitFor();
  await removedModal.getByRole("button",{name:"取消",exact:true}).click();
  const cardPage=await page.context().newPage();
  await cardPage.goto(panel);
  await cardPage.getByRole("button",{name:"Open card"}).click();
  const box=cardPage.frameLocator("#app");
  await box.frameLocator(".standalone-view iframe").getByText("Stable app first version",{exact:true}).waitFor({timeout:7000});
  const stableURL=cardURL;
  await page.evaluate(async id => {
    const headers={"X-AppBox":"1"};
    const {csrf}=await (await fetch("/api/session",{headers})).json();
    const url="/api/apps/"+id+"/package?mode=html&entry=index.html";
    const upload=async endpoint => {
      const form=new FormData();
      form.append("index.html",new File(["<h1>Stable app second version</h1>"],"index.html",{type:"text/html"}));
      const response=await fetch(endpoint,{method:"POST",headers:{...headers,"X-CSRF":csrf},body:form});
      if(!response.ok) throw Error(await response.text());
      return response.json();
    };
    const {digest,oldVersion}=await upload(url);
    const updated=await upload(url+"&confirm=true&previousVersion="+oldVersion+"&digest="+digest);
    if(updated.ID!==id) throw Error("app ID changed");
  },id);
  await cardPage.reload();
  await cardPage.getByRole("button",{name:"Open card"}).click();
  assert.equal(cardURL,stableURL);
  await box.frameLocator(".standalone-view iframe").getByText("Stable app second version",{exact:true}).waitFor({timeout:7000});
  const guest=await browser.newPage();
  await guest.goto(panel);
  await guest.getByRole("button",{name:"Open card"}).click();
  await guest.frameLocator("#app").getByRole("link",{name:"在新标签页登录并打开应用"}).waitFor({timeout:7000});
  console.log("Sun-Panel fixture: settings, exact origin, masked token, group selection, modal with saved session and guest login link OK");
} finally {
  await browser?.close();
  if (proc.exitCode===null && !proc.signalCode) {
    const ended=once(proc,"exit");proc.kill();await ended;
  }
  panelServer.close();
  await rm(data,{recursive:true,force:true});
}
