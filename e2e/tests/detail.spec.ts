import { expect, makeGameFiles, openGame, remoteTimeout, test, type PC } from "../fixtures";

// addLocalGame は、登録を PC の DB にだけ書き、リモートに何も上げない。後片付けでリモートから消すものがないので、Games を通さない
async function addLocalGame(pc: PC, title: string): Promise<void> {
  const files = await makeGameFiles(pc, "detail", {});
  await pc.cli("game", "add", "--title", title, "--save-dir", files.saveDir, "--exe", files.exe);
}

test("詳細/「⋯」メニューから編集の画面を開ける", async ({ pcA }) => {
  const title = "E2E メニューから編集";
  await addLocalGame(pcA, title);
  const a = await pcA.launch();
  await openGame(a, title);

  await a.getByRole("button", { name: "その他の操作" }).click();
  await a.getByRole("button", { name: "編集", exact: true }).click();
  const dialog = a.getByRole("dialog", { name: "ゲームを編集" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("textbox", { name: "タイトル" })).toHaveValue(title);
});

test("詳細/最小の大きさの窓でも、ヘッダーの「⋯」メニューの項目が窓の中に出る", async ({ pcA }) => {
  const title = "E2E 狭い窓のメニュー";
  await addLocalGame(pcA, title);
  const a = await pcA.launch();
  // メニューはヘッダーの右端の「⋯」に右端を揃えて出すので、窓の右にはみ出しうる。main.go の最小の大きさ（720×520）は
  // 窓の枠を含むので、枠（既定の窓で測ると幅 13px・高さ 36px）を引いた表示の領域で確かめる
  await a.setViewportSize({ width: 707, height: 484 });
  await openGame(a, title);

  await a.getByRole("button", { name: "その他の操作" }).click();
  await expect(a.getByRole("button", { name: "編集", exact: true })).toBeInViewport({ ratio: 1 });
  await expect(a.getByRole("button", { name: "バックアップ" })).toBeInViewport({ ratio: 1 });
});

test("詳細/「⋯」メニューは Esc と外側のクリックで閉じる", async ({ pcA }) => {
  const title = "E2E メニューを閉じる";
  await addLocalGame(pcA, title);
  const a = await pcA.launch();
  await openGame(a, title);
  const more = a.getByRole("button", { name: "その他の操作" });
  const edit = a.getByRole("button", { name: "編集", exact: true });

  await more.click();
  await expect(edit).toBeVisible();
  await a.keyboard.press("Escape");
  await expect(edit).toBeHidden();

  await more.click();
  await expect(edit).toBeVisible();
  await a.getByRole("heading", { name: title }).click();
  await expect(edit).toBeHidden();
  // 外側のクリックで閉じただけで、編集の画面には移らない
  await expect(a.getByRole("heading", { name: title })).toBeVisible();
});

test("詳細/起動時の確認の結果から、「同期…」でダイアログが開く", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 起動時の結果から同期", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  const card = a.locator("button.card", { hasText: game.title });
  await expect(card.locator(".badge")).toHaveText("アップロード", { timeout: remoteTimeout });
  // 起動時の確認の後に上げ、今の状態を最新にする。ダイアログが確認し直さずに開けば、起動時の結果（アップロード）のまま出る
  await pcA.cli("push", "--game", game.id);

  await openGame(a, game.title);
  await a.getByRole("button", { name: "同期…" }).click();
  const local = a.getByRole("dialog").getByRole("button", { name: "この PC" });
  await expect(local).toContainText("おすすめ");
});

test("詳細/判定が最新でも、「同期…」から逆向きの上書きを選べる", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 最新から上書き", saves: { "slot1.sav": "セーブ" } });
  await pcA.cli("push", "--game", game.id);
  const a = await pcA.launch();
  await openGame(a, game.title);
  await expect(a.locator("main .badge")).toHaveText("最新", { timeout: remoteTimeout });

  await a.getByRole("button", { name: "同期…" }).click();
  const dialog = a.getByRole("dialog");
  const remote = dialog.getByRole("button", { name: "リモート" });
  await expect(dialog.getByRole("button", { name: "この PC" })).toContainText("上書き");
  await expect(remote).toContainText("上書き");
  // おすすめがないので、Enter の押し直しで上書きが始まらないよう、開いた直後はやめるにフォーカスが当たる
  await expect(dialog.getByRole("button", { name: "やめる" })).toBeFocused();
  await remote.click();
  await expect(dialog).toContainText("この PC とリモートは同じ内容なので、転送しません。何も置き換わりません。");
  await dialog.getByRole("button", { name: "ダウンロード", exact: true }).click();
  // local と remote が同じなので、上書きでも転送しない（仕様書 7-O5）
  await expect(a.getByText("local と remote が同じなので、転送しませんでした")).toBeVisible({ timeout: remoteTimeout });
  // 選んで閉じたときも、転送の間に「同期…」からフォーカスが外れず、閉じた後に戻る
  await expect(a.getByRole("button", { name: "同期…" })).toBeFocused();
});

test("詳細/↻ で確かめ直すと、判定が新しくなる", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 確かめ直す", saves: { "slot1.sav": "セーブ" } });
  const a = await pcA.launch();
  await openGame(a, game.title);
  const badge = a.locator("main .badge");
  await expect(badge).toHaveText("アップロード", { timeout: remoteTimeout });
  await pcA.cli("push", "--game", game.id);

  await a.getByRole("button", { name: "確かめ直す" }).click();
  await expect(badge).toHaveText("最新", { timeout: remoteTimeout });
  await expect(a.getByRole("dialog")).toBeHidden();
});
