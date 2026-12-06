import path from "node:path";
import { expect, makeGameFiles, test } from "../fixtures";

test("登録の画面/実行ファイルの欄にいたまま「登録」を押すと、1 回目でゲームの詳細の画面に移る", async ({ pcA }) => {
  const title = "E2E 欄にいたまま登録";
  const files = await makeGameFiles(pcA, "stay", {});
  const a = await pcA.launch();
  await a.getByRole("button", { name: "ゲームを登録" }).click();
  const titleBox = a.getByRole("textbox", { name: "タイトル" });
  await titleBox.fill(title);
  // 実行ファイルの欄が空のときの検査の応答（実行ファイルに「入れてください」を持つ）が届いてから押す。直す前は、押して欄から
  // 離れた瞬間にこの応答の文が出てボタンがずれ、押下が失われていた（#201）。応答が届いたことは、セーブフォルダのエラーが
  // 消えることで確かめる
  const saveFolder = a.getByRole("textbox", { name: "セーブフォルダ" });
  await saveFolder.fill(path.join(files.saveDir, "missing"));
  await titleBox.focus();
  await expect(a.getByText("フォルダが見つかりません")).toBeVisible();
  await saveFolder.fill(files.saveDir);
  await a.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
  await expect(a.getByText("フォルダが見つかりません")).toBeHidden();

  await a.getByRole("button", { name: "登録", exact: true }).click();
  await expect(a.getByRole("heading", { name: title })).toBeVisible();
});

test("登録の画面/エラーの出ている実行ファイルの欄を直し、欄にいたまま人の速さで「登録」を押すと、1 回目でゲームの詳細の画面に移る", async ({
  pcA,
}) => {
  const title = "E2E 直してすぐ登録";
  const files = await makeGameFiles(pcA, "fix", {});
  const a = await pcA.launch();
  await a.getByRole("button", { name: "ゲームを登録" }).click();
  await a.getByRole("textbox", { name: "タイトル" }).fill(title);
  await a.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  const exe = a.getByRole("textbox", { name: "実行ファイル" });
  await exe.fill(path.join(path.dirname(files.exe), "Missing.exe"));
  await exe.press("Tab");
  await expect(a.getByText("実行ファイルが見つかりません")).toBeVisible();
  await exe.fill(files.exe);

  // 人の押下は、押してから離すまでに 100 ms 前後かかる。その間に検査の応答が届いてエラーの文が消えても、ボタンが動かないことを
  // 確かめるため、Playwright の click（約 2.5 ms で離す）ではなく、押す・待つ・離すに分ける
  // mouse は画面の外の座標を押せないので、ボタンが窓の下にはみ出していれば、測る前に画面に入れる
  const register = a.getByRole("button", { name: "登録", exact: true });
  await register.scrollIntoViewIfNeeded();
  const box = await register.boundingBox();
  if (!box) throw new Error("「登録」のボタンが見えません");
  await a.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await a.mouse.down();
  await a.waitForTimeout(150);
  await a.mouse.up();
  await expect(a.getByRole("heading", { name: title })).toBeVisible();
});
