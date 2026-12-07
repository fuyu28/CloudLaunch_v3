# Repository Guidelines

CloudLaunch v3 は、PC ゲームのセーブデータを複数 PC 間で R2 経由で安全に持ち運ぶ Windows 向けデスクトップアプリ。
Go（同期コア + CLI）と Wails（UI）で作る。

## 設計と実装の分担

- 同期の振る舞いの唯一の正は `docs/sync-spec.md`
- 設計判断（データ構造・状態遷移・保証範囲）はオーナーが行う。AI は仕様にない判断を勝手に入れず、必要なら `docs/sync-spec.md` の「未決事項」に挙げて止まる
- 振る舞いを変えるときは、仕様書の変更 PR を先に通してから実装を変える
- PR はオーナーが全行読める量（目安: 数百行）に収める
- 技術や構造の決定とその理由は ADR に書く。書き方とルールは `docs/adr/README.md` に従う

## 開発の進め方

- 機能の追加・変更、バグの修正は、次の順で進める
  1. grilling で決めることを詰める
  2. ADR の初版と GitHub Issue を作る。Issue には ADR のファイル名、受け入れの条件（テストのケース名の一覧）、範囲外にすること、見込みの行数を書く
  3. オーナーの承認を得てから実装する。決定が変わったら ADR の更新履歴に追記する
  4. 作業が終わったら ADR の「結果 / 影響」を書き、ADR を含めた PR に `Closes #番号` を書く
- 設定・リンタ・CI・文書だけの変更では ADR と Issue を作らず、理由は PR の説明に書く
- 次に取りかかる Issue は、dev のチェックアウトで決める。決めたら、その Issue 用の Orca の worktree を dev から作り（`orca worktree create --name <名前> --base-branch dev --branch <作業ブランチ> --issue <番号> --no-parent`）、実装はその worktree で起動した Claude のワーカー（`orca orchestration worker-start --agent claude --worktree branch:<作業ブランチ> --spec-file <依頼文>`）に任せる。dev のチェックアウトでは実装しない。Issue を選ぶ・作る・閉じるといった Issue 管理の文脈を dev のチェックアウトに集め、実装の作業と混ぜないため
  - dev のセッションが行うのは、Issue の管理、ワーカーへの依頼と返事、Codex のレビューのワーカーの起動と指摘の取り次ぎ、オーナーへの承認やマージの確認だけにする。worktree のファイルを自分で編集したり、`cd` で worktree に入ってテストやビルドを走らせたりしない。dev のセッションが worktree を外から直接いじると、実装の文脈が dev のセッションに積もって肥大化し、別の worktree のファイルを取り違えるため
- Issue は GitHub の Milestones に入れる: `M1: walking skeleton`、`M2: 同期コア`（仕様書 4〜7 章）、`M3: メタ情報と旧版の取り込み`（8・9 章）、`M4: GUI`。`gh` の `--milestone` には、この名前をコロンまで含めてそのまま渡す
- M1 では、端から端まで一番細い道（`game add` → `status` → `push` → 別のフォルダで `pull`、判定は「base なし」の行だけ）を S3 互換のサーバー相手に通し、つなぎ目の問題を先に出す
- PR は仕様書の節ごとに、テストから CLI まで縦に通して切る。層ごと（DB だけ、コアだけ）には切らない
- PR の中は、テストのコミットと実装のコミットを分ける。オーナーはテストのコミットだけを読んで、何が検査されているかを確かめる
  - TDD で書くパッケージ（「テスト」の方針の対象）は、テストだけのコミット（失敗する状態）を先に積み、実装のコミットを後に積む。オーナーはテストのコミットで、仕様どおりのことが検査されているかを確かめる
    - テストがまだない関数や型を呼ぶときは、テストのコミットに、エラーを返すだけ（または型だけ）の空の実装を一緒に積む。pre-commit の golangci-lint はモジュール全体を型検査するので、コンパイルできないテストはコミットできないため。テストは実行で失敗する状態にしておく
  - GUI のシナリオ（`e2e/`）は、新しい機能や画面の変更では、実装の後に書いてよい。ただし実装とは別のコミットにする。シナリオはボタンの名前や画面の文言など、実装で決まるものに依存し、先に書くと推測で書いて後から直すことになるため。コミットを分ければ、順番が後でも、オーナーはシナリオのコミットだけを読んで何を検査しているかを確かめられる
  - GUI のバグの修正は、シナリオのコミットを先に積み、直す前の版で落ちることを確かめる（手順は「AI エージェントの作業」の、直す前のコードで落ちることを確かめる項）。直す前に落ちることが、修正の裏付けになるため
