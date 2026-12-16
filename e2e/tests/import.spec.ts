import path from "node:path";
import type { Page } from "@playwright/test";
import {
  expect,
  importLegacyExport,
  makeGameFiles,
  openGame,
  remoteTimeout,
  test,
  waitChecked,
  type DummyGame,
  type Games,
  type PC,
} from "../fixtures";

function registerDialog(page: Page) {
  return page.getByRole("dialog", { name: "ゲームを登録" });
}

function importDialog(page: Page) {
  return page.getByRole("dialog", { name: "リモートのゲームを取り込む" });
}

async function openImport(page: Page) {
  await page.getByRole("button", { name: "ゲームを登録" }).click();
  await registerDialog(page).getByRole("button", { name: "リモートにあるゲームを取り込む" }).click();
  await expect(importDialog(page)).toBeVisible();
}

// remoteGames は、取り込み元の PC にゲームを作って push し、リモートに置く
async function remoteGames(pc: PC, games: Games, titles: string[]): Promise<DummyGame[]> {
  const out: DummyGame[] = [];
  for (const title of titles) {
    const game = await games.add(pc, { title, saves: { "slot1.sav": `${title} のセーブ` } });
    await pc.cli("push", "--game", game.id);
    out.push(game);
  }
  return out;
}

// chooseGames は、一覧で選んで入力の段階に進む。一覧はリモートから読むので、出るまで長く待つ
async function chooseGames(page: Page, chosen: DummyGame[]) {
  const dialog = importDialog(page);
  for (const g of chosen) await dialog.getByRole("checkbox", { name: g.title }).check({ timeout: remoteTimeout });
  await dialog.getByRole("button", { name: `選んだ ${chosen.length} 件を取り込む` }).click();
}

function step(page: Page, n: number, total: number) {
  return importDialog(page).getByRole("heading", { name: new RegExp(`^${n} / ${total}`) });
}

async function fillPaths(page: Page, files: { saveDir: string; exe: string }) {
  const dialog = importDialog(page);
  await dialog.getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  await dialog.getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
}

test("取り込み/登録のモーダルから取り込みに切り替え、「新しく登録する」で戻っても、どちらの入力も残っている", async ({
  pcA,
  pcB,
  games,
}) => {
  const [game] = await remoteGames(pcB, games, ["E2E 切り替え"]);
  const a = await pcA.launch();
  await a.getByRole("button", { name: "ゲームを登録" }).click();
  await registerDialog(a).getByRole("textbox", { name: "タイトル" }).fill("E2E 登録の下書き");
  await registerDialog(a).getByRole("button", { name: "リモートにあるゲームを取り込む" }).click();
  await expect(registerDialog(a)).toBeHidden();
  await importDialog(a).getByRole("checkbox", { name: game.title }).check({ timeout: remoteTimeout });

  await importDialog(a).getByRole("button", { name: "新しく登録する" }).click();
  await expect(registerDialog(a).getByRole("textbox", { name: "タイトル" })).toHaveValue("E2E 登録の下書き");
  await registerDialog(a).getByRole("button", { name: "リモートにあるゲームを取り込む" }).click();
  await expect(importDialog(a).getByRole("checkbox", { name: game.title })).toBeChecked({ timeout: remoteTimeout });

  // 中身を差し替えても、モーダルを開いたボタンは外れないので、閉じたらそこへフォーカスを戻す
  await a.keyboard.press("Escape");
  await expect(importDialog(a)).toBeHidden();
  await expect(a.getByRole("button", { name: "ゲームを登録" })).toBeFocused();
});

test("取り込み/Esc で閉じて開き直すと、閉じた段階から続く", async ({ pcA, pcB, games }) => {
  const chosen = await remoteGames(pcB, games, ["E2E 続き 1", "E2E 続き 2"]);
  const files = await makeGameFiles(pcA, "resume", {});
  const a = await pcA.launch();
  await openImport(a);
  await chooseGames(a, chosen);
  await fillPaths(a, files);
  await importDialog(a).getByRole("button", { name: "次へ" }).click();
  await expect(step(a, 2, 2)).toContainText(chosen[1].title);
  await a.keyboard.press("Escape");
  await expect(importDialog(a)).toBeHidden();

  await openImport(a);
  await expect(step(a, 2, 2)).toContainText(chosen[1].title);
  await importDialog(a).getByRole("button", { name: "前へ" }).click();
  await expect(step(a, 1, 2)).toContainText(chosen[0].title);
  await expect(importDialog(a).getByRole("textbox", { name: "セーブフォルダ" })).toHaveValue(files.saveDir);
  await expect(importDialog(a).getByRole("textbox", { name: "実行ファイル" })).toHaveValue(files.exe);
});

