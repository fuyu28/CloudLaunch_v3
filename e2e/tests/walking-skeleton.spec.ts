import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test } from "../fixtures";

test("一番細い道/A で上げたゲームを B で取り込み、ダウンロードできる", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E 一番細い道", saves: { "slot1.sav": "A で遊んだセーブ" } });

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const localA = a.getByRole("dialog").getByRole("button", { name: "この PC" });
  await expect(localA).toContainText("おすすめ", { timeout: remoteTimeout });
  await localA.click();
  await a.getByRole("dialog").getByRole("button", { name: "アップロード", exact: true }).click();
  await expect(a.getByText("アップロードしました")).toBeVisible({ timeout: remoteTimeout });

  const files = await games.prepareImport(pcB, game);
  const b = await pcB.launch();
  await b.getByRole("button", { name: "ゲームを登録" }).click();
  await b.getByRole("button", { name: "リモートにあるゲームを取り込む" }).click();
  await b.getByRole("checkbox", { name: game.title }).check({ timeout: remoteTimeout });
  await b.getByRole("button", { name: "選んだ 1 件を取り込む" }).click();
  await b.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  await b.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
  await b.getByRole("button", { name: "取り込む", exact: true }).click();
  // 全部取り込めて旧版の履歴の提案もなければ、結果を出さずにモーダルが閉じる
  await expect(b.getByRole("dialog")).toBeHidden({ timeout: remoteTimeout });

  await openGame(b, game.title);
  await b.getByRole("button", { name: "同期…" }).click();
  const remoteB = b.getByRole("dialog").getByRole("button", { name: "リモート" });
  await expect(remoteB).toContainText("おすすめ", { timeout: remoteTimeout });
  await remoteB.click();
  await b.getByRole("dialog").getByRole("button", { name: "ダウンロード", exact: true }).click();
  await expect(b.getByText("ダウンロードしました")).toBeVisible({ timeout: remoteTimeout });

  expect(await readFile(path.join(files.saveDir, "slot1.sav"), "utf8")).toBe("A で遊んだセーブ");
  expect(await pcB.cli("status", "--game", game.id)).toContain("判定: 変更なし");
});