- 仕様書の検査できる項目（判定表の行、Push・Pull の手順、Push の中断、Pull の中止、復旧表の行、不正な manifest の条件、メタ情報の同期と旧版の取り込みの規則・手順（8・9 章））には、`{章}-{種類}{番号}`（例: `4-D7`）の ID を振ってある。テストのケース名に ID を入れ、テストのない ID を CI（`scripts/spec-ids.sh`、手元では `mise run report-spec-ids`）で一覧にする。一覧は CI を失敗させない
  - 仕様書の行を足したり消したりしても、既存の ID は振り直さない。消した行の ID は欠番にし、再利用しない。振り直すと、テスト名の ID が別の行を指すようになるため
- M2 が終わったら、バックアップを取ったうえで、実際のゲームのセーブで CLI を使い始める

## 作る順番

1. `docs/sync-spec.md`
2. 同期コア + CLI（`status` / `push` / `pull`）
3. GUI（Wails v3 + Svelte）
   - 同期の状態・判定・画面に出すデータの組み立ては Go に置き、Svelte は表示と、表示のための状態（ダイアログの開閉、入力中の値、進捗の表示など）だけを持つ
   - Go の型と API は `wails3 generate bindings` で生成した TS をそのまま使い、Go の型を TS で書き直す層や、Go の API を包む層を作らない
   - 理由: `docs/adr/2026-10-23_00-30_gui-frontend.md`・`docs/adr/2026-11-15_01-56_gui-svelte-wails3.md`
   - `cmd/cloudlaunch-gui/frontend/` のファイルを触る前に、`cmd/cloudlaunch-gui/frontend/AGENTS.md`（見た目・アイコン・モーダルの決まり）を読む

## 構成

```
cmd/cloudlaunch-cli/   CLI のエントリポイント。各パッケージを組み合わせる配線だけを書く
cmd/cloudlaunch-gui/   GUI のエントリポイント。Wails の配線と、画面に出すデータの組み立てを書く
  frontend/            Svelte のフロント。ビルド結果は //go:embed で取り込み、git には dist/.gitkeep と生成したバインディングだけを入れる
internal/syncore/      セーブ同期のコア（仕様書 2・4〜7 章）。ゲームの tombstone とゲームの削除（8 章）もここが持つ
internal/metasync/     メタ情報の同期（仕様書 8 章）
internal/gamesync/     1 ゲームのセーブとメタ情報の同期の手順（仕様書 8-M1〜8-M3）と、取り込み（8-N7）に渡すゲームの tombstone の読み手。syncore と metasync を組み合わせる
internal/legacy/       旧版からのプレイ履歴の取り込み（仕様書 9 章）
internal/settings/     R2 の接続情報と deviceName の読み書き（仕様書 3 章）。DB の設定と資格情報を、CLI と GUI で同じように読む。環境変数からは読まない
internal/store/        SQLite（goose の migration を含む）
internal/objstore/     S3 互換オブジェクトストアのクライアント
internal/platform/     OS 固有の処理（PC 全体の同期ロックに使うファイルロック、reparse point の検出、プロセス検出、資格情報の置き場所）
internal/uuidv7/       仕様書 2 章・8 章が参照する UUIDv7 の形の検証。syncore と metasync が共有する
e2e/                   GUI の実機のシナリオ（Playwright Test）。e2e のビルドの GUI と CLI を、一時フォルダの置き場所とシナリオ専用の R2 のバケットで動かす
```

