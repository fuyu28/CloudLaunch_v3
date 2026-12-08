// シナリオの準備と後片付け。一時フォルダに 2 つのデータの置き場所（PC A と PC B）を作ってシナリオ専用の R2 のバケットにつなぎ、
// e2e のビルドの GUI を起動して CDP で操作する。後片付けは、シナリオが落ちても Playwright が走らせる。
import { test as base, chromium, expect, type Browser, type Page, type TestInfo } from "@playwright/test";
import { execFile, spawn, type ChildProcess } from "node:child_process";
import { randomBytes } from "node:crypto";
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import { createServer } from "node:net";
import { DatabaseSync } from "node:sqlite";
import { tmpdir } from "node:os";
import path from "node:path";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);
const root = path.resolve(import.meta.dirname, "..");
const cliPath = path.join(root, "bin", "cloudlaunch-cli.exe");
const guiPath = path.join(root, "bin", "e2e", "cloudlaunch-gui.exe");
const dummyGamePath = path.join(root, "bin", "e2e", "dummygame.exe");

// 1x1 の PNG。metasync は画像を読んで寸法を確かめるので、ダミーでも正しい PNG にする
const dummyPng = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
  "base64",
);

// 画面の待ち（10 秒、playwright.config.ts）では足りない呼び出しに明示する上限。remoteTimeout は R2 との往復（転送、全ゲームの
// 確認、起動時の確認、リモートの一覧）、startupTimeout は GUI の起動の直後（初回の WebView2 の描画は遅いことがある）に使う。
// 変えたら、playwright.config.ts のシナリオ全体の上限も見直す
export const remoteTimeout = 60_000;
export const startupTimeout = 30_000;
// CLI の 1 回の上限。止まった CLI が同期ロックを持ったまま後片付けを邪魔しないよう、打ち切る
const cliTimeout = 120_000;

type Remote = { endpoint: string; bucket: string };

// remoteFromEnv は、ふだんの置き場所に保存したバケットと同じなら止める。シナリオはふだんの資格情報で動くので、バケットを
// 取り違えると、権限では止まらずに本番のバケットへダミーのゲームを書き込むため。
async function remoteFromEnv(): Promise<Remote> {
  const endpoint = process.env.CLOUDLAUNCH_E2E_ENDPOINT ?? "";
  const bucket = process.env.CLOUDLAUNCH_E2E_BUCKET ?? "";
  if (endpoint === "" || bucket === "") {
    throw new Error(
      "環境変数 CLOUDLAUNCH_E2E_ENDPOINT と CLOUDLAUNCH_E2E_BUCKET がありません。シナリオはふだんのバケットを使わず、専用のバケットにつなぎます。\n" +
        "- 変数は mise.toml の [env] が .env から読むので、Playwright を直接ではなく mise run test-e2e で走らせてください\n" +
        '- mise run test-e2e でも出るときは、mise exec -- node -p "Boolean(process.env.CLOUDLAUNCH_E2E_BUCKET)" で、mise が変数を入れるかを' +
        "確かめてください（mise env は .env の秘密情報の値も出すので使わない）。mise.toml が trust されていないと読まれないので、" +
        "mise trust を求める表示が出ていないかも見てください\n" +
        "- .env に変数がなければ、mise run generate-env で作り直してください。worktree の .env は、worktree を作ったときに元のチェックアウトから" +
        "コピーしたものなので、元のチェックアウトで作り直しても変わりません。その worktree で mise run generate-env を走らせてください",
    );
  }
  // --data-dir を付けないので、ふだんの置き場所を読む。接続情報が未設定でも config show は通り、バケットは「-」になる
  const { stdout } = await execFileAsync(cliPath, ["config", "show"]);
  const usual = /^バケット: (.*)$/m.exec(stdout)?.[1]?.trim();
  if (usual === bucket) {
    throw new Error(
      `CLOUDLAUNCH_E2E_BUCKET（${bucket}）が、ふだん使うバケットと同じです。シナリオ専用のバケットを指定してください`,
    );
  }
  return { endpoint, bucket };
}

