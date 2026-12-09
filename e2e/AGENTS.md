# GUI のシナリオと実機の確かめ

`e2e/` を触るとき、GUI を変えた PR のテスト計画を作るときに読む。シナリオの方針とケース名の決まりは、ルートの `AGENTS.md` の「テスト」にあり、ここには走らせ方と、PR を出す前の確かめ方を置く。

## 走らせ方

- GUI のシナリオは `mise run test-e2e` で、e2e のビルド（`bin/e2e/`）から走らせる。`mise run test-e2e -- tests/startup-check.spec.ts` のように、引数は Playwright Test に渡る。R2 にシナリオ専用のバケットを作り、`.env` に `CLOUDLAUNCH_E2E_ENDPOINT`・`CLOUDLAUNCH_E2E_BUCKET` を書いておく。アクセスキーは、`config remote` で保存してあるものを使う。ランナーは bun ではなく node で動く（bun では Playwright の CDP の接続が動かない）
- シナリオの後片付けは、e2e のビルドの CLI の `e2e purge --game` で、作ったゲームをゲームの tombstone まで消す。後片付けに失敗して残ったゲームは、`mise run clean-e2e-bucket` で e2e のバケットの `games/` ごと消す。同時に走っているシナリオのゲームも消すので、ほかの worktree を含めて、シナリオが走っていないときだけ走らせる（`docs/adr/2026-12-08_02-02_e2e-bucket-purge.md`）

## GUI を変えた PR

- GUI を変えた PR は、出す前に、テスト計画の実機の項目を `e2e/` のシナリオとして足すか直し、`mise run test-e2e` で走らせて、結果をテスト計画に書く。ダミーのゲーム・2 台目の置き場所・後片付けは、シナリオの fixture が用意する。シナリオは画面を文字で判定し、同じ確認を次の PR でも繰り返せるので、computer use で 1 操作ずつ画面を読むより、時間もトークンも少なく済むため
  - シナリオのコミットを実装の前と後のどちらに積むかは、ルートの `AGENTS.md` の「開発の進め方」の GUI のシナリオの項に従う
  - 走らせる範囲: ふだんは、変えた画面のシナリオと、足したり直したりしたシナリオのファイルだけを、`mise run test-e2e -- tests/<ファイル>.spec.ts` で走らせる。`e2e/fixtures.ts`、画面をまたいで使う部品（`App.svelte`・`Modal.svelte`・`PageHeader.svelte` など）、GUI の Go のサービスとバインディングを変えたときと、マイルストーンを閉じる前は、引数なしで全体を走らせる。全体は 1 回 3 分ほどかかる。共通の部分を変えない限り、変えていない画面のシナリオの結果は変わらないため
  - シナリオで詰まったとき: 同じ症状で 2 回落ちたら、コードやシナリオを変える前に、落ちたときの出力に添付のパスが出るスクリーンショット（`*.png`）とアクセシビリティのツリー（`*-aria.yml`）を読み、画面が実際にどうなっていたかを報告に書く。画面を見ずにロケータや待ち時間を変えると、原因と関係のない変更が積み重なるため
  - シナリオの作業をワーカーに頼むときは、このファイルを読むよう伝える
  - 理由: `docs/adr/2026-12-06_04-32_e2e-failure-diagnostics.md`

## 直す前のコードで落ちることを確かめる

- 直す前のコードで落ちることを確かめるときは、作業中の worktree で `git checkout`・`git stash` をしない。シナリオのコミットと直すコミットを分け、確かめたい版（シナリオだけのコミットなど）にブランチを作って（`git branch <確かめ用のブランチ> <コミット>`）、`mise run wt <確かめ用のブランチ>` で別の worktree を作り、そこで `mise run test-e2e` を走らせる。`wt` は既にあるブランチならその版で worktree を作り、`.env` などの `.worktreeinclude` のファイルも写す。確かめたら `git worktree remove <パス>` と `git branch -D <確かめ用のブランチ>` で消す。作業中の worktree で入れ替えると index も書き換わり、作業中の変更を失いやすいため

## シナリオで扱えない項目

- シナリオで扱えない項目（OS のファイルを選ぶダイアログ、見た目の崩れ）だけは、Orca の computer use で確かめる。自分では操作せず、Orca のワーカーとして動く Codex に頼む（`orca orchestration worker-start --agent codex`）。起動のときの注意は、`.agents/skills/before-pr/SKILL.md` の「Codex を起動するときの注意」に従う。頼むときは、確かめる操作と期待する結果、コードの編集・git の操作・push をしないことを伝える。結果は PR の「テスト計画」に書く。ふだんの置き場所と本番のバケットに触れないよう、シナリオと同じ環境で確かめてもらう
  - `mise run build-gui` でビルドした exe を、環境変数 `LOCALAPPDATA` を一時フォルダに向けて起動する。その置き場所には、`cloudlaunch-cli config remote --endpoint … --bucket … --data-dir …` で `.env` の `CLOUDLAUNCH_E2E_*` のバケットを入れておく
  - 実際のゲームのセーブを使わず、一時フォルダにダミーのゲーム（セーブとダミーの exe）を作って確かめる
  - 終わったら、起動した GUI を閉じ、e2e のビルドの CLI（`mise run build-cli-e2e`）の `e2e purge --game <gameId> --confirm-bucket <e2e のバケット> --data-dir …` でダミーのゲームを tombstone までリモートから消して、一時フォルダを消す
