import { expect, remoteTimeout, test } from "../fixtures";

// シークレットは空のまま保存する。空なら保存してある資格情報を読むだけで、書き直さない。資格情報は置き場所によらず
// PC で 1 件なので、書き直すとふだんの資格情報を変えてしまう
test("設定/存在しないバケットを保存すると、バケットがないと出て、正しいバケットに戻すと接続できたと出る", async ({ pcA, remote }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定", exact: true }).click();
  const bucket = a.getByLabel("バケット", { exact: true });
  const save = a.getByRole("button", { name: "接続情報を保存" });

  const missing = "cloudlaunch-e2e-no-such-bucket";
  await bucket.fill(missing);
  await save.click();
  // 使えるバケットを限ったキーでは、R2 はないバケットにも権限がないと返すので、どちらの案内でもバケット名が出ることを確かめる
  await expect(a.getByText(new RegExp(`R2 に接続できません: .*バケット名?「${missing}」`))).toBeVisible({ timeout: remoteTimeout });

  await bucket.fill(remote.bucket);
  await save.click();
  await expect(a.getByText("保存しました。R2 に接続できました")).toBeVisible({ timeout: remoteTimeout });
  await expect(a.getByText(/R2 に接続できません/)).toBeHidden();
});

test("設定/この PC の名前を保存すると、保存ボタンのそばに結果が出る", async ({ pcA }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定" }).click();
  const name = a.getByRole("textbox", { name: "名前", exact: true });
  await expect(name).toHaveValue("e2e-A");
  await name.fill("e2e-A-改名");
  await a.getByRole("button", { name: "名前を保存" }).click();

  const section = a.locator("section", { hasText: "この PC の名前" });
  await expect(section.locator(".actions")).toContainText("保存しました");
  expect(await pcA.cli("config", "show")).toContain("deviceName: e2e-A-改名");
});

test("設定/最小の窓で、ヘッダーの戻るが見えたまま、各節の保存ボタンまでスクロールで届く", async ({ pcA }) => {
  const a = await pcA.launch();
  // main.go の最小の大きさ（720×520）は窓の枠を含むので、枠を引いた表示の領域で確かめる
  await a.setViewportSize({ width: 707, height: 484 });
  await a.getByRole("button", { name: "設定" }).click();
  const back = a.getByRole("button", { name: "戻る" });
  const remoteSave = a.getByRole("button", { name: "接続情報を保存" });
  const deviceSave = a.getByRole("button", { name: "名前を保存" });
  // 読み込む前は「読み込み中…」だけで、スクロールできない
  await expect(a.getByRole("textbox", { name: "名前", exact: true })).toHaveValue("e2e-A");
  // 試しの押下は、要素を窓に入れ、ほかの要素（固定のヘッダー）に覆われていないことまで確かめる
  await remoteSave.click({ trial: true });
  await expect(back).toBeInViewport({ ratio: 1 });
  // scrollIntoViewIfNeeded は要素の端を窓の端にぴったり合わせ、小数の位置で一部が切れるので、いちばん下までホイールで
  // スクロールして、ページの下の余白まで届くことを確かめる
  await a.mouse.move(350, 300);
  await a.mouse.wheel(0, 10_000);
  await expect(deviceSave).toBeInViewport({ ratio: 1 });
  await deviceSave.click({ trial: true });
  await expect(back).toBeInViewport({ ratio: 1 });
});

test("設定/ログのセクションに、gui.log のパスとログのフォルダを開くボタンが出る", async ({ pcA }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定", exact: true }).click();

  const logs = a.getByRole("region", { name: "ログ" });
  await expect(logs).toContainText(pcA.logPath());
  // 押すとエクスプローラーの窓が開き、シナリオから閉じられないので、押さずに出ていることだけを確かめる
  await expect(logs.getByRole("button", { name: "ログのフォルダを開く" })).toBeEnabled();
});