async function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      server.close(() => (typeof address === "object" && address ? resolve(address.port) : reject(new Error("no port"))));
    });
  });
}

// WebView2 は GUI の子プロセスで動くので、GUI だけを止めると残ることがある。プロセスのツリーごと止める
async function killTree(proc: ChildProcess): Promise<void> {
  if (proc.pid === undefined || proc.exitCode !== null) return;
  await execFileAsync("taskkill", ["/PID", String(proc.pid), "/T", "/F"]).catch(() => {});
}

// list の reporter は、body で渡した添付のうち、画像は出さず、文字は中身を並べてパスを出さない。出力から場所をたどれるよう、
// ファイルに書いて path で添付する。attach は attachments の下に写しを作るので、書いたファイルは消し、写しの 1 か所に残す
async function attachFile(testInfo: TestInfo, name: string, body: string | Buffer): Promise<void> {
  const file = testInfo.outputPath(name);
  await writeFile(file, body);
  try {
    await testInfo.attach(name, { path: file });
  } finally {
    await rm(file, { force: true });
  }
}

// stopDummyGames は、起動したダミーのゲームを止める。動いたままだと、game delete がゲームの実行中として断り、exe も消せない。
// 名前で止めるので、ほかの PC のものも止まるが、どの PC もシナリオの終わりに後片付けする
async function stopDummyGames(): Promise<void> {
  await execFileAsync("taskkill", ["/IM", "Dummy.exe", "/F"]).catch(() => {});
}

type Gui = { proc: ChildProcess; spawnError?: Error; browser?: Browser; page?: Page };

export class PC {
  readonly localAppData: string;
  readonly dataDir: string;
  private readonly guis: Gui[] = [];
  private readonly clis = new Set<ChildProcess>();

  private constructor(
    readonly name: string,
    readonly dir: string,
  ) {
    this.localAppData = path.join(dir, "LocalAppData");
    // GUI は LOCALAPPDATA の下の CloudLaunch を置き場所にするので、CLI も同じ場所に向ける
    this.dataDir = path.join(this.localAppData, "CloudLaunch");
  }

  static async create(name: string, remote: Remote): Promise<PC> {
    const pc = new PC(name, await mkdtemp(path.join(tmpdir(), `cloudlaunch-e2e-${name}-`)));
    // ここで落ちると fixture の後片付けに渡らないので、作った一時フォルダは自分で消す
    try {
      await mkdir(pc.dataDir, { recursive: true });
      // アクセスキーは渡さず、保存してある資格情報を使う。資格情報は置き場所によらず 1 件なので、入れるとふだんのものを書き換える
      await pc.cli("config", "remote", "--endpoint", remote.endpoint, "--bucket", remote.bucket, "--region", "auto");
      await pc.cli("config", "device-name", "--name", `e2e-${name}`);
    } catch (e) {
      await rm(pc.dir, { recursive: true, force: true });
      throw e;
    }
    return pc;
  }

  // テストが時間切れで打ち切られても CLI は止まらず、同期ロックと DB を持ったまま後片付けを邪魔するので、上限を設け、
  // 動いているものを覚えておいて後片付けで止める
  async cli(...args: string[]): Promise<string> {
    return this.runCli([...args, "--data-dir", this.dataDir]);
  }

  // importLegacy は、旧版のエクスポートを読み込む。legacy import はファイルの後ろのフラグを読まないので、--data-dir を前に置く
  async importLegacy(file: string): Promise<string> {
    return this.runCli(["legacy", "import", "--data-dir", this.dataDir, file]);
  }

