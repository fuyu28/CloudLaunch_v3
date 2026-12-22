import path from "node:path";
import type { Page } from "@playwright/test";
import { expect, importLegacyExport, makeGameFiles, openGame, remoteTimeout, test, waitChecked, type PC } from "../fixtures";

function registerDialog(page: Page) {
  return page.getByRole("dialog", { name: "ゲームを登録" });
}

async function openRegister(page: Page) {
  await page.getByRole("button", { name: "ゲームを登録" }).click();
  await expect(registerDialog(page)).toBeVisible();
}

async function fillForm(page: Page, pc: PC, key: string, title: string, saves: Record<string, string> = {}) {
  const files = await makeGameFiles(pc, key, saves);
  const dialog = registerDialog(page);
  await dialog.getByRole("textbox", { name: "タイトル" }).fill(title);
  await dialog.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  await dialog.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
}

test("登録の画面/実行ファイルの欄にいたまま「登録」を押すと、1 回目で登録できてモーダルが閉じる", async ({ pcA, games }) => {
  const title = "E2E 欄にいたまま登録";
  const files = await makeGameFiles(pcA, "stay", {});
  const a = await pcA.launch();
  await openRegister(a);
  const dialog = registerDialog(a);
  const titleBox = dialog.getByRole("textbox", { name: "タイトル" });
  await titleBox.fill(title);
  // 実行ファイルの欄が空のときの検査の応答（実行ファイルに「入れてください」を持つ）が届いてから押す。直す前は、押して欄から
  // 離れた瞬間にこの応答の文が出てボタンがずれ、押下が失われていた（#201）。応答が届いたことは、セーブフォルダのエラーが
  // 消えることで確かめる
  const saveFolder = dialog.getByRole("textbox", { name: "セーブフォルダ" });
  await saveFolder.fill(path.join(files.saveDir, "missing"));
  await titleBox.focus();
  await expect(dialog.getByText("フォルダが見つかりません")).toBeVisible();
  await saveFolder.fill(files.saveDir);
  await dialog.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
  await expect(dialog.getByText("フォルダが見つかりません")).toBeHidden();

  await dialog.getByRole("button", { name: "登録", exact: true }).click();
  await expect(dialog).toBeHidden();
  await waitChecked(a, title);
});

test("登録の画面/エラーの出ている実行ファイルの欄を直し、欄にいたまま人の速さで「登録」を押すと、1 回目で登録できてモーダルが閉じる", async ({
  pcA,
  games,
}) => {
  const title = "E2E 直してすぐ登録";
  const files = await makeGameFiles(pcA, "fix", {});
  const a = await pcA.launch();
  await openRegister(a);
  const dialog = registerDialog(a);
  await dialog.getByRole("textbox", { name: "タイトル" }).fill(title);
  await dialog.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  const exe = dialog.getByRole("textbox", { name: "実行ファイル" });
  await exe.fill(path.join(path.dirname(files.exe), "Missing.exe"));
  await exe.press("Tab");
  await expect(dialog.getByText("実行ファイルが見つかりません")).toBeVisible();
  await exe.fill(files.exe);

  // 人の押下は、押してから離すまでに 100 ms 前後かかる。その間に検査の応答が届いてエラーの文が消えても、ボタンが動かないことを
  // 確かめるため、Playwright の click（約 2.5 ms で離す）ではなく、押す・待つ・離すに分ける
  // mouse は画面の外の座標を押せないので、ボタンが窓の下にはみ出していれば、測る前に画面に入れる
  const register = dialog.getByRole("button", { name: "登録", exact: true });
  await register.scrollIntoViewIfNeeded();
  const box = await register.boundingBox();
  if (!box) throw new Error("「登録」のボタンが見えません");
  await a.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await a.mouse.down();
  await a.waitForTimeout(150);
  await a.mouse.up();
  await expect(dialog).toBeHidden();
  await waitChecked(a, title);
});

test("登録/登録するとモーダルが閉じてホームに戻り、足したカードに判定のバッジが出る", async ({ pcA, games }) => {
  const title = "E2E 登録してホームへ";
  const a = await pcA.launch();
  await openRegister(a);
  await fillForm(a, pcA, "home", title, { "slot1.sav": "セーブ" });
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();

  await expect(registerDialog(a)).toBeHidden();
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();
  const card = a.locator("button.card", { hasText: title });
  // 登録の直後にそのゲームだけを確かめ、ダイアログは開かない
  await expect(card.locator(".badge")).toHaveText("アップロード", { timeout: remoteTimeout });
  await expect(a.getByRole("dialog")).toBeHidden();
});

test("登録/最小の大きさの窓でも、「やめる」「登録」がスクロールせずに見える", async ({ pcA }) => {
  const a = await pcA.launch();
  // main.go の最小の大きさ（720×520）は窓の枠を含むので、枠を引いた表示の領域で確かめる
  await a.setViewportSize({ width: 707, height: 484 });
  await openRegister(a);
  await expect(registerDialog(a).getByRole("button", { name: "やめる" })).toBeInViewport({ ratio: 1 });
  await expect(registerDialog(a).getByRole("button", { name: "登録", exact: true })).toBeInViewport({ ratio: 1 });
});

test("登録/Esc で閉じて開き直すと、入力が残っている", async ({ pcA }) => {
  const a = await pcA.launch();
  await openRegister(a);
  await registerDialog(a).getByRole("textbox", { name: "タイトル" }).fill("E2E 下書き");
  await a.keyboard.press("Escape");
  await expect(registerDialog(a)).toBeHidden();

  await openRegister(a);
  await expect(registerDialog(a).getByRole("textbox", { name: "タイトル" })).toHaveValue("E2E 下書き");
});