- 理由: `docs/adr/2026-10-23_00-30_package-structure.md`・`docs/adr/2026-10-23_00-30_remote-object-store.md`・`docs/adr/2026-10-23_00-30_db-migration-goose.md`・`docs/adr/2026-11-04_15-21_sync-lock.md`（synclock を作らない）・`docs/adr/2026-11-16_23-47_game-sync-orchestration.md`（gamesync）・`docs/adr/2026-11-18_22-15_settings-connection.md`（settings）・`docs/adr/2026-12-07_20-59_uuidv7-package.md`（uuidv7）
- パッケージは責務で分ける。`services`・`domain`・`util` のような、何でも入る名前のパッケージは作らない
- syncore の中は、仕様書の章に合わせてファイルを分ける。独立して意味を持つ部分（最初の候補は manifest）が育ったら、サブパッケージに切り出す
- 依存の向き: syncore・metasync・legacy・settings が必要な操作だけのインターフェースを定義し、store・objstore・platform がそれを実装する。syncore と metasync は互いに import せず、gamesync で組み合わせる
- リモートは、キー指定で `io.Reader` を受け渡す汎用のオブジェクトストア（Get / Put / List / Delete と、まとめての削除の DeleteMany、直下の共通の接頭辞を返す ListPrefixes）として扱う。キーの形（仕様書 2 章）はコアが持つ。実装は、複数の goroutine から同時に呼んでも安全にする
- 並列実行は、呼び出す側のコアが `golang.org/x/sync/errgroup` の `SetLimit` で制御する。転送は 8 並列、ハッシュ計算は CPU の数まで。1 つが失敗したら残りをキャンセルし、再試行は SDK に任せる。進捗は直列化したコールバックで通知する
- syncore の公開 API は、`Status`（副作用なしで plan を返す）→ `Push` / `Pull` / `Adopt`（plan を受け取り、承認後に状況が変わっていればセンチネルエラーを返す）、起動時の `Recover` の形にする
- エラーは、呼び出し側が振る舞いを分ける必要のあるものだけをセンチネルエラーとして公開し、それ以外は `%w` で包んで返す。表示用の型（`ApiResult` など）はコアに置かず、Wails の境界で変換する
- SQLite には `database/sql` で生の SQL を書く
- ログは `log/slog` を使い、コアは `*slog.Logger` を受け取る。出力先は配線の側で決める
- OS 固有の処理は、同じパッケージの中でファイル名の接尾辞（`_windows.go` / `_linux.go`）で分ける。製品として保証するのは Windows で、Linux の実装は開発用の最小限にとどめる。macOS は扱わない
- CLI は標準の `flag` で書き、`status` / `push` / `pull` / `recover` と、`game add` / `game edit` / `game set-image` / `game remote` / `game import` / `game delete` / `game reupload`、`session add`、`legacy import` / `legacy link`、`config remote` / `config device-name` / `config show` を持つ。v1 の CLI は同期コアを動かして確かめるための道具で、ゲームの管理は GUI で行う
- GUI でもテストの要るロジック（ゲームの起動と終了の待機、プレイ時間の計測）は `cmd/cloudlaunch-gui/` に置かず、`internal/` のパッケージに置いて TDD で書く（理由: `docs/adr/2026-11-15_01-56_gui-svelte-wails3.md`）

## テスト

### 方針

