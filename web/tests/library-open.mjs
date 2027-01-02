// Choose the current workspace from a library card in desktop regression tests.
export async function openFromLibrary(page, card) {
  const active = (await page.locator(".desk-name span:last-child").textContent())?.trim();
  await card.getByRole("button", { name: "打开", exact: true }).click();
  const menu = page.locator(".n-dropdown-menu");
  if (active && active !== "工作台") await menu.getByText(active, { exact: true }).click();
  else await menu.getByText("新建工作台", { exact: true }).click();
}
