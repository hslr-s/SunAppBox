import assert from "node:assert/strict";
import { chromium } from "playwright-core";

const [base, target] = process.argv.slice(2);
assert(base && target);
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.setDefaultTimeout(7000);
  const button = (root, name) => root.getByRole("button", { name, exact: true });
  const dialog = page.locator(".n-modal");
  const card = name => page.locator(".app-card").filter({ has: page.getByRole("heading", { name, exact: true }) });
  await page.goto(base);
  await page.locator(".login").getByLabel("用户名", { exact: true }).fill("fixture");
  await page.locator(".login").getByLabel("密码", { exact: true }).fill("test-123");
  await button(page, "创建并进入").click();
  await page.locator("nav").waitFor();
  const html = `<p>fixture</p><script>
    window.relay = (request, key = location.pathname.split("/")[3]) => new Promise(resolve => {
      const pipe = new MessageChannel();
      const timeout = setTimeout(() => { pipe.port1.close(); resolve({error:"timeout"}); }, 1200);
      pipe.port1.onmessage = ({data}) => { clearTimeout(timeout); pipe.port1.close(); resolve(data); };
      parent.postMessage({type:"appbox.network.request", runtimeKey:key, request}, "*", [pipe.port2]);
    });
  </script>`;
  async function install(name) {
    await button(page, "添加应用").click();
    await dialog.locator('input[type=file][accept=".html,.htm,.zip"]').setInputFiles({
      name: name + ".html", mimeType: "text/html", buffer: Buffer.from(html),
    });
    await button(dialog, "下一步").click();
    await dialog.getByLabel("AppID", { exact: true }).waitFor();
    await button(dialog, "添加应用").click();
    await card(name).waitFor();
  }
  await install("relay");
  await install("other");
  await button(card("relay"), "打开").click();
  const runtime = async (name) => {
    const locator = page.locator('iframe[title="' + name + '"]');
    await locator.waitFor();
    const content = await (await locator.elementHandle()).contentFrame();
    await content.waitForFunction(() => typeof window.relay === "function");
    return content;
  };
  const send = (frame, request, key) => frame.evaluate(([params, proof]) => window.relay(params, proof), [request, key]);
  assert.equal((await send(await runtime("relay"), {targetUrl:target})).error, "networkDenied");
  await page.locator(".viewer button").first().click();
  async function savePolicy(enabled) {
    await card("relay").getByLabel("更多").click();
    await page.locator(".n-dropdown-menu").getByText("编辑应用", {exact:true}).click();
    const toggle=dialog.getByRole("switch",{name:"网络透传"});
    if ((await toggle.getAttribute("aria-checked")==="true")!==enabled) await toggle.click();
    await dialog.getByLabel("允许的目标源").fill(target);
    await button(dialog,"保存").click();
    await dialog.waitFor({state:"detached"});
  }
  await savePolicy(true);
  await button(card("relay"),"打开").click();
  let frame=await runtime("relay");
  assert.deepEqual(await send(frame,{targetUrl:target+"/post",method:"POST",headers:{"Authorization":"Bearer fixture"},body:'{"value":7}'}),{ok:true,status:200,body:"POST authorized"});
  assert.equal((await send(frame,{targetUrl:target+"/redirect"})).error,"networkRedirect");
  assert.equal((await send(frame,{targetUrl:target+"/oversize"})).error,"networkFailed");
  assert.equal((await send(frame,{targetUrl:"http://127.0.0.1:8300/"})).error,"networkDenied");
  const key=new URL(frame.url()).pathname.split("/")[3];
  await page.locator(".viewer button").first().click();
  await button(card("other"),"打开").click();
  assert.equal((await send(await runtime("other"),{targetUrl:target},key)).error,"networkDenied");
  await page.locator(".viewer button").first().click();
  await savePolicy(false);
  await button(card("relay"),"打开").click();
  frame=await runtime("relay");
  assert.equal((await send(frame,{targetUrl:target})).error,"networkDenied");
  console.log("Network relay browser: disabled, explicit LAN POST, redirect and response limit, cross-frame proof rejection, revocation");
} finally {
  await browser.close();
}