  private async runCli(args: string[]): Promise<string> {
    return new Promise((resolve, reject) => {
      const child = execFile(
        cliPath,
        args,
        { timeout: cliTimeout },
        (err, stdout, stderr) => {
          this.clis.delete(child);
          if (err) {
            reject(new Error(`PC ${this.name}: cloudlaunch-cli ${args.join(" ")} が失敗しました: ${stderr || err.message}`));
          } else {
            resolve(stdout);
          }
        },
      );
      this.clis.add(child);
    });
  }

  async stopClis(): Promise<void> {
    for (const child of this.clis) await killTree(child);
    this.clis.clear();
  }

  async launch(): Promise<Page> {
    const port = await freePort();
    const proc = spawn(guiPath, [], {
      env: { ...process.env, LOCALAPPDATA: this.localAppData, CLOUDLAUNCH_E2E_CDP_PORT: String(port) },
      stdio: "ignore",
    });
    // つなぐ途中で落ちても closeGuis が止められるよう、起動した時点で覚える。exe がなくて起動できないと spawn は
    // error を出し、受けないと Playwright のワーカーごと落ちる
    const gui: Gui = { proc };
    proc.once("error", (e) => (gui.spawnError = e));
    this.guis.push(gui);
    gui.browser = await this.connect(port, gui);
    const context = gui.browser.contexts()[0];
    if (!context) throw new Error(`PC ${this.name}: GUI の WebView2 に画面がありません`);
    gui.page = context.pages()[0] ?? (await context.waitForEvent("page", { timeout: startupTimeout }));
    // 最初の描画までを起動に含め、シナリオの最初の操作を、画面の待ちの 10 秒で待てるようにする
    await gui.page.getByRole("heading", { name: "CloudLaunch", level: 1 }).waitFor({ timeout: startupTimeout });
    return gui.page;
  }

  // GUI が開くまでデバッグポートにつなぎ直す。GUI が先に終わったら、待たずに gui.log を見るよう伝える
  private async connect(port: number, gui: Gui): Promise<Browser> {
    const deadline = Date.now() + 30_000;
    for (;;) {
      if (gui.spawnError) {
        throw new Error(`PC ${this.name}: GUI を起動できません。mise run test-e2e でビルドしてから走らせてください: ${gui.spawnError.message}`);
      }
      if (gui.proc.exitCode !== null) {
        throw new Error(`PC ${this.name}: GUI が終了しました（終了コード ${gui.proc.exitCode}）。${this.logPath()} を見てください`);
      }
      try {
        return await chromium.connectOverCDP(`http://127.0.0.1:${port}`, { timeout: 2_000 });
      } catch (e) {
        if (Date.now() > deadline) {
          throw new Error(`PC ${this.name}: GUI のデバッグポート ${port} につながりません。e2e のビルドか確かめてください: ${e}`);
        }
        await new Promise((r) => setTimeout(r, 300));
      }
    }
  }

  logPath(): string {
    return path.join(this.dataDir, "logs", "gui.log");
  }

  async log(): Promise<string> {
    return readFile(this.logPath(), "utf8").catch(() => "");
  }

  async closeGuis(testInfo: TestInfo): Promise<void> {
    const failed = testInfo.status !== testInfo.expectedStatus;
    for (const [i, gui] of this.guis.entries()) {
      // 添付に失敗しても、GUI を止めて、リモートのゲームと一時フォルダの後片付けまで進める
      if (failed) {
        await this.attachScreen(testInfo, `${this.name}-${i}`, gui.page).catch((e) =>
          console.error(`PC ${this.name}: GUI ${i} の画面を添付できませんでした: ${e}`),
        );
      }
      await gui.browser?.close().catch(() => {});
      await killTree(gui.proc);
    }
    this.guis.length = 0;
  }

