import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  // シナリオは GUI を 2 つずつ起動し、同じ R2 のバケットを使うので、並べて走らせない
  workers: 1,
  fullyParallel: false,
  // 転送と全ゲームの確認が R2 との往復を待つので、Playwright の既定の 30 秒では足りない
  timeout: 180_000,
  // 画面の待ちを全体の上限より先に時間切れにして、画面が開いたまま落ちるようにする。リモートを待つ呼び出しは、
  // シナリオで timeout を明示する（docs/adr/2026-12-06_04-32_e2e-failure-diagnostics.md）
  use: { actionTimeout: 10_000 },
  expect: { timeout: 10_000 },
  // 落ちたシナリオを再試行すると、同じ不具合が通ったように見えることがあるので、再試行しない
  retries: 0,
  reporter: [["list"]],
  outputDir: "./test-results",
});