- syncore・metasync・gamesync・legacy・settings・uuidv7 は TDD で書く。UI・Wails の配線・CLI の配線にはテストを書かない
- syncore・metasync・gamesync・legacy・settings・uuidv7 のテストは外部のテストパッケージ（`package syncore_test`）に置き、公開 API 経由で書く。golangci-lint の `testpackage` で検査する
- サブパッケージに切り出した部分は、それ自身の公開 API でテストしてよい
- テストはテーブル駆動で書き、`t.Run` のケース名を日本語にする
  - 仕様書の ID に当たるケースは「{ID} {項目}」にする（例: `4-D5 base なし・local あり・remote あり（local と異なる） → 競合`）。1 つのケースには、主に検査する ID を 1 つだけ書く
  - ID に当たらないケースは「仕様書の章/項目」にする（例: `2章/manifest ハッシュ/空 manifest は [] から計算する`）
- アサーションは標準の `testing` と `github.com/google/go-cmp` で書く
- カバレッジの数値目標は設けない。仕様書の行ごとにテストを書くことで網羅する

### テストの種類

- コアのテスト: リモートはメモリ上の偽物（失敗を仕込める）、SQLite とファイルシステムは本物（一時ファイル・一時ディレクトリ）、時刻・ID 採番・プロセス検出は差し替える
  - 判定表は 1 行 1 ケースで全行を書く
  - 中止（エラーで止まる）は、偽のリモートに失敗を仕込んで確かめる
  - 中断（プロセスの異常終了）は、中断した直後の状態（ジャーナルの行、stage・old のディレクトリなど）を直接作り、新しいコアで `Recover` と `Status` を呼んで確かめる。仕様書 5 章「中断したときに残るもの」と 6 章「起動時の復旧」の各行に 1 つずつ書く
  - 複数 PC のシナリオは、別々の DB とフォルダを持つ 2 つのコアに、同じ偽のリモートを共有させて書く
- 契約テスト: objstore と偽物（memstore）に同じテスト（objstoretest）を走らせる。本物の側は `compose.yaml` の versitygw に対して行い、CI の Ubuntu のジョブでも同じものを立てる。本物の R2 に対しては、ビルドタグ `r2` と環境変数があるときだけ手動で走らせる
- golden テスト: 既知の entries から計算した manifest ハッシュを固定値と比べる。計算方法が変わると全 PC で全ゲームが変化したと判定されるため
- fuzz テスト: manifest のパスの検証（仕様書 6 章）。CI では保存したコーパスだけを走らせ、ランダムな探索は手元で行う
- migration のテスト: 空の DB に最後まで適用できること
- platform のテスト: 実装したあとで書く。Windows の振る舞いは Windows の CI で確かめる
- CI のテストは Ubuntu・Windows とも `-race` で走らせる
- GUI のシナリオ: `e2e/` の Playwright Test。e2e のビルドの GUI を CDP で操作し、画面（DOM）・`gui.log`・CLI の出力で判定する。手元の Windows で `mise run test-e2e` で走らせ、CI には入れない。ケース名は「画面や流れ/確かめること」にする（`docs/adr/2026-12-05_23-24_gui-e2e-scenarios.md`）
- ここにない種類（CLI の E2E、プロパティベーステスト、ベンチマークなど）は、必要になったら PR で足す

## 開発環境

