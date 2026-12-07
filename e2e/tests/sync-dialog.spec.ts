import { writeFile } from "node:fs/promises";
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