test("取り込み/入力の段階は 1 ゲームずつ「n / N」で進み、最後のゲームで「取り込む」になる", async ({ pcA, pcB, games }) => {
  const chosen = await remoteGames(pcB, games, ["E2E 順に 1", "E2E 順に 2", "E2E 順に 3"]);
  const a = await pcA.launch();
  await openImport(a);
  await chooseGames(a, chosen);
  const dialog = importDialog(a);
  const next = dialog.getByRole("button", { name: "次へ" });
  const run = dialog.getByRole("button", { name: "取り込む", exact: true });

  await expect(step(a, 1, 3)).toContainText(chosen[0].title);
  await expect(dialog.getByRole("button", { name: "前へ" })).toBeDisabled();
  await expect(run).toBeHidden();
  // 入力の検査のエラーがあっても、次のゲームへ進める
  await dialog.getByRole("textbox", { name: "セーブフォルダ" }).fill("C:\\E2E\\missing");
  await next.click();
  await expect(step(a, 2, 3)).toContainText(chosen[1].title);
  await expect(dialog.getByRole("textbox", { name: "セーブフォルダ" })).toBeFocused();
  await expect(dialog.getByRole("textbox", { name: "セーブフォルダ" })).toHaveValue("");
  await next.click();
  await expect(step(a, 3, 3)).toContainText(chosen[2].title);
  await expect(next).toBeHidden();
  await expect(run).toBeVisible();
});

test("取り込み/エラーのあるゲームがあると取り込まず、そのゲームを開く", async ({ pcA, pcB, games }) => {
  const chosen = await remoteGames(pcB, games, ["E2E エラー 1", "E2E エラー 2"]);
  const files = await makeGameFiles(pcA, "error", {});
  const a = await pcA.launch();
  await openImport(a);
  await chooseGames(a, chosen);
  const dialog = importDialog(a);
  await fillPaths(a, { saveDir: path.join(files.saveDir, "missing"), exe: files.exe });
  await dialog.getByRole("button", { name: "次へ" }).click();
  await fillPaths(a, files);
  await dialog.getByRole("button", { name: "取り込む", exact: true }).click();

  await expect(step(a, 1, 2)).toContainText(chosen[0].title, { timeout: remoteTimeout });
  await expect(dialog.getByText("フォルダが見つかりません")).toBeVisible();
  await expect(a.locator("button.card", { hasText: "E2E エラー" })).toHaveCount(0);
});

test("取り込み/全部取り込めて提案がなければ、モーダルが閉じてホームのカードにバッジが出る", async ({ pcA, pcB, games }) => {
  const chosen = await remoteGames(pcB, games, ["E2E 全部 1", "E2E 全部 2"]);
  const a = await pcA.launch();
  await openImport(a);
  await chooseGames(a, chosen);
  const dialog = importDialog(a);
  for (const [i, g] of chosen.entries()) {
    await fillPaths(a, await games.prepareImport(pcA, g));
    if (i < chosen.length - 1) await dialog.getByRole("button", { name: "次へ" }).click();
  }
  await dialog.getByRole("button", { name: "取り込む", exact: true }).click();

  await expect(dialog).toBeHidden({ timeout: remoteTimeout });
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();
  // 取り込んだゲームだけを確かめ、ダイアログは開かない。セーブはリモートにだけあるので、ダウンロードになる
  for (const g of chosen) {
    await expect(a.locator("button.card", { hasText: g.title }).locator(".badge")).toHaveText("ダウンロード", {
      timeout: remoteTimeout,
    });
  }
  await expect(a.getByRole("dialog")).toBeHidden();
});

test("取り込み/旧版の履歴の提案があると結果の段階が出て、閉じると取り込まずにホームに戻る", async ({ pcA, pcB, games }) => {
  const title = "E2E 取り込みの旧版の履歴";
  const [game] = await remoteGames(pcB, games, [title]);
  await importLegacyExport(pcA, title);
  const a = await pcA.launch();
  await openImport(a);
  await chooseGames(a, [game]);
  await fillPaths(a, await games.prepareImport(pcA, game));
  await importDialog(a).getByRole("button", { name: "取り込む", exact: true }).click();

  const proposal = importDialog(a).getByText("旧版のプレイ履歴に、タイトルが一致するゲームがあります");
  await expect(proposal).toBeVisible({ timeout: remoteTimeout });
  await importDialog(a).getByRole("button", { name: "閉じる" }).click();
  await expect(importDialog(a)).toBeHidden();
  await expect(a.getByRole("heading", { name: "CloudLaunch", level: 1 })).toBeVisible();

  // 取り込んでいなければ、旧版の履歴は未紐付けのまま残り、同じタイトルで登録するとまた提案される。同じタイトルのゲームは
  // 登録できない（仕様書 8-R1）ので、取り込んだゲームの名前を変えてから登録する
  await openGame(a, title);
  await a.getByRole("button", { name: "その他の操作" }).click();
  await a.getByRole("button", { name: "編集", exact: true }).click();
  const editDialog = a.getByRole("dialog", { name: "ゲームを編集" });
  await editDialog.getByRole("textbox", { name: "タイトル" }).fill(`${title} 取り込んだもの`);
  await editDialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(editDialog).toBeHidden();
  await a.getByRole("button", { name: "戻る" }).click();
  const files = await makeGameFiles(pcA, "legacy-again", {});
  await a.getByRole("button", { name: "ゲームを登録" }).click();
  await registerDialog(a).getByRole("textbox", { name: "タイトル" }).fill(title);
  await registerDialog(a).getByRole("textbox", { name: "セーブフォルダ" }).fill(files.saveDir);
  await registerDialog(a).getByRole("textbox", { name: "実行ファイル" }).fill(files.exe);
  await registerDialog(a).getByRole("button", { name: "登録", exact: true }).click();
  await expect(registerDialog(a).getByText("旧版のプレイ履歴に、タイトルが一致するゲームがあります")).toBeVisible();
  await a.keyboard.press("Escape");
  await expect(registerDialog(a)).toBeHidden();

  await waitChecked(a, title, 2);
});
