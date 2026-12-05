import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test } from "../fixtures";

test("一番細い道/A で上げたゲームを B で取り込み、ダウンロードできる", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E 一番細い道", saves: { "slot1.sav": "A で遊んだセーブ" } });

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "確認", exact: true }).click();
  const dialogA = a.getByRole("dialog");
  await expect(dialogA).toContainText("アップロードしますか？", { timeout: remoteTimeout });
  await dialogA.getByRole("button", { name: "アップロード", exact: true }).click();
  await expect(a.getByText("アップロードしました")).toBeVisible({ timeout: remoteTimeout });

  const files = await games.prepareImport(pcB, game);
  const b = await pcB.launch();
  await b.getByRole("button", { name: "ゲームを登録" }).click();
  await b.getByRole("button", { name: "リモートにあるゲームを取り込む" }).click();
  await b.getByRole("checkbox", { name: game.title }).check({ timeout: remoteTimeout });
  await b.getByRole("button", { name: "選んだ 1 件を取り込む" }).click();
  await b.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  const exe = b.getByRole("textbox", { name: "実行ファイル" });
  await exe.fill(files.exe);
  // 欄にいたまま押すと、1 回目の押下が失われる（#201）。直ったらこの Tab を外す
  await exe.press("Tab");
  await b.getByRole("button", { name: "取り込む", exact: true }).click();
  await b.getByRole("button", { name: "ホームへ" }).click({ timeout: remoteTimeout });

  await openGame(b, game.title);
  await b.getByRole("button", { name: "確認", exact: true }).click();
  const dialogB = b.getByRole("dialog");
  await expect(dialogB).toContainText("ダウンロードしますか？", { timeout: remoteTimeout });
  await dialogB.getByRole("button", { name: "ダウンロード", exact: true }).click();
  await expect(b.getByText("ダウンロードしました")).toBeVisible({ timeout: remoteTimeout });

  expect(await readFile(path.join(files.saveDir, "slot1.sav"), "utf8")).toBe("A で遊んだセーブ");
  expect(await pcB.cli("status", "--game", game.id)).toContain("判定: 変更なし");
});
