import { rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect, openGame, remoteTimeout, test } from "../fixtures";

test("確認ダイアログ/この PC とリモートのカードが並び、判定どおりの側に「おすすめ」が付く", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E おすすめのカード", saves: { "slot1.sav": "セーブ" } });
  // 両方のカードを選べるよう、一度上げてから local を変え、判定をアップロードにする
  await pcA.cli("push", "--game", game.id);
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "上げた後に遊んだセーブ");

  const a = await pcA.launch();
  await openGame(a, game.title);
  // 起動時の確認を待たずに押す。確認を待つ間も「同期…」からフォーカスが外れず、閉じた後に戻せることまで確かめる
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: `${game.title} のセーブ` })).toBeVisible({ timeout: remoteTimeout });
  await expect(dialog).toContainText("この PC のほうが新しい");

  const local = dialog.getByRole("button", { name: "この PC" });
  const remote = dialog.getByRole("button", { name: "リモート" });
  await expect(local).toContainText("おすすめ");
  await expect(local).toContainText("追加 0・変更 1・削除 0");
  await expect(remote).toContainText("上書き");
  await expect(remote).toContainText("e2e-A");
  await expect(local).toBeEnabled();
  await expect(remote).toBeEnabled();
  await expect(local).toBeFocused();

  // やめるで閉じると、開いた「同期…」にフォーカスが戻る
  await dialog.getByRole("button", { name: "やめる" }).click();
  await expect(dialog).toBeHidden();
  await expect(a.getByRole("button", { name: "同期…" })).toBeFocused();
});

test("確認ダイアログ/最小の大きさの窓でも、「やめる」がスクロールせずに見える", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 狭い窓のダイアログ", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  // main.go の最小の大きさ（720×520）は窓の枠を含むので、枠を引いた表示の領域で確かめる
  await a.setViewportSize({ width: 707, height: 484 });
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await expect(dialog.getByRole("button", { name: "この PC" })).toBeEnabled({ timeout: remoteTimeout });
  await expect(dialog.getByRole("button", { name: "やめる" })).toBeInViewport({ ratio: 1 });
});

test("確認ダイアログ/カードを選ぶと、確かめの段階に変わるファイルの一覧が、削除・変更・追加の順に出る", async ({ pcA, games }) => {
  const game = await games.add(pcA, {
    title: "E2E 変わるファイルの一覧",
    saves: { "b-deleted.sav": "消す", "c-modified.sav": "変える前", "d-kept.sav": "変えない" },
  });
  await pcA.cli("push", "--game", game.id);
  const saveDir = games.saveDir(pcA, game);
  // 並びが名前の順と違うことで、変わり方の順にまとめていることを確かめる
  await rm(path.join(saveDir, "b-deleted.sav"));
  await writeFile(path.join(saveDir, "c-modified.sav"), "変えた後");
  await writeFile(path.join(saveDir, "a-added.sav"), "足した");

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "この PC" }).click({ timeout: remoteTimeout });

  await expect(dialog).toContainText(
    "この PC のセーブをリモートへアップロードします。リモートのセーブは置き換わります。よろしいですか？",
  );
  await expect(dialog.getByRole("list", { name: "変わるファイル" }).getByRole("listitem")).toHaveText([
    "削除b-deleted.sav",
    "変更c-modified.sav",
    "追加a-added.sav",
  ]);
  // おすすめの側を選んだので、承認にフォーカスが当たる
  await expect(dialog.getByRole("button", { name: "アップロード", exact: true })).toBeFocused();
});

test("確認ダイアログ/確かめの段階の「戻る」で、カードを選ぶ段階に戻る", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 確かめの段階から戻る", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "上げた後に遊んだセーブ");

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "リモート" }).click({ timeout: remoteTimeout });
  await expect(dialog).toContainText(
    "リモートのセーブをダウンロードします。この PC のセーブは置き換わります。よろしいですか？",
  );
  // 上書きの側を選んだので、Enter の押し直しで始まらないよう、戻るにフォーカスが当たる
  const back = dialog.getByRole("button", { name: "戻る" });
  await expect(back).toBeFocused();

  await back.click();
  await expect(dialog.getByRole("button", { name: "この PC" })).toBeVisible();
  // 戻ったら、選んでいたカードにフォーカスを戻す
  await expect(dialog.getByRole("button", { name: "リモート" })).toBeFocused();
});

test("確認ダイアログ/カードの操作は「アップロード」「ダウンロード」で、上書きの側に ⚠「上書き」が付く", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E カードの操作の名前", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  await writeFile(path.join(games.saveDir(pcA, game), "slot1.sav"), "上げた後に遊んだセーブ");

  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  const local = dialog.getByRole("button", { name: "この PC" });
  const remote = dialog.getByRole("button", { name: "リモート" });
  await expect(local.locator(".action")).toHaveText("アップロード", { timeout: remoteTimeout });
  await expect(remote.locator(".action")).toHaveText("ダウンロード");
  await expect(local.locator(".tag")).toHaveText("おすすめ");
  await expect(remote.locator(".tag")).toHaveText("上書き");
  await expect(remote.locator(".tag svg")).toBeVisible();
  await expect(local.locator(".tag svg")).toHaveCount(0);
});

