import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
export const codes = [
  "zh-CN",
  "zh-TW",
  "en-US",
  "ja-JP",
  "ko-KR",
  "es-ES",
  "fr-FR",
  "ru-RU",
];
const dictionaries = codes.map((code) =>
  JSON.parse(
    readFileSync(
      new URL("../src/locales/" + code + ".json", import.meta.url),
      "utf8",
    ),
  ),
);
const keys = Object.keys(dictionaries[0]).sort();
for (const dict of dictionaries) {
  assert.deepEqual(Object.keys(dict).sort(), keys);
  for (const key of keys) {
    assert(dict[key].trim(), key);
    assert.deepEqual(
      dict[key].match(/{\w+}/g),
      dictionaries[0][key].match(/{\w+}/g),
      key,
    );
  }
}
console.log(codes.length, "locales,", keys.length, "matching keys");
export async function checkLocales(page, stage) {
  const picker = page.getByTestId("language");
  for (const [i, code] of codes.entries()) {
    const text = dictionaries[i];
    await picker.selectOption(code);
    await page.locator('html[lang="' + code + '"]').waitFor();
    await page
      .getByRole("heading", { name: text[stage], exact: true })
      .waitFor();
    if (stage === "library") {
      await page
        .getByRole("button", { name: text.add, exact: true })
        .click();
      await page.getByText(text.drag, { exact: true }).waitFor();
      await page.getByText(text.online, { exact: true }).click();
      await page.getByText(text.siteHint, { exact: true }).waitFor();
      assert(
        await page
          .locator(".n-modal")
          .evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
        code,
      );
      await page
        .getByRole("button", { name: text.cancel, exact: true })
        .click();
      await page.locator(".n-modal").waitFor({ state: "detached" });
    }
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      code,
    );
  }
  await picker.selectOption("en-US");
  await page.reload();
  await page
    .getByRole("heading", { name: dictionaries[2][stage], exact: true })
    .waitFor();
  const logo = page.locator(".login-brand img,.brand img");
  await logo.waitFor({ state: "attached" });
  assert(
    await logo.evaluate(async (el) => {
      await el.decode();
      return (
        el.naturalWidth > 0 &&
        el.src === document.querySelector("link[rel=icon]").href
      );
    }),
  );
  await picker.selectOption("zh-CN");
  console.log(stage, "switching, refresh and logo OK");
}