- lefthook を選んだ理由: `docs/adr/2026-10-23_00-30_git-hooks-lefthook.md`
- ツールのバージョンは `mise.toml` で固定する。clone したら `mise install` と `lefthook install` を実行する
- よく使うコマンドは `mise.toml` のタスクにまとめてある（一覧は `mise tasks`）。PR を出す前は `mise run check` で、CI と同じ組み合わせ（フォーマットの確認、両方の GOOS のリント、テスト、フロントの型検査とビルド）を確かめる。objstore の契約テストは `mise run test-contract` で、versitygw を立てるところから行う
- テストを絞って走らせるときも、`go test` や `mise exec -- go test` を直接使わず、`mise run test -- ./internal/objstore -run TestCheck` のようにタスクに引数を渡す。タスクは許可リスト（`.claude/settings.json`）に入っていて確認なしで走り、CI と同じ `-race` が付くため
- ADR のファイル名や更新履歴に書く JST の日時は、`mise run show-jst` で取る。Windows の Git Bash の `date` は `TZ=Asia/Tokyo` を解釈せず、UTC を返すため
- フロントと `e2e/` の依存の導入・型検査・ビルド・シナリオは、`bun install`・`bunx tsc`・`bun run check` などを直接実行せず、mise のタスク（`check-frontend`・`build-gui`・`test-e2e` など）で行う。タスクは依存の導入（`bun install --frozen-lockfile`）から順に行い、CI と同じ組み合わせになる。素のコマンドを組み立てると、手順が CI とずれるため
- GUI のシナリオは `mise run test-e2e` で、e2e のビルド（`bin/e2e/`）から走らせる。`mise run test-e2e -- tests/startup-check.spec.ts` のように、引数は Playwright Test に渡る。R2 にシナリオ専用のバケットを作り、`.env` に `CLOUDLAUNCH_E2E_ENDPOINT`・`CLOUDLAUNCH_E2E_BUCKET` を書いておく。アクセスキーは、`config remote` で保存してあるものを使う。ランナーは bun ではなく node で動く（bun では Playwright の CDP の接続が動かない）
- GUI は `mise run run-gui` でビルドして起動する。Go のサービスやイベントを変えたら `mise run generate-gui-bindings` でバインディングを生成し直してコミットする。Linux では、wails3 のインストールと GUI のビルドに GTK4 版の WebKitGTK（Ubuntu では `libgtk-4-dev`・`libwebkitgtk-6.0-dev`）が、日本語の表示にフォント（`fonts-noto-cjk`）が要る
- リント（`.golangci.yml`）は、Wails の cgo を使わない実装（`purego` のタグ）で GUI のコードを型検査する。WebKitGTK のない CI の Ubuntu でも、Linux 向けの GUI のコードを検査するためである。CI の Ubuntu のテストは GUI のパッケージを外す。テストに `purego` を付けると、標準ライブラリの crypto もアセンブリのない実装に変わるためである（`docs/adr/2026-11-17_01-30_gui-skeleton.md`）
- アプリ（CLI と GUI）は R2 だけにつなぎ、接続情報は GUI の設定画面か CLI の `config remote` で保存する。versitygw は objstore の契約テストだけで使う（`docs/adr/2026-11-27_00-38_settings-no-env.md`）
- 契約テストの接続先などの環境変数は `.env` に置き、mise（`mise.toml` の `[env]`）で読み込む。値は 1Password の `Dev` の保管庫で管理し、`.env.op` にはその参照だけを書いてコミットする。`.env` は git に入れず、PC に入れた 1Password CLI（`op`）で `mise run generate-env` を実行して作る。アプリ（CLI と GUI）は環境変数を読まないので、本番の接続情報は `.env` に置かない
- コミット時に lefthook の pre-commit フックが走る
  - ステージした `.go` ファイルにフォーマッタ（gofmt・goimports）をかけ、直した結果をステージに戻す
  - モジュール全体に golangci-lint を `GOOS=windows` と `GOOS=linux` の両方でかける。golangci-lint は実行する OS 向けのファイルしか解析しないため、本番で動く Windows 向けのコードを検査するには `GOOS=windows` が要る
  - テストはフックでは走らせず、CI に任せる
- リンタの設定は `.golangci.yml` に明示する。リンタを追加するときは、1 つずつ PR で入れる
- CI は dev と main への PR と push で走る。Ubuntu でフォーマットの確認と両方の GOOS でのリント、Ubuntu と Windows でテストを行う。フロントのジョブ（Ubuntu）では、`bun run check`・`bun run build`、ビルドしたフロントを埋め込んだ GUI のビルド、コミットしたバインディングが Go の側と合っているかの確認を行う。PR では、`.md` だけの変更ならリントとテストとフロントのジョブを、フロント（`cmd/cloudlaunch-gui/frontend/`）だけの変更なら Go のリントとテストを飛ばす。Go を変えたときは、バインディングを通じてフロントが壊れうるので、フロントのジョブも走らせる。ブランチ保護の必須チェックは、他のジョブの結果をまとめる `CI OK` の 1 つだけにし、CI にジョブを足したら `CI OK` の `needs` にも足す。フックは `--no-verify` で飛ばせるので、ルールを最終的に守らせるのは CI である

