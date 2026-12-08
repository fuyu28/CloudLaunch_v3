// mise run clean-e2e-bucket の本体。後片付けに失敗したシナリオの残りと、たまったゲームの tombstone を、e2e のバケットの games/ から
// すべて消す。同時に走っているシナリオのゲームも消すので、シナリオからは呼ばない（docs/adr/2026-12-08_02-02_e2e-bucket-purge.md）。
// ふだんの置き場所の接続情報を書き換えないよう、一時的な置き場所を作って e2e のバケットにつなぐ。
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { cliPath, execFileAsync, remoteFromEnv } from "./remote.ts";

const remote = await remoteFromEnv();
const dataDir = await mkdtemp(path.join(tmpdir(), "cloudlaunch-e2e-purge-"));
try {
  // アクセスキーは渡さず、保存してある資格情報を使う。シナリオの fixture と同じ
  await execFileAsync(cliPath, ["config", "remote", "--endpoint", remote.endpoint, "--bucket", remote.bucket, "--region", "auto", "--data-dir", dataDir]);
  const { stdout } = await execFileAsync(cliPath, ["e2e", "purge", "--all", "--confirm-bucket", remote.bucket, "--data-dir", dataDir]);
  process.stdout.write(stdout);
} finally {
  await rm(dataDir, { recursive: true, force: true });
}
