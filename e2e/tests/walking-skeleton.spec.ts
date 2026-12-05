import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, test } from "../fixtures";

test("一番細い道/A で上げたゲームを B で取り込み、ダウンロードできる", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E 一番細い道", saves: { "slot1.sav": "A で遊んだセーブ" } });

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "確認", exact: true }).click();
  const dialogA = a.getByRole("dialog");
  await expect(dialogA).toContainText("アップロードしますか？");
  await dialogA.getByRole("button", { name: "アップロード", exact: true }).click();
  await expect(a.getByText("アップロードしました")).toBeVisible();

  // GUI での取り込み（#145）が入るまでは、CLI で取り込む
  await games.importTo(pcB, game);
  const b = await pcB.launch();
  await openGame(b, game.title);
  await b.getByRole("button", { name: "確認", exact: true }).click();
  const dialogB = b.getByRole("dialog");
  await expect(dialogB).toContainText("ダウンロードしますか？");
  await dialogB.getByRole("button", { name: "ダウンロード", exact: true }).click();
  await expect(b.getByText("ダウンロードしました")).toBeVisible();

  expect(await readFile(path.join(games.saveDir(pcB, game), "slot1.sav"), "utf8")).toBe("A で遊んだセーブ");
  expect(await pcB.cli("status", "--game", game.id)).toContain("判定: 変更なし");
});