## ブランチとマージ

- `main` はリリースした状態だけを置き、リリースのタグはここに打つ
- `dev` は開発の統合先とする
- 作業ブランチは `feat/…`・`fix/…`・`docs/…`・`refactor/…`・`chore/…` の形で、いつも dev から切る。作業ブランチからさらに作業ブランチを切らない（元のブランチが squash されると、派生したブランチで同じ変更が衝突するため）
- 作業ブランチ → dev は squash マージ、dev → main はマージコミットで取り込む。dev → main を squash すると main と dev の履歴が分かれ、次のリリースで同じ変更が衝突するため
- main と dev への取り込みは必ず PR 経由で行う。AI はオーナーの明示的な指示があるまでマージしない
- マージ後の作業ブランチは GitHub が自動で削除する。元のコミットは PR に残る

## コミット

- Conventional Commits に従う（`feat(scope):`・`fix(scope):`・`docs(scope):`・`refactor(scope):`・`chore(scope):` など）
- scope はパッケージ名か仕様書の章に合わせる（`sync`・`cli`・`gui`・`db`・`docs` など）
- サブジェクトは日本語で簡潔な命令形にする
- 本文には、なぜそう変えたか（動機・トレードオフ）を書く。コードから読める「何をしたか」は最小限にする
- AI が作ったコミットには、末尾に `Co-Authored-By:` を付ける

## コメント

コード本体は how（実装そのもの）、テスト名は what（何を検証するか）、コミット本文は why（なぜ変えたか）を表す。コメントは、コードを読んでも分からないことだけに書く。

書くもの:

- why not: 別案を採らない理由、やってはいけない制約（例: `// PRAGMA は実行した接続にしか効かないので、Open 後に Exec せず DSN で全接続に適用する`）
- 一目で分からない複雑な処理の、手順・データの流れ・どこまで保証するか
- 関数・型のドキュメントのうち、名前とシグネチャから読み取れない振る舞いや制約（例: `// Open は未適用の migration を最後まで適用する。DB のファイルがなければ作る。`）
- 本番の `.go` ファイルの、`package` の直前に置くファイルの役割（1〜数文）。テストと生成物は除く

書かないもの:

- 名前の言い換え（例: `// Close は DB を閉じる。`、`// CreateGame はゲームを作成する。`、`// BackupDir はゲームのバックアップを並べるフォルダを返す。`）
- 定義を読めば分かること（例: `// Store は SQLite への接続を持つ。`、`// timeLayout は日時の形式。`、`// checkTimeout は接続を確かめるときの待ち時間の上限。`）。構造体のフィールド、Svelte の props や状態の変数の役割を、名前どおりに言い直したものもここに当たる
- 次の行の言い換え（例: `// トランザクションを開始する` の直後の `tx, err := db.BeginTx(...)`）

exported な識別子すべてへの godoc は必須にしない。

## AI エージェントの作業

- 返答、Issue・PR・コミット、ワーカーへの依頼と報告は日本語で書く。Orca のメッセージやツールの出力が英語でも、返答は日本語にする。ワーカーに頼むときは、依頼文にもこのことを書く。英語のメッセージを読んだ直後に、英語で返答してしまうことが続いたため
- ファイルの読み書きは、エージェントのファイル操作ツール（Read・Write・Edit など）で行う。`sed`・`awk`・Python などのスクリプトでファイルを書き換えない。スクリプトでの書き換えは、変更の範囲が差分を見るまで分からず、意図しない箇所を壊しやすいため
  - 例外: 多数のファイル・箇所に同じ置換をかけるときは、スクリプトを使ってよい。そのときは実行後に差分を確かめる
