import { expect, test } from "../fixtures";

test("設定/deviceName を保存すると、保存ボタンのそばに結果が出る", async ({ pcA }) => {
  const a = await pcA.launch();
  await a.getByRole("button", { name: "設定" }).click();
  const name = a.getByRole("textbox", { name: "deviceName" });
  await expect(name).toHaveValue("e2e-A");
  await name.fill("e2e-A-改名");
  await a.getByRole("button", { name: "deviceName を保存" }).click();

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
  const deviceSave = a.getByRole("button", { name: "deviceName を保存" });
  // scrollIntoViewIfNeeded は要素の端を窓の端にぴったり合わせ、小数の位置で一部が切れるので、ホイールでスクロールする。
  // 接続情報の保存は、最初の節の下にあり、最小の窓でははみ出す
  await a.mouse.move(350, 300);
  await a.mouse.wheel(0, 200);
  await expect(remoteSave).toBeInViewport({ ratio: 1 });
  await expect(back).toBeInViewport({ ratio: 1 });
  await a.mouse.wheel(0, 10_000);
  await expect(deviceSave).toBeInViewport({ ratio: 1 });
  await expect(back).toBeInViewport({ ratio: 1 });
});