  // 取れなかったものは、材料がないことに気づかないまま調べ始めないよう、理由を添付する
  private async attachScreen(testInfo: TestInfo, name: string, page: Page | undefined): Promise<void> {
    if (!page) {
      await attachFile(testInfo, `${name}-no-screen.txt`, "GUI の画面につながる前に落ちたので、画面を残せません");
      return;
    }
    // 既定の 10 秒で待つと、GUI ごとに最大 20 秒かかり、後片付けに使える時間を食うので、短く切る
    try {
      await attachFile(testInfo, `${name}.png`, await page.screenshot({ timeout: 3_000 }));
    } catch (e) {
      await attachFile(testInfo, `${name}-screenshot-failed.txt`, String(e));
    }
    try {
      await attachFile(testInfo, `${name}-aria.yml`, await page.locator("body").ariaSnapshot({ timeout: 3_000 }));
    } catch (e) {
      await attachFile(testInfo, `${name}-aria-failed.txt`, String(e));
    }
  }

  async dispose(testInfo: TestInfo): Promise<void> {
    try {
      await this.stopClis();
      await this.closeGuis(testInfo);
      // closeGuis は games の後片付けからも呼ばれるので、ログは置き場所を消す直前に 1 回だけ添付する
      if (testInfo.status !== testInfo.expectedStatus) {
        // log() は読めないと空にするので、ここでは読めなかった理由を残すよう、直接読む
        try {
          await attachFile(testInfo, `${this.name}-gui.log`, await readFile(this.logPath(), "utf8"));
        } catch (e) {
          await attachFile(testInfo, `${this.name}-gui-log-failed.txt`, String(e));
        }
      }
    } finally {
      // games を使わないシナリオでも、exe を消せるよう止める
      await stopDummyGames();
      // WebView2 のプロセスが止まりきるまで、フォルダのファイルが開いたままのことがあるので、何度か消し直す
      await rm(this.dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 500 });
    }
  }
}

export type DummyGame = { id: string; title: string };

type GameFiles = { saveDir: string; exe: string };

// makeGameFiles は、PC の一時フォルダにセーブフォルダとダミーの exe を作る。GUI で新しく登録するシナリオは、CLI で登録しないので、
// Games.add を通さずにこれを直接使う。登録したゲームは GUI の確認でメタ情報が上がるが、games の後片付けが PC の DB から集めて消す
export async function makeGameFiles(pc: PC, game: string, saves: Record<string, string>): Promise<GameFiles> {
  const dir = path.join(pc.dir, "games", `${pc.name}-${game}`);
  const saveDir = path.join(dir, "save");
  const exe = path.join(dir, "game", "Dummy.exe");
  await mkdir(saveDir, { recursive: true });
  await mkdir(path.dirname(exe), { recursive: true });
  // 起動するシナリオのために、ダミーのゲームを写す。動く時間は setRunSeconds で決め、決めなければ起動してすぐ終わる
  await copyFile(dummyGamePath, exe).catch((e) => {
    throw new Error(`ダミーのゲームを写せません。mise run test-e2e でビルドしてから走らせてください: ${e}`);
  });
  for (const [name, body] of Object.entries(saves)) await writeFile(path.join(saveDir, name), body);
  return { saveDir, exe };
}

// Games は、シナリオで作ったダミーのゲームを覚えておき、後片付けでリモートから消す。消すときは、最後にタイトルを
// 変えた PC から消す。game delete --remote は、その PC の登録のタイトルを --confirm-title で確かめるため。
export class Games {
  private readonly games: { game: DummyGame; owner: PC }[] = [];
  private readonly files = new Map<string, GameFiles>();

  async add(pc: PC, opts: { title: string; brand?: string; saves: Record<string, string> }): Promise<DummyGame> {
    const files = await makeGameFiles(pc, String(this.games.length), opts.saves);
    const brand = opts.brand === undefined ? [] : ["--brand", opts.brand];
    const out = await pc.cli("game", "add", "--title", opts.title, ...brand, "--save-dir", files.saveDir, "--exe", files.exe);
    const game = { id: out.split(/\r?\n/)[0].trim(), title: opts.title };
    this.games.push({ game, owner: pc });
    this.files.set(`${pc.name}/${game.id}`, files);
    return game;
  }