- コミットの前に、差分を AGENTS.md の「コメント」「構成」「テスト」の節と照らし合わせ、外れているものを直してからコミットする
- PR を作るときは、PR テンプレートのチェック項目を 1 つずつ確かめてから埋める
- 同期コアや CLI の振る舞いを変えた PR は、出す前に、R2 の接続情報を保存したデータの置き場所で CLI を実際に動かし、変えた振る舞いを確かめる。実行したコマンドと結果は PR の「テスト計画」に書く。テストは偽のリモートと versitygw で走るので、本物の R2 との違いやつなぎ目の問題はそこでしか出ないため
- GUI を変えた PR は、出す前に、テスト計画の実機の項目を `e2e/` のシナリオとして足すか直し、`mise run test-e2e` で走らせて、結果をテスト計画に書く。ダミーのゲーム・2 台目の置き場所・後片付けは、シナリオの fixture が用意する。シナリオは画面を文字で判定し、同じ確認を次の PR でも繰り返せるので、computer use で 1 操作ずつ画面を読むより、時間もトークンも少なく済むため
  - シナリオのコミットを実装の前と後のどちらに積むかは、「開発の進め方」の GUI のシナリオの項に従う
  - 走らせる範囲: ふだんは、変えた画面のシナリオと、足したり直したりしたシナリオのファイルだけを、`mise run test-e2e -- tests/<ファイル>.spec.ts` で走らせる。`e2e/fixtures.ts`、画面をまたいで使う部品（`App.svelte`・`Modal.svelte`・`PageHeader.svelte` など）、GUI の Go のサービスとバインディングを変えたときと、マイルストーンを閉じる前は、引数なしで全体を走らせる。全体は 1 回 3 分ほどかかる。共通の部分を変えない限り、変えていない画面のシナリオの結果は変わらないため
  - シナリオで詰まったとき: 同じ症状で 2 回落ちたら、コードやシナリオを変える前に、落ちたときの出力に添付のパスが出るスクリーンショット（`*.png`）とアクセシビリティのツリー（`*-aria.yml`）を読み、画面が実際にどうなっていたかを報告に書く。画面を見ずにロケータや待ち時間を変えると、原因と関係のない変更が積み重なるため
  - 直す前のコードで落ちることを確かめるときは、作業中の worktree で `git checkout`・`git stash` をしない。シナリオのコミットと直すコミットを分け、確かめたい版（シナリオだけのコミットなど）にブランチを作って（`git branch <確かめ用のブランチ> <コミット>`）、`mise run wt <確かめ用のブランチ>` で別の worktree を作り、そこで `mise run test-e2e` を走らせる。`wt` は既にあるブランチならその版で worktree を作り、`.env` などの `.worktreeinclude` のファイルも写す。確かめたら `git worktree remove <パス>` と `git branch -D <確かめ用のブランチ>` で消す。作業中の worktree で入れ替えると index も書き換わり、作業中の変更を失いやすいため
  - シナリオの作業をワーカーに頼むときは、この項目を読むよう伝える
  - 理由: `docs/adr/2026-12-06_04-32_e2e-failure-diagnostics.md`
- シナリオで扱えない項目（OS のファイルを選ぶダイアログ、見た目の崩れ）だけは、Orca の computer use で確かめる。自分では操作せず、Orca のワーカーとして動く Codex に頼む（`orca orchestration worker-start --agent codex`）。頼むときは、確かめる操作と期待する結果、コードの編集・git の操作・push をしないことを伝える。結果は PR の「テスト計画」に書く。ふだんの置き場所と本番のバケットに触れないよう、シナリオと同じ環境で確かめてもらう
  - `mise run build-gui` でビルドした exe を、環境変数 `LOCALAPPDATA` を一時フォルダに向けて起動する。その置き場所には、`cloudlaunch-cli config remote --endpoint … --bucket … --data-dir …` で `.env` の `CLOUDLAUNCH_E2E_*` のバケットを入れておく
  - 実際のゲームのセーブを使わず、一時フォルダにダミーのゲーム（セーブとダミーの exe）を作って確かめる
  - 終わったら、起動した GUI を閉じ、`game delete --remote` でダミーのゲームをリモートから消して、一時フォルダを消す
