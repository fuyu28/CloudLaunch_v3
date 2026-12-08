package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// cwdEnv があるとき、テストのバイナリは子プロセスとして、作業ディレクトリをその値のファイルに書いて終わる。StartGame は
// 引数を渡さないので、どのテストを走らせるかを引数で選べず、TestMain で分ける。環境変数は子プロセスに引き継がれる。
const cwdEnv = "CLOUDLAUNCH_TEST_WRITE_CWD"

func TestMain(m *testing.M) {
	if out := os.Getenv(cwdEnv); out != "" {
		wd, err := os.Getwd()
		if err != nil {
			os.Exit(2)
		}
		if err := os.WriteFile(out, []byte(wd), 0o600); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestStartGame(t *testing.T) {
	t.Run("起動したプロセスの作業ディレクトリが、実行ファイルのフォルダになる", func(t *testing.T) {
		exe := copyTestBinary(t)
		out := filepath.Join(t.TempDir(), "cwd.txt")
		t.Setenv(cwdEnv, out)
		// テストのプロセスの作業ディレクトリと exe のフォルダを違える
		t.Chdir(t.TempDir())

		if err := StartGame(exe); err != nil {
			t.Fatalf("StartGame: %v", err)
		}
		var wd []byte
		deadline := time.Now().Add(10 * time.Second)
		for {
			b, err := os.ReadFile(out)
			if err == nil && len(b) > 0 {
				wd = b
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("子プロセスが作業ディレクトリを書かなかった: %v", err)
			}
			time.Sleep(50 * time.Millisecond)
		}
		// 一時ディレクトリが短い名前（RUNNER~1）で渡されることがあるので、パスの文字列ではなく同じフォルダかで比べる
		got, err := os.Stat(string(wd))
		if err != nil {
			t.Fatalf("stat cwd %q: %v", wd, err)
		}
		want, err := os.Stat(filepath.Dir(exe))
		if err != nil {
			t.Fatalf("stat exe dir: %v", err)
		}
		if !os.SameFile(got, want) {
			t.Errorf("cwd = %q, want %q", wd, filepath.Dir(exe))
		}
		// 子プロセスが終わるまで待ち、一時ディレクトリを消せるようにする
		waitRunning(t, exe, false)
	})

	t.Run("実行ファイルがなければエラーを返す", func(t *testing.T) {
		if err := StartGame(filepath.Join(t.TempDir(), "missing.exe")); err == nil {
			t.Error("StartGame = nil, want an error")
		}
	})
}
