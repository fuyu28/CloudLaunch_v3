import { expect, test } from "../fixtures";

test("登録の画面/実行ファイルの欄にいたまま「登録」を押すと、1 回目でゲームの詳細の画面に移る", async ({ pcA, games }) => {
  const title = "E2E 欄にいたまま登録";
  const files = await games.prepareRegister(pcA, "register");
  const a = await pcA.launch();
  await a.getByRole("button", { name: "ゲームを登録" }).click();
  await a.getByRole("textbox", { name: "タイトル" }).fill(title);
  await a.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  await a.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
  await a.getByRole("button", { name: "登録", exact: true }).click();

  await expect(a.getByRole("heading", { name: title })).toBeVisible();
});
