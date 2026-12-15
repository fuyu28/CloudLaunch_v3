import { readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test, waitChecked, type DummyGame, type Games, type PC } from "../fixtures";

// ダミーのゲームは 8 秒動いて終わる。終了は、e2e のビルドでは 1 秒ごとの確認で 2 回続けて実行中でないと見つかる
// （仕様書 8-P3・8-P4）ので、起動から 10 秒ほどで帯から消える。リモートを待つ上限（60 秒）で待つ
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

// e2e のビルドでは、調べる間隔が 1 秒、記録する最短の時間が 3 秒なので、8 秒動くダミーのゲームは 60 秒以上遊んだものとして
// 記録される（docs/adr/2026-12-09_15-43_gui-play-time.md）
test("起動/60 秒以上遊ぶとプレイ履歴を記録し、詳細の合計に出す", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E プレイ時間", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);
  const played = a.locator("main .played");
  await expect(played).toHaveText("まだ遊んでいません");

  await a.getByRole("button", { name: "起動", exact: true }).click();
  // 帯の経過時間は分の単位で、1 分に届くまでは「1分未満」と出す
  await expect(a.locator("footer.transfers")).toContainText("プレイ中 1分未満", { timeout: remoteTimeout });

  // 記録した後に終了後の確認をし、詳細を読み込み直して合計を出す。1 分未満の合計は秒で出す
  await expect(a.locator("footer.transfers")).toHaveCount(0, { timeout: remoteTimeout });
  await expect(played).toHaveText(/^総プレイ時間 \d+秒　最終プレイ \d{4}-\d{2}-\d{2} \d{2}:\d{2}$/, { timeout: remoteTimeout });
  expect(await pcA.log()).toContain("play session recorded");
  const summary = await played.textContent();

  // 終了後の確認のメタ情報の同期で上げたプレイ履歴を、もう 1 台の PC が取り込んで同じ合計を出す
  await games.importTo(pcB, game);
  const b = await pcB.launch();
  await waitChecked(b, game.title);
  await openGame(b, game.title);
  await expect(b.locator("main .played")).toHaveText(summary!, { timeout: remoteTimeout });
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

test("起動/競合のときは、起動前の確認をカードの段階から出し、確かめの段階は「〜して起動」にする", async ({ pcA, pcB, games }) => {
  const game = await games.add(pcA, { title: "E2E 起動前に競合", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await games.importTo(pcB, game);
  await pcB.cli("pull", "--game", game.id);
  await writeFile(path.join(games.saveDir(pcB, game), "slot1.sav"), "B で遊んだセーブ");
  await pcB.cli("push", "--game", game.id);
  // A でも変え、競合にする（仕様書 4-D10）
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "A で遊んだセーブ");
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  await a.getByRole("button", { name: "起動", exact: true }).click();
  const dialog = a.getByRole("dialog");
  const local = dialog.getByRole("button", { name: "この PC" });
  await expect(local).toBeVisible({ timeout: remoteTimeout });
  await expect(dialog.getByRole("button", { name: "同期せずに起動" })).toBeVisible();
  await local.click();
  await expect(dialog.getByRole("button", { name: "アップロードして起動" })).toBeVisible();
  // 確かめの段階でも、同期せずに起動できる
  await dialog.getByRole("button", { name: "同期せずに起動" }).click();

  const band = a.locator("footer.transfers");
  await expect(band.locator(".warning")).toHaveText("同期せずに起動しました。終了後も競合のままです", { timeout: remoteTimeout });
  // 終了後の判定は競合なので、確認ダイアログを出さず、判定だけを出す
  await expect(band).toHaveCount(0, { timeout: remoteTimeout });
  await expect(a.locator("main .badge")).toHaveText("競合", { timeout: remoteTimeout });
  await expect(dialog).toHaveCount(0);
});

test("起動/実行ファイルが見つからなければ、起動前の確認をせず、「実行ファイルを直す」を出す", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 実行ファイルがない", saves: { "slot1.sav": "セーブ" } });
  await rm(games.exe(pcA, game));
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  await a.getByRole("button", { name: "起動", exact: true }).click();
  await expect(a.locator("main")).toContainText("登録した実行ファイルが見つかりません");
  await expect(a.getByRole("button", { name: "実行ファイルを直す" })).toBeVisible();
  await expect(a.getByRole("dialog")).toHaveCount(0);
  await expect(a.locator("footer.transfers")).toHaveCount(0);
});

test("起動/終了後のアップロードの確認は、開いているモーダルを閉じてから出す", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 終了後の確認を待たせる", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);
  await a.getByRole("button", { name: "起動", exact: true }).click();
  await expect(a.locator("footer.transfers")).toContainText("プレイ中", { timeout: remoteTimeout });
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "遊んだ後のセーブ");

  await a.getByRole("button", { name: "その他の操作" }).click();
  await a.getByRole("button", { name: "編集", exact: true }).click();
  const edit = a.getByRole("dialog", { name: "ゲームを編集" });
  await expect(edit).toBeVisible();
  // 終了後の確認が終わっても、編集を開いている間は出さず、判定だけを出す
  await expect(a.locator("main .badge")).toHaveText("アップロード", { timeout: remoteTimeout });
  await expect(a.getByRole("dialog")).toHaveCount(1);

  await a.keyboard.press("Escape");
  await expect(edit).toHaveCount(0);
  const dialog = a.getByRole("dialog", { name: `${game.title} のセーブ` });
  await expect(dialog).toContainText("この PC のセーブをリモートへアップロードします。");
  // やめると見送りになり、判定は残る
  await dialog.getByRole("button", { name: "やめる" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(a.locator("main .badge")).toHaveText("アップロード");
});

test("起動/起動前のダウンロードをキャンセルすると、起動しない", async ({ pcA, pcB, games }) => {
  // キャンセルが間に合うよう、中身の違う 3 MB のファイルを 16 個持たせて、転送に時間をかける
  const saves = Object.fromEntries(
    Array.from({ length: 16 }, (_, i) => [`slot${i}.sav`, String(i).padStart(3, "0").repeat(1_000_000)]),
  );
  const game = await games.add(pcB, { title: "E2E 起動前のダウンロードをやめる", saves });
  await pcB.cli("push", "--game", game.id);
  await games.importTo(pcA, game);
  await games.setRunSeconds(pcA, game, runSeconds);
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openGame(a, game.title);

  await a.getByRole("button", { name: "起動", exact: true }).click();
  await a.getByRole("dialog").getByRole("button", { name: "ダウンロードして起動" }).click({ timeout: remoteTimeout });
  const band = a.locator("footer.transfers");
  await expect(band).toContainText(/\d+ \/ 16 ファイル/, { timeout: remoteTimeout });
  await band.getByRole("button", { name: "キャンセル" }).click();

  await expect(a.locator("main")).toContainText("同期できなかったので、起動しませんでした", { timeout: remoteTimeout });
  await expect(a.locator("main .badge")).toHaveText("中断");
  await expect(band).toHaveCount(0);
  expect(await pcA.log()).not.toContain("game launched");
});
