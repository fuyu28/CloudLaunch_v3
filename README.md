# CloudLaunch v3

PC ゲームのセーブデータを、複数の PC 間で Cloudflare R2 経由で持ち運ぶ Windows 向けのデスクトップアプリ。

- ユーザーが明示的に上書きを選ばない限り、どの PC のセーブも失われない
- 同期が途中で中断しても、ローカルのセーブフォルダとリモートは同期前か同期後のどちらかの状態に保たれる
- 両方の PC でセーブが変わっていたら、勝手にどちらかを選ばず、競合として止まる

保証する範囲と、保証しないことの詳細は [`docs/sync-spec.md`](docs/sync-spec.md) の 1 章にある。

## 状態

開発中。Go の同期コア、Wails v3 + Svelte の GUI、同期コアを動かして確かめるための CLI がある。

- GUI: ゲームの登録・編集、画像の設定、同期状態の確認、セーブの Push / Pull、リモートのゲームの取り込み、ゲームの起動と終了の待機
- 同期: セーブに加え、ゲーム情報・画像・プレイ履歴などのメタ情報を同期
- CLI: セーブの同期、ゲームとメタ情報の管理、ゲームの削除・再アップロード、プレイ履歴の追加、旧版の履歴の取り込みなど

ゲームの起動と終了の待機は実装済みだが、起動前後の自動同期とプレイ時間の自動記録はまだない。

## 起動する（Windows）

[mise](https://mise.jdx.dev/) を導入し、このリポジトリを clone したフォルダで、PowerShell から実行する。

```powershell
mise install
mise run run-gui
```

フロントの依存の導入とビルドを行い、`bin\cloudlaunch-gui.exe` を起動する。ビルドだけなら `mise run build-gui` を使う。

1. 設定画面で R2 のエンドポイント・バケット・アクセスキーと、この PC の名前（deviceName）を保存する。
2. ゲームを登録し、この PC のセーブフォルダと実行ファイルを指定する。
3. 同期状態を確認して、Push（アップロード）または Pull（ダウンロード）を選ぶ。競合時は、どちらを残すか確認してから上書きする。

別の PC でも同じ R2 の接続先と、その PC の名前を設定する。リモートのゲームを取り込む画面でゲームを選び、その PC のセーブフォルダと実行ファイルを指定する。取り込みだけではセーブを転送しないので、その後に状態を確認して Pull する。

CLI と GUI は同じ設定と DB を使う。DB は `$env:LOCALAPPDATA\CloudLaunch\cloudlaunch.db` に置く。アプリは R2 の接続情報を環境変数からは読まない。

## これまでの版

このリポジトリは 3 世代目にあたる。

| 世代 | リポジトリ | 技術 | 開発期間 |
|---|---|---|---|
| 1 | [fuyu28/CloudLaunch](https://github.com/fuyu28/CloudLaunch) | Electron（TypeScript） | 2025-06〜2025-08 |
| 2 | [fuyu28/CloudLaunch_Go](https://github.com/fuyu28/CloudLaunch_Go) | Go + Wails（TypeScript） | 2026-01〜2026-10 |
| 3 | このリポジトリ | Go + Wails | 2026-10〜 |

2 世代目からは、プレイ履歴だけを取り込める（[`docs/sync-spec.md`](docs/sync-spec.md) 9 章）。ゲーム一覧と、2 世代目のリモートのデータは引き継がない。

## CLI

### ビルド

```powershell
mise run build-cli
```

### 接続先の設定

GUI で設定していなければ、R2 の接続情報と PC の名前を端末から対話で入れる。

```powershell
.\bin\cloudlaunch-cli.exe config remote
.\bin\cloudlaunch-cli.exe config device-name
```

### 使い方

```powershell
# ゲームを登録する。表示された gameId を以降のコマンドに渡す
.\bin\cloudlaunch-cli.exe game add --title "ゲーム名" --save-dir "C:\Games\Example\save" --exe "C:\Games\Example\game.exe"
$gameId = "表示された gameId"

# ローカルとリモートを比べて、次に行う操作（変更なし / Push / Pull / 競合）を表示する
.\bin\cloudlaunch-cli.exe status --game $gameId

# セーブをアップロード / ダウンロードする。判定と違う向きに上書きするときは --overwrite を付ける
.\bin\cloudlaunch-cli.exe push --game $gameId
.\bin\cloudlaunch-cli.exe pull --game $gameId

# 中断した Pull を復旧する
.\bin\cloudlaunch-cli.exe recover
```

`--save-dir` と `--exe` には絶対パスを渡す。別の PC では `game remote` で ID を確認し、`game import` で登録してから Pull する。

```powershell
.\bin\cloudlaunch-cli.exe game remote
$gameId = "取り込む gameId"
.\bin\cloudlaunch-cli.exe game import --game $gameId --save-dir "C:\Games\Example\save" --exe "C:\Games\Example\game.exe"
.\bin\cloudlaunch-cli.exe status --game $gameId
.\bin\cloudlaunch-cli.exe pull --game $gameId
```

CLI の `--data-dir` でデータの置き場所を変えられる。コマンド一覧は、引数なしで起動すると表示される。

旧版のプレイ履歴は `legacy import` でエクスポート JSON から取り込み、`legacy link` で登録済みのゲームに紐付ける。

```powershell
.\bin\cloudlaunch-cli.exe legacy import "C:\Backup\cloudlaunch-export.json"
.\bin\cloudlaunch-cli.exe legacy link --game $gameId --legacy-game "旧版の gameId"
```

## 開発

開発の進め方・構成・テスト・ブランチとコミットのルールは [`AGENTS.md`](AGENTS.md) にまとめてある。

- [`docs/sync-spec.md`](docs/sync-spec.md): 同期の振る舞いの仕様。振る舞いの唯一の正
- [`docs/adr/`](docs/adr/): 技術と構造の決定とその理由

clone したら次を実行する。

```powershell
mise install
lefthook install
```

検証は mise のタスクを使う。`check` はフォーマットの確認、Windows / Linux 向けのリント、Go のテスト（`-race`）、フロントの型検査とビルドをまとめて行う。

```powershell
mise run check
# Go のテストだけ、または対象を絞って実行する場合
mise run test
mise run test -- ./internal/syncore -run TestPush
```

objstore の契約テストは、Docker を起動した状態で `mise run test-contract` を使う。versitygw を立てて実行する。本物の R2 に対して実行するときは、テスト専用バケットの接続情報を用意する。1Password CLI（`op`）にサインインして `mise run generate-env` を実行すると、`.env.op` の参照からテスト用の `.env` を作れる。設定後は `mise run test -- ./internal/objstore/...` で実行する。

GUI の見た目を直すときは `mise run run-gui-dev` を使う。GUI の実機シナリオは Windows で `mise run test-e2e` を実行する。専用の R2 バケットなどの準備と実行手順は [`e2e/AGENTS.md`](e2e/AGENTS.md) を参照する。