  // collectFromDb は、GUI を止めた後に PC の DB を読み、GUI で登録したゲームを後片付けの対象に足し、GUI で変えたタイトルを
  // 写す。GUI は登録の直後の確認でメタ情報を上げるので、リモートから消す必要がある。シナリオの中で覚えると、途中で落ちたときに
  // 覚える前のゲームがリモートに残るので、後片付けで DB から集める。ほかの PC から取り込んだゲームは、取り込み元の PC から消す
  collectFromDb(pc: PC): void {
    const file = path.join(pc.dataDir, "cloudlaunch.db");
    if (!existsSync(file)) return;
    const db = new DatabaseSync(file, { readOnly: true });
    try {
      const rows = db
        .prepare("SELECT g.id, g.title, l.remote_deleted_at IS NOT NULL AS deleted FROM games g JOIN game_locals l ON l.game_id = g.id")
        .all() as { id: string; title: string; deleted: number }[];
      for (const row of rows) {
        const i = this.games.findIndex((g) => g.game.id === row.id);
        // この PC がリモートで削除済みと記録したゲームは、game delete --remote が拒むので、覚えていても外す
        if (row.deleted) {
          if (i >= 0 && this.games[i].owner === pc) this.games.splice(i, 1);
        } else if (i < 0) {
          this.games.push({ game: { id: row.id, title: row.title }, owner: pc });
        } else if (this.games[i].owner === pc) {
          this.games[i].game.title = row.title;
        }
      }
    } finally {
      db.close();
    }
  }

  // prepareImport は、取り込むときに入れる空のセーブフォルダとダミーの exe を、取り込む PC に作る
  async prepareImport(pc: PC, game: DummyGame): Promise<GameFiles> {
    const files = await makeGameFiles(pc, game.id, {});
    this.files.set(`${pc.name}/${game.id}`, files);
    return files;
  }

  async importTo(pc: PC, game: DummyGame): Promise<void> {
    const files = await this.prepareImport(pc, game);
    await pc.cli("game", "import", "--game", game.id, "--save-dir", files.saveDir, "--exe", files.exe);
  }

  async rename(pc: PC, game: DummyGame, title: string): Promise<void> {
    await pc.cli("game", "edit", "--game", game.id, "--title", title);
    game.title = title;
    const entry = this.games.find((g) => g.game.id === game.id);
    if (entry) entry.owner = pc;
  }

  async setImage(pc: PC, game: DummyGame): Promise<void> {
    const file = path.join(pc.dir, `${game.id}.png`);
    await writeFile(file, dummyPng);
    await pc.cli("game", "set-image", "--game", game.id, "--file", file);
  }

  saveDir(pc: PC, game: DummyGame): string {
    return this.gameFiles(pc, game).saveDir;
  }

  // setRunSeconds は、ダミーのゲームを起動したときに動き続ける秒数を決める（e2e/dummygame）
  async setRunSeconds(pc: PC, game: DummyGame, seconds: number): Promise<void> {
    await writeFile(path.join(path.dirname(this.gameFiles(pc, game).exe), "dummygame.txt"), String(seconds));
  }

  private gameFiles(pc: PC, game: DummyGame): GameFiles {
    const files = this.files.get(`${pc.name}/${game.id}`);
    if (!files) throw new Error(`PC ${pc.name} に ${game.title} のファイルを作っていません`);
    return files;
  }

  // 消せなかったゲームがあれば、全部を試してからまとめてエラーにする。テストが通っても、後片付けの失敗として落とす
  async removeAll(): Promise<void> {
    const errors: string[] = [];
    for (const { game, owner } of this.games) {
      await owner
        .cli("game", "delete", "--game", game.id, "--remote", "--confirm-title", game.title)
        .catch((e) => errors.push(`${game.id}（${game.title}）: ${e}`));
    }
    if (errors.length > 0) throw new Error(`リモートからダミーのゲームを消せませんでした:\n${errors.join("\n")}`);
  }
}