test("確認ダイアログ/確かめの段階で閉じて「同期…」で開き直すと、カードの段階から開く", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 確かめの段階で閉じる", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  const sync = a.getByRole("button", { name: "同期…" });
  await sync.click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "この PC" }).click({ timeout: remoteTimeout });
  await expect(dialog.getByRole("button", { name: "アップロード", exact: true })).toBeVisible();

  await a.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await sync.click();
  await expect(dialog.getByRole("button", { name: "この PC" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "アップロード", exact: true })).toBeHidden();
});

test("確認ダイアログ/転送先にセーブがないときは、確かめの段階で「置き換わります」と出さない", async ({ pcA, games }) => {
  // 上げていないので、リモートにセーブがない
  const game = await games.add(pcA, { title: "E2E 転送先にセーブがない", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "この PC" }).click({ timeout: remoteTimeout });
  await expect(dialog).toContainText("この PC のセーブをリモートへアップロードします。よろしいですか？");
  await expect(dialog).not.toContainText("置き換わります");
});

test("確認ダイアログ/最小の大きさの窓でも、確かめの段階の一覧が長いときに、ボタンがスクロールせずに見える", async ({
  pcA,
  games,
}) => {
  const saves = Object.fromEntries(Array.from({ length: 40 }, (_, i) => [`slot${String(i).padStart(2, "0")}.sav`, "セーブ"]));
  const game = await games.add(pcA, { title: "E2E 長い一覧", saves });
  const a = await pcA.launch();
  await a.setViewportSize({ width: 707, height: 484 });
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  await dialog.getByRole("button", { name: "この PC" }).click({ timeout: remoteTimeout });
  await expect(dialog.getByRole("listitem")).toHaveCount(40);
  const back = dialog.getByRole("button", { name: "戻る" });
  const approve = dialog.getByRole("button", { name: "アップロード", exact: true });
  // 承認の autofocus で中身の全体が末尾までスクロールしても見えてしまうので、一覧を先頭と末尾まで動かしても、
  // ボタンが動かずに見え続けることで、中身だけがスクロールしていることを確かめる
  const scroll = dialog.locator(".modal-scroll");
  expect(await scroll.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
  const before = await approve.boundingBox();
  for (const top of [0, 1e6]) {
    await scroll.evaluate((el, t) => (el.scrollTop = t), top);
    await expect(back).toBeInViewport({ ratio: 1 });
    await expect(approve).toBeInViewport({ ratio: 1 });
    expect(await approve.boundingBox()).toEqual(before);
  }
  await expect(dialog.getByRole("listitem").first()).not.toBeInViewport({ ratio: 1 });
});

test("確認ダイアログ/選べない側のカードは押せず、理由が出る", async ({ pcA, games }) => {
  // 上げていないので、リモートにセーブがない
  const game = await games.add(pcA, { title: "E2E 選べないカード", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");

  const remote = dialog.getByRole("button", { name: "リモート" });
  await expect(remote).toBeDisabled({ timeout: remoteTimeout });
  await expect(remote).toContainText("リモートにセーブがないので選べません");
  await expect(dialog.getByRole("button", { name: "この PC" })).toBeEnabled();
});

test("確認ダイアログ/Esc と戻るボタンで閉じ、外側のクリックでは閉じない", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E ダイアログを閉じる", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  const sync = a.getByRole("button", { name: "同期…" });
  const dialog = a.getByRole("dialog");
  const heading = a.getByRole("heading", { name: game.title, exact: true });

  await sync.click();
  await expect(dialog).toBeVisible({ timeout: remoteTimeout });
  await a.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  // 2 回目からは、最後の確認の結果から開く
  await sync.click();
  await expect(dialog).toBeVisible();
  await a.mouse.click(5, 5);
  await expect(dialog).toBeVisible();

  await a.keyboard.press("Alt+ArrowLeft");
  await expect(dialog).toBeHidden();
  // 戻るボタンはダイアログを閉じるだけで、詳細から移らない
  await expect(heading).toBeVisible();

  await sync.click();
  await expect(dialog).toBeVisible();
  // Playwright の mouse はマウスの戻るボタンを押せないので、App が受け取るイベントを直接送る
  await a.evaluate(() => window.dispatchEvent(new MouseEvent("mouseup", { button: 3 })));
  await expect(dialog).toBeHidden();
  await expect(heading).toBeVisible();
});

test("確認ダイアログ/開いている間は、Tab で裏の画面へフォーカスが移らない", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E ダイアログの Tab", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  await expect(a.getByRole("dialog")).toBeVisible({ timeout: remoteTimeout });

  // ダイアログの中の操作は多くても 3 つ（2 つのカードとやめる）なので、一周より多く押す
  // Chromium は、最後の操作の次の Tab で、フォーカスを文書の外（activeElement は body）に出し、次の Tab で先頭に戻す。
  // 裏の画面は inert なので、ダイアログの外の要素にフォーカスが当たらないことを確かめる
  let inside = 0;
  for (let i = 0; i < 8; i++) {
    await a.keyboard.press("Tab");
    const where = await a.evaluate(() => {
      const el = document.activeElement;
      if (el === null || el === document.body) return "none";
      return el.closest("dialog") ? "dialog" : "behind";
    });
    expect(where, `${i + 1} 回目の Tab`).not.toBe("behind");
    if (where === "dialog") inside++;
  }
  expect(inside).toBeGreaterThan(0);
});
