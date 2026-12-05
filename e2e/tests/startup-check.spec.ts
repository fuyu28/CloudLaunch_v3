import { expect, test } from "../fixtures";

test("起動時の確認/B で変えたタイトルと画像が、A の起動時の確認で届く", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E 起動時の確認", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await games.importTo(pcB, game);
  await pcB.cli("pull", "--game", game.id);

  // push はセーブに変更がなくても、メタ情報を同期する
  await games.rename(pcB, game, "E2E 起動時の確認（B で変更）");
  await games.setImage(pcB, game);
  await pcB.cli("push", "--game", game.id);

  const a = await pcA.launch();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card).toBeVisible();
  await expect(card.locator("img.thumb")).toHaveAttribute("src", /.+/);
  await expect.poll(() => pcA.log()).toContain("checked all games");
});