- コードを変えた PR は、出す前に、作業ブランチの dev からの差分に `/code-review high` をかける。指摘は次のように扱い、扱いを PR の説明に書く。テストは仕様書の行を検査するが、中止・中断・キャンセルの道筋のように、テストを書く側が想定しなかった問題はテストでは見つからないため
  - この PR の範囲の指摘は、直してからコミットに積む
  - 仕様書の判断が要る指摘は、仕様書の「未決事項」に挙げる
  - 別の機能や既存のコードの指摘は、Issue にするか、既にある Issue に足す
  - 直さない指摘は、理由を書く
- Orca のワーカーとして Codex を起動するときは、`--worktree branch:<作業ブランチ>` で作業ブランチの worktree を指定する。`--worktree current` は、コマンドを実行した場所ではなく、起動したエージェントのターミナルがある workspace を指すので、dev のチェックアウトから頼むと dev を読ませてしまう。頼むときは、テスト・リント・ビルドを走らせないこと（こちらで走らせて通っていること）も伝える。別の worktree を読ませると、Codex のサンドボックスの外になり、コマンドのたびに許可を求めて止まるため。`-race` のテストは cgo が要り、サンドボックスの中では動かないため
- `internal/` のパッケージを変えた PR は、`/code-review high` の指摘を直し終えたら、PR を出す前に、Orca のワーカーとして動く Codex にもレビューを頼む（`orca orchestration worker-start --agent codex --model gpt-6.1-sol --effort medium`）。頼むときは、読むだけで編集・git の操作・push をしないこと、仕様書と ADR のファイル名、仕様書の変更でこれから変える部分は見なくてよいことを伝える。指摘の扱いは `/code-review high` と同じにし、PR の説明に書く。別のモデルに読ませると、同じモデルのレビューでは見落としやすい問題が見つかるため。`internal/` に限るのは、テストで見つからない中止・中断・キャンセルの道筋を持つのが同期コアとその下の store・objstore・platform で、GUI と CLI の配線、e2e のシナリオ、設定だけの PR は、`/code-review high` で足りるため
- コメントを足したり変えたりした PR は、PR を出す前に（Codex のレビューを頼んだときは、その指摘を直し終えてから）、Orca のワーカーとして動く Codex の軽いモデル（`orca orchestration worker-start --agent codex --model gpt-6-luna --effort low`）に、作業ブランチの dev からの差分で追加・変更したコメントを、この文書の「コメント」の節と照らし合わせてもらう。頼むときは、読むだけで編集・git の操作・push をしないこと、コードの正しさは見なくてよいこと、外れているコメントごとにファイル・行と当たる規則を挙げることを伝える。指摘されたコメントは直し、残すものは理由を PR の説明に書く。コミット前の照らし合わせは書いた本人が同じ文脈で行うので、自分のコメントを妥当とみなしやすく、名前の言い換えを見逃しやすいため
- `/simplify` は PR ごとにはかけず、マイルストーンを閉じる前に dev 全体にかける。整理は `refactor/…` の PR に分ける。重複は PR をまたいで生まれることが多く、PR ごとにかけると整理の変更が差分に乗って、オーナーが全行を読める量を超えやすいため

## docs/

- docs/ には、仕様書や ADR のように、置き換えられるまで有効な文書だけを置く
- 計画・タスク・バックログは GitHub Issues で管理し、終わったら閉じる
