import type { Page } from "@playwright/test";
import { expect, openGame, test } from "../fixtures";

function editDialog(page: Page) {
  return page.getByRole("dialog", { name: "ゲームを編集" });
}

async function openEdit(page: Page) {
  await page.getByRole("button", { name: "その他の操作" }).click();
  await page.getByRole("button", { name: "編集", exact: true }).click();
  await expect(editDialog(page)).toBeVisible();
}

test("編集/ゲームごとの下書きが、別のゲームの編集に混ざらない", async ({ pcA, games }) => {
  const x = await games.add(pcA, { title: "E2E 下書きのゲーム X", saves: {} });
  const y = await games.add(pcA, { title: "E2E 下書きのゲーム Y", saves: {} });
  const a = await pcA.launch();

  await openGame(a, x.title);
  await openEdit(a);
  const titleBox = editDialog(a).getByRole("textbox", { name: "タイトル" });
  await titleBox.fill("E2E X の下書き");
  await a.keyboard.press("Escape");
  await expect(editDialog(a)).toBeHidden();
  await a.getByRole("button", { name: "戻る" }).click();

  await openGame(a, y.title);
  await openEdit(a);
  await expect(titleBox).toHaveValue(y.title);
  await a.keyboard.press("Escape");
  await a.getByRole("button", { name: "戻る" }).click();

  await openGame(a, x.title);
  await openEdit(a);
  await expect(titleBox).toHaveValue("E2E X の下書き");
});

test("編集/保存すると閉じて、詳細に変えた内容が出る", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 保存する前", saves: {} });
  const a = await pcA.launch();
  await openGame(a, game.title);
  await openEdit(a);
  await editDialog(a).getByRole("textbox", { name: "タイトル" }).fill("E2E 保存した後");
  await editDialog(a).getByRole("textbox", { name: "ブランド（任意）" }).fill("E2E 変えたブランド");
  await editDialog(a).getByRole("button", { name: "保存", exact: true }).click();
  // 後片付けの game delete --remote は、この PC の登録のタイトルで確かめる
  game.title = "E2E 保存した後";

  await expect(editDialog(a)).toBeHidden();
  await expect(a.getByRole("heading", { name: "E2E 保存した後" })).toBeVisible();
  await expect(a.locator("main")).toContainText("E2E 変えたブランド");
});
