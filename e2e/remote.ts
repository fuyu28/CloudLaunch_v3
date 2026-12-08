// シナリオ（fixtures.ts）と、バケットを空にするタスク（purge.ts）が共有する、e2e のビルドの CLI の場所と接続先の確かめ。
// purge.ts は Playwright の外で node が直接走らせるので、ここでは @playwright/test を import しない。
import { execFile } from "node:child_process";
import path from "node:path";
import { promisify } from "node:util";

export const execFileAsync = promisify(execFile);
export const cliPath = path.join(path.resolve(import.meta.dirname, ".."), "bin", "e2e", "cloudlaunch-cli.exe");

export type Remote = { endpoint: string; bucket: string };

// remoteFromEnv は、ふだんの置き場所に保存したバケットと同じなら止める。シナリオはふだんの資格情報で動くので、バケットを
// 取り違えると、権限では止まらずに本番のバケットへダミーのゲームを書き込んだり、本番のセーブを消したりするため。
export async function remoteFromEnv(): Promise<Remote> {
  const endpoint = process.env.CLOUDLAUNCH_E2E_ENDPOINT ?? "";
  const bucket = process.env.CLOUDLAUNCH_E2E_BUCKET ?? "";
  if (endpoint === "" || bucket === "") {
    throw new Error(
      "環境変数 CLOUDLAUNCH_E2E_ENDPOINT と CLOUDLAUNCH_E2E_BUCKET がありません。シナリオはふだんのバケットを使わず、専用のバケットにつなぎます。\n" +
        "- 変数は mise.toml の [env] が .env から読むので、Playwright や purge.ts を直接ではなく mise run で走らせてください\n" +
        '- mise run でも出るときは、mise exec -- node -p "Boolean(process.env.CLOUDLAUNCH_E2E_BUCKET)" で、mise が変数を入れるかを' +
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
