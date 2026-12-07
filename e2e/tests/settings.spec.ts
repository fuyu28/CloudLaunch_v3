import { expect, test } from "../fixtures";

test("設定/ログのセクションに、gui.log のパスとログのフォルダを開くボタンが出る", async ({ pcA }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定", exact: true }).click();

  const logs = a.getByRole("region", { name: "ログ" });
  await expect(logs).toContainText(pcA.logPath());
  // 押すとエクスプローラーの窓が開き、シナリオから閉じられないので、押さずに出ていることだけを確かめる
  await expect(logs.getByRole("button", { name: "ログのフォルダを開く" })).toBeEnabled();
});