test("登録/「やめる」で閉じると、次に開いたときに入力が空になっている", async ({ pcA }) => {
  const a = await pcA.launch();
  await openRegister(a);
  await registerDialog(a).getByRole("textbox", { name: "タイトル" }).fill("E2E やめる");
  await registerDialog(a).getByRole("button", { name: "やめる" }).click();
  await expect(registerDialog(a)).toBeHidden();

  await openRegister(a);
  await expect(registerDialog(a).getByRole("textbox", { name: "タイトル" })).toHaveValue("");
});

test("登録/旧版の履歴を選ぶ段階で閉じると、取り込まずにホームに戻る", async ({ pcA, games }) => {
  const title = "E2E 旧版の履歴を閉じる";
  await importLegacyExport(pcA, title);
  const a = await pcA.launch();
  await openRegister(a);
  await fillForm(a, pcA, "legacy", title);
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();
  const proposal = registerDialog(a).getByText("旧版のプレイ履歴に、タイトルが一致するゲームがあります");
  await expect(proposal).toBeVisible();

  await a.keyboard.press("Escape");
  await expect(registerDialog(a)).toBeHidden();
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();

  // 取り込んでいなければ、旧版の履歴は未紐付けのまま残り、同じタイトルで登録するとまた提案される。同じタイトルのゲームは
  // 登録できない（仕様書 8-R1）ので、登録したゲームの名前を変えてから登録し直す
  await openGame(a, title);
  await a.getByRole("button", { name: "その他の操作" }).click();
  await a.getByRole("button", { name: "編集", exact: true }).click();
  const editDialog = a.getByRole("dialog", { name: "ゲームを編集" });
  await editDialog.getByRole("textbox", { name: "タイトル" }).fill(`${title} 1 つ目`);
  await editDialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(editDialog).toBeHidden();
  await a.getByRole("button", { name: "戻る" }).click();
  await openRegister(a);
  await fillForm(a, pcA, "legacy-again", title);
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();
  await expect(proposal).toBeVisible();
  await a.keyboard.press("Escape");
  await expect(registerDialog(a)).toBeHidden();

  await waitChecked(a, title, 2);
});

test("登録/最小の大きさの窓でも、旧版の履歴の候補が多いときに「取り込まない」「取り込む」がスクロールせずに見える", async ({
  pcA,
  games,
}) => {
  const title = "E2E 旧版の候補が多い";
  await importLegacyExport(pcA, title, 8);
  const a = await pcA.launch();
  await a.setViewportSize({ width: 707, height: 484 });
  await openRegister(a);
  await fillForm(a, pcA, "many-legacy", title);
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();
  await expect(registerDialog(a).getByText("取り込むゲームを選ぶか")).toBeVisible();
  await expect(registerDialog(a).getByRole("button", { name: "取り込まない" })).toBeInViewport({ ratio: 1 });
  await expect(registerDialog(a).getByRole("button", { name: "取り込む", exact: true })).toBeInViewport({ ratio: 1 });
  await a.keyboard.press("Escape");
  await waitChecked(a, title);
});

test("登録/同じタイトルのゲームは登録できず、欄にエラーを出す", async ({ pcA, games }) => {
  const game = await games.add(pcA, { title: "E2E 同じタイトル", saves: {} });
  const a = await pcA.launch();
  await waitChecked(a, game.title);
  await openRegister(a);
  // 前後の空白は除いて比べる（仕様書 8-R1）
  await fillForm(a, pcA, "same-title", ` ${game.title} `);
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();

  await expect(registerDialog(a).getByText("同じタイトルのゲームがすでに登録されています")).toBeVisible({ timeout: remoteTimeout });
  await expect(registerDialog(a).getByRole("textbox", { name: "タイトル" })).toBeVisible();
  await expect(a.locator("button.card", { hasText: game.title })).toHaveCount(1);
});

test("登録/リモートに同じタイトルの未取り込みのゲームがあれば、新しく登録するか確かめる", async ({ pcA, pcB, games }) => {
  const remote = await games.add(pcB, { title: "E2E リモートと同じタイトル", saves: { "slot1.sav": "B のセーブ" } });
  await pcB.cli("push", "--game", remote.id);
  const a = await pcA.launch();
  await openRegister(a);
  await fillForm(a, pcA, "remote-same-title", remote.title);
  const dialog = registerDialog(a);
  await dialog.getByRole("button", { name: "登録", exact: true }).click();

  const confirm = dialog.getByText(`リモートに、この PC にまだ取り込んでいない「${remote.title}」があります`);
  await expect(confirm).toBeVisible({ timeout: remoteTimeout });
  // 「戻る」では登録せず、入力の欄に戻る
  await dialog.getByRole("button", { name: "戻る" }).click();
  await expect(dialog.getByRole("textbox", { name: "タイトル" })).toHaveValue(remote.title);
  await expect(a.locator("button.card", { hasText: remote.title })).toHaveCount(0);

  await dialog.getByRole("button", { name: "登録", exact: true }).click();
  await expect(confirm).toBeVisible({ timeout: remoteTimeout });
  await dialog.getByRole("button", { name: "新しく登録する" }).click();
  await expect(dialog).toBeHidden();
  await waitChecked(a, remote.title);
});
