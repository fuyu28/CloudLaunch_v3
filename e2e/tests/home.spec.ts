import { writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test } from "../fixtures";

test("ホーム/カードに画像・タイトル・ブランド・判定が出る", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E ホームのカード", brand: "E2E ブランド", saves: { "slot1.sav": "セーブ" } });
  await games.setImage(pcA, game);
  // 後片付けの game delete --remote がリモートのゲームを消せるよう、一度上げておく。上げた後にセーブを変え、判定を「変更なし」以外にする
  await pcA.cli("push", "--game", game.id);
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "上げた後に遊んだセーブ");

  const a = await pcA.launch();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card.locator("img.thumb")).toHaveAttribute("src", /.+/);
  await expect(card).toContainText("E2E ブランド");
  // 判定は起動時の全ゲームの確認で届く
  await expect(card.locator(".badge")).toHaveText("アップロード", { timeout: remoteTimeout });
});

test("ホーム/カードの判定がバッジで出て、詳しい説明は詳細にだけ出る", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 判定のバッジ", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card.locator(".badge")).toHaveText("アップロード", { timeout: remoteTimeout });
  await expect(card).not.toContainText("アップロードが必要です");

  await openGame(a, game.title);
  await expect(a.locator("main")).toContainText("アップロードが必要です");
});
