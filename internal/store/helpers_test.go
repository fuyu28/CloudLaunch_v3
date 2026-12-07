package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

const testGameID = "0192d4e8-0000-7000-8000-000000000001"

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cloudlaunch.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

// runWhileOtherWrites は、s の別の接続が書き込みのロックを握っている間に op を始め、op がトランザクションの中で読み始めた後に
// 別の接続をコミットして、op の結果を返す。WAL で、読んだ後に別の接続がコミットしたときの書き込みへの格上げを起こすため。
func runWhileOtherWrites(t *testing.T, s *Store, op func() error) error {
	t.Helper()
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	// 途中で止まっても、ロックを握ったままの接続をプールに戻さない。COMMIT の後の ROLLBACK はエラーになるだけで害はない
	defer func() {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		_ = conn.Close()
	}()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('other-writer', 'x')`); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- op()
	}()
	<-started
	// op が読み始めるまで待つ。busy_timeout（5 秒）より十分に短くし、ロックを待つ op が時間切れで落ちないようにする
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("op が別の接続のコミットを待たずに終わった: %v", err)
	default:
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		t.Fatalf("commit: %v（op: %v）", err, <-done)
	}
	return <-done
}

func createTestGame(t *testing.T, s *Store) {
	t.Helper()
	if err := s.CreateGame(context.Background(), NewGame{
		ID:             testGameID,
		Title:          "Game",
		SaveFolderPath: "/save",
		ExePath:        "/game.exe",
		CreatedAt:      time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
}
