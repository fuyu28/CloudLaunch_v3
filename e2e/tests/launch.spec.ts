import { expect, openGame, remoteTimeout, test, waitChecked } from "../fixtures";

// ダミーのゲームは 8 秒動いて終わる。終了は 5 秒ごとの確認で 2 回続けて実行中でないと見つかる（仕様書 8-P3・8-P4）ので、
// 起動から 15〜20 秒ほどで帯から消える。リモートを待つ上限（60 秒）で待つ
const runSeconds = 8;

test("起動/プレイ中の帯を出し、終了後に帯から消す", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 起動して終了", saves: { "slot1.sav": "セーブ" } });
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  const launch = a.getByRole("button", { name: "起動", exact: true });
  await launch.click();

  const row = a.locator("footer.transfers").getByText(game.title);
  await expect(row).toBeVisible();
  await expect(a.locator("footer.transfers")).toContainText("プレイ中");
  await expect(a.locator("main .badge")).toHaveText("プレイ中");
  // プレイ中は、そのゲームの起動と同期の操作を押せない
  await expect(launch).toHaveAttribute("aria-disabled", "true");
  await expect(a.getByRole("button", { name: "同期…" })).toHaveAttribute("aria-disabled", "true");
  await expect(a.getByRole("button", { name: "確かめ直す" })).toHaveAttribute("aria-disabled", "true");

  // ホームのカードにもプレイ中と出し、画像の上の「起動」を出さない
  await a.getByRole("button", { name: "戻る" }).click();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card.locator(".badge")).toHaveText("プレイ中");
  await expect(a.getByRole("button", { name: `${game.title} を起動` })).toHaveCount(0);

  // 終了を見つけたら、帯を出さず、カードの「プレイ中」と「起動」を戻す
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
  await expect(card.locator(".badge")).not.toHaveText("プレイ中");
  await expect(a.getByRole("button", { name: `${game.title} を起動` })).toHaveCount(1);
  expect(await pcA.log()).toContain("game exited");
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

  await expect(card.locator(".badge")).toHaveText("プレイ中");
  await expect(a.locator("footer.transfers")).toContainText(game.title);
  // 起動しても詳細へは移らない
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();
  // 後片付けで消す前に、終了を待つ
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
});
