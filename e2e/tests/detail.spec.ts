import { expect, makeGameFiles, openGame, test, type PC } from "../fixtures";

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
  await expect(a.getByRole("heading", { name: "ゲームを編集" })).toBeVisible();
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
