import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  // シナリオは GUI を 2 つずつ起動し、同じ R2 のバケットを使うので、並べて走らせない
  workers: 1,
  fullyParallel: false,
  // 全体の上限は、呼び出しごとの上限（fixtures.ts の CLI 120 秒・リモート 60 秒・起動 30 秒と、画面の待ち 10 秒）の合計より長く
  // 取る。全体が先に時間切れになると、画面が閉じて、どの待ちで止まったかとスクリーンショットが残らないため。今の合計は
  // startup-check が最も長く、CLI 11 回（準備の 4 回を含む）・起動 3 回分の待ち・リモートの待ち 3 回で約 27 分になる。
  // ふだんは 1 件 10 秒ほどで終わるので、長く取っても、止まったときにしか効かない
  timeout: 30 * 60_000,
  // 画面の待ちを全体の上限より先に時間切れにして、画面が開いたまま落ちるようにする。リモートを待つ呼び出しは、
  // シナリオで timeout を明示する（docs/adr/2026-12-06_04-32_e2e-failure-diagnostics.md）
  use: { actionTimeout: 10_000 },
  expect: { timeout: 10_000 },
  // 落ちたシナリオを再試行すると、同じ不具合が通ったように見えることがあるので、再試行しない
  retries: 0,
  reporter: [["list"]],
  outputDir: "./test-results",
});