type Fixtures = { remote: Remote; pcA: PC; pcB: PC; games: Games };

export const test = base.extend<Fixtures>({
  remote: async ({}, use) => {
    await use(await remoteFromEnv());
  },
  pcA: async ({ remote }, use, testInfo) => {
    const pc = await PC.create("A", remote);
    await use(pc);
    await pc.dispose(testInfo);
  },
  pcB: async ({ remote }, use, testInfo) => {
    const pc = await PC.create("B", remote);
    await use(pc);
    await pc.dispose(testInfo);
  },
  // 打ち切られたシナリオの CLI や開いたままの GUI は、後片付けの CLI と同じ置き場所と同期ロックを使うので、先に止めてから消す
  games: async ({ pcA, pcB }, use, testInfo) => {
    const games = new Games();
    await use(games);
    // 1 つの PC で止められないか DB を読めなくても、ほかの分は消すよう、エラーは消した後に投げる
    const errors: unknown[] = [];
    for (const pc of [pcA, pcB]) {
      try {
        await pc.stopClis();
        await pc.closeGuis(testInfo);
        games.collectFromDb(pc);
      } catch (e) {
        errors.push(new Error(`PC ${pc.name} の後片付けの準備（止める・DB から集める）に失敗しました: ${e}`));
      }
    }
    // Playwright は games を pcA・pcB より先に片付けるので、PC の後片付けを待たずにここで止める
    await stopDummyGames();
    await games.removeAll().catch((e) => errors.push(e));
    if (errors.length > 0) throw new AggregateError(errors, errors.map(String).join("\n"));
  },
});

export { expect };

// GUI で登録・取り込みするシナリオは、使わなくても games を受け取る。登録・取り込みの直後の確認でメタ情報が上がるので、games の
// 後片付けが PC の DB から登録したゲームを集めて、リモートから消す。確認がリモートへ書いている途中で後片付けが GUI を止めないよう、
// 最後に waitChecked で、足したカードに判定が出るまで待つ。起動の直後にも呼ぶので、一覧の最初の読み込みを画面の待ちより長く待つ
export async function waitChecked(page: Page, title: string, count = 1) {
  const cards = page.locator("button.card", { hasText: title });
  await expect(cards).toHaveCount(count, { timeout: startupTimeout });
  for (let i = 0; i < count; i++) {
    // 確かめている間もバッジに「確認中」が出るので、それ以外の判定になるまで待つ
    await expect(cards.nth(i).locator(".badge")).toHaveText(/^(?!確認中$).+/, { timeout: remoteTimeout });
  }
}

// importLegacyExport は、title の旧ゲームを count 件と、それぞれのプレイ履歴 1 件を持つ旧版のエクスポートを読み込む。2 件以上
// なら、登録したときに提案ではなく候補の一覧が出る（仕様書 9-K2）
export async function importLegacyExport(pc: PC, title: string, count = 1) {
  const file = path.join(pc.dir, "cloudlaunch_export_e2e.json");
  const ids = Array.from({ length: count }, () => randomBytes(16).toString("hex"));
  const exported = {
    games: ids.map((id) => ({ id, title })),
    sessions: ids.map((id) => ({ id: randomBytes(16).toString("hex"), gameId: id, playedAt: "2024-01-02T03:04:05Z", duration: 600 })),
  };
  await writeFile(file, JSON.stringify(exported));
  await pc.importLegacy(file);
}

// openGame は起動の直後にも呼ぶので、一覧の最初の読み込み（DB を開くところから）を、画面の待ちより長く待つ。
// カードの画像には「起動」が重なっているので、画像の下の帯を押す
export async function openGame(page: Page, title: string): Promise<void> {
  await page.locator("button.card", { hasText: title }).locator(".body").click({ timeout: startupTimeout });
  await page.getByRole("heading", { name: title }).waitFor({ timeout: startupTimeout });
}
