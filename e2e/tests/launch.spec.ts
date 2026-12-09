import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test, waitChecked, type DummyGame, type Games, type PC } from "../fixtures";

// ダミーのゲームは 8 秒動いて終わる。終了は 5 秒ごとの確認で 2 回続けて実行中でないと見つかる（仕様書 8-P3・8-P4）ので、
// 起動から 15〜20 秒ほどで帯から消える。リモートを待つ上限（60 秒）で待つ
const runSeconds = 8;

// pullable は、B で上げたセーブを、セーブのない A に取り込む。A の判定は Pull になる（仕様書 4-D3）
async function pullable(pcA: PC, pcB: PC, games: Games, title: string): Promise<DummyGame> {
  const game = await games.add(pcB, { title, saves: { "slot1.sav": "B のセーブ" } });
  await pcB.cli("push", "--game", game.id);
  await games.importTo(pcA, game);
  await games.setRunSeconds(pcA, game, runSeconds);
  return game;
}

test("起動/プレイ中の帯を出し、終了後にアップロードの確認を出す", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 起動して終了", saves: { "slot1.sav": "セーブ" } });
  // 起動前の判定を変更なしにし、確認を出さずに起動させる
  await pcA.cli("push", "--game", game.id);
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  const launch = a.getByRole("button", { name: "起動", exact: true });
  await launch.click();

  const row = a.locator("footer.transfers").getByText(game.title);
  await expect(row).toBeVisible({ timeout: remoteTimeout });
  await expect(a.locator("footer.transfers")).toContainText("プレイ中");
  await expect(a.locator("main .badge")).toHaveText("プレイ中");
  // 同期を確かめてから起動したので、警告を添えない
  await expect(a.locator("footer.transfers .warning")).toHaveCount(0);
  // プレイ中は、そのゲームの起動と同期の操作を押せない
  await expect(launch).toHaveAttribute("aria-disabled", "true");
  await expect(a.getByRole("button", { name: "同期…" })).toHaveAttribute("aria-disabled", "true");
  await expect(a.getByRole("button", { name: "確かめ直す" })).toHaveAttribute("aria-disabled", "true");
  // 遊んでセーブが変わった
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "遊んだ後のセーブ");

  // ホームのカードにもプレイ中と出し、画像の上の「起動」を出さない
  await a.getByRole("button", { name: "戻る" }).click();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card.locator(".badge")).toHaveText("プレイ中");
  await expect(a.getByRole("button", { name: `${game.title} を起動` })).toHaveCount(0);

  // 終了を見つけたら帯から消し、判定が Push なので、アップロードの確かめの段階から確認ダイアログを開く
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
  const dialog = a.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: `${game.title} のセーブ` })).toBeVisible({ timeout: remoteTimeout });
  await expect(dialog).toContainText("この PC のセーブをリモートへアップロードします。");
  await expect(dialog.getByRole("button", { name: "やめる" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "同期せずに起動" })).toHaveCount(0);
  expect(await pcA.log()).toContain("game exited");

  await dialog.getByRole("button", { name: "アップロード", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(card.locator(".badge")).toHaveText("最新", { timeout: remoteTimeout });
  await expect(a.getByRole("button", { name: `${game.title} を起動` })).toHaveCount(1);
});

test("起動/ホームのカードの画像を押すと起動できる", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E カードから起動", saves: {} });
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);

  const card = a.locator("button.card", { hasText: game.title });
  const launch = a.getByRole("button", { name: `${game.title} を起動` });
  // 当たり判定が画像の全体に重なっていることを、画像と同じ範囲かで確かめる
  const [art, hit] = await Promise.all([card.locator(".art").boundingBox(), launch.boundingBox()]);
  expect(hit).not.toBeNull();
  expect(art).not.toBeNull();
  expect(Math.abs(hit!.width - art!.width)).toBeLessThan(2);
  expect(Math.abs(hit!.height - art!.height)).toBeLessThan(2);
  // 載せる前も透明なだけで、Playwright は見えているとみなすので、不透明になったかで確かめる
  await launch.hover({ position: { x: 8, y: 8 } });
  await expect(launch.locator(".launch-icon")).toHaveCSS("opacity", "1");
  // 中央の再生のアイコンではなく、画像の隅を押しても起動する
  await launch.click({ position: { x: 8, y: 8 } });

  await expect(card.locator(".badge")).toHaveText("プレイ中", { timeout: remoteTimeout });
  await expect(a.locator("footer.transfers")).toContainText(game.title);
  // 起動しても詳細へは移らない
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();
  // 後片付けで消す前に、終了を待つ
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
});

test("起動/起動前にダウンロードの確認を出し、同期してから起動する", async ({ pcA, pcB, games }) => {
  const game = await pullable(pcA, pcB, games, "E2E 起動前にダウンロード");
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  await a.getByRole("button", { name: "起動", exact: true }).click();
  // 判定が Pull なので、ダウンロードの確かめの段階から開き、起動はまだしない
  const dialog = a.getByRole("dialog");
  await expect(dialog).toContainText("リモートのセーブをダウンロードします。", { timeout: remoteTimeout });
  await expect(dialog.getByRole("button", { name: "やめる" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "同期せずに起動" })).toBeVisible();
  const approve = dialog.getByRole("button", { name: "ダウンロードして起動" });
  await expect(approve).toBeFocused();
  await expect(a.locator("footer.transfers")).toHaveCount(0);

  await approve.click();
  await expect(a.locator("footer.transfers")).toContainText("プレイ中", { timeout: remoteTimeout });
  await expect(a.locator("footer.transfers .warning")).toHaveCount(0);
  // ダウンロードしたセーブで起動した
  expect(await readFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "utf8")).toBe("B のセーブ");
  // 後片付けで消す前に、終了を待つ。セーブは変えていないので、終了後に確認ダイアログを出さない
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
  await expect(a.locator("main .badge")).toHaveText("最新", { timeout: remoteTimeout });
  await expect(dialog).toHaveCount(0);
});

test("起動/起動前のダウンロードの確認で、同期せずに起動すると帯に警告を出す", async ({ pcA, pcB, games }) => {
  const game = await pullable(pcA, pcB, games, "E2E 同期せずに起動");
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  await a.getByRole("button", { name: "起動", exact: true }).click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "同期せずに起動" }).click({ timeout: remoteTimeout });

  await expect(dialog).toHaveCount(0);
  const band = a.locator("footer.transfers");
  await expect(band).toContainText("プレイ中", { timeout: remoteTimeout });
  await expect(band.locator(".warning")).toHaveText("同期せずに起動しました。終了後は競合になります");
  // ダウンロードしていない
  expect(await readFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "utf8").catch(() => "")).toBe("");
  await expect(band).toHaveCount(0, { timeout: remoteTimeout });
});
