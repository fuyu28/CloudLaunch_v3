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

test("設定/ログのセクションに、gui.log のパスとログのフォルダを開くボタンが出る", async ({ pcA }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定", exact: true }).click();

  const logs = a.getByRole("region", { name: "ログ" });
  await expect(logs).toContainText(pcA.logPath());
  // 押すとエクスプローラーの窓が開き、シナリオから閉じられないので、押さずに出ていることだけを確かめる
  await expect(logs.getByRole("button", { name: "ログのフォルダを開く" })).toBeEnabled();
});
