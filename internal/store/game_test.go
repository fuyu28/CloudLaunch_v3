package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

func TestGameLocal(t *testing.T) {
	t.Run("store/GameLocal がセーブフォルダと実行ファイルのパスと base を返す", func(t *testing.T) {
		s, _ := openTemp(t)
		createTestGame(t, s)

		got, err := s.GameLocal(context.Background(), testGameID)
		if err != nil {
			t.Fatalf("GameLocal: %v", err)
		}
		want := syncore.GameLocal{SaveFolderPath: "/save", ExePath: "/game.exe"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GameLocal (-want +got):\n%s", diff)
		}
	})

	t.Run("store/SetBase が書いた base を GameLocal が返す", func(t *testing.T) {
		s, _ := openTemp(t)
		createTestGame(t, s)
		ctx := context.Background()

		const hash = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
		if err := s.SetBase(ctx, testGameID, hash); err != nil {
			t.Fatalf("SetBase: %v", err)
		}
		got, err := s.GameLocal(ctx, testGameID)
		if err != nil {
			t.Fatalf("GameLocal: %v", err)
		}
		if got.BaseManifestHash != hash {
			t.Errorf("base = %q, want %q", got.BaseManifestHash, hash)
		}
	})
}

func TestEditGameExePath(t *testing.T) {
	str := func(s string) *string { return &s }

	t.Run("store/EditGame は実行ファイルのパスだけなら、それだけを書き換え、updated_at を変えない", func(t *testing.T) {
		s, _ := openTemp(t)
		createTestGame(t, s)
		ctx := context.Background()
		const hash = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
		if err := s.SetBase(ctx, testGameID, hash); err != nil {
			t.Fatalf("SetBase: %v", err)
		}
		before, err := s.GameInfo(ctx, testGameID)
		if err != nil {
			t.Fatalf("GameInfo: %v", err)
		}

		if err := s.EditGame(ctx, testGameID, GameEdit{ExePath: str("/new/game.exe")}, testCreatedAt.Add(time.Hour)); err != nil {
			t.Fatalf("EditGame: %v", err)
		}
		local, err := s.GameLocal(ctx, testGameID)
		if err != nil {
			t.Fatalf("GameLocal: %v", err)
		}
		want := syncore.GameLocal{SaveFolderPath: "/save", ExePath: "/new/game.exe", BaseManifestHash: hash}
		if diff := cmp.Diff(want, local); diff != "" {
			t.Errorf("GameLocal (-want +got):\n%s", diff)
		}
		after, err := s.GameInfo(ctx, testGameID)
		if err != nil {
			t.Fatalf("GameInfo: %v", err)
		}
		if diff := cmp.Diff(before, after); diff != "" {
			t.Errorf("GameInfo (-before +after):\n%s", diff)
		}
	})

	t.Run("store/EditGame は実行ファイルのパスをほかの項目と一緒に書く", func(t *testing.T) {
		s, _ := openTemp(t)
		createTestGame(t, s)
		ctx := context.Background()

		now := testCreatedAt.Add(time.Hour)
		if err := s.EditGame(ctx, testGameID, GameEdit{Title: str("New"), ExePath: str("/new/game.exe")}, now); err != nil {
			t.Fatalf("EditGame: %v", err)
		}
		local, err := s.GameLocal(ctx, testGameID)
		if err != nil {
			t.Fatalf("GameLocal: %v", err)
		}
		if local.ExePath != "/new/game.exe" {
			t.Errorf("exe = %q, want /new/game.exe", local.ExePath)
		}
		want := metasync.GameInfo{ID: testGameID, Title: "New", CreatedAt: testCreatedAt, UpdatedAt: now}
		if diff := cmp.Diff(want, gameInfo(t, s)); diff != "" {
			t.Errorf("GameInfo (-want +got):\n%s", diff)
		}
	})

	t.Run("store/EditGame は登録していないゲームの実行ファイルのパスをエラーにする", func(t *testing.T) {
		s, _ := openTemp(t)

		edit := GameEdit{ExePath: str("/game.exe")}
		if err := s.EditGame(context.Background(), testGameID, edit, testCreatedAt); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("EditGame error = %v, want sql.ErrNoRows", err)
		}
	})
}

func TestCreateGameImage(t *testing.T) {
	t.Run("store/CreateGame は imageSha256 を書く", func(t *testing.T) {
		s, _ := openTemp(t)
		const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		g := newTestGame(testGameID, "Game", "/save")
		g.ImageSha256 = sha

		if err := s.CreateGame(context.Background(), g); err != nil {
			t.Fatalf("CreateGame: %v", err)
		}
		if got := gameInfo(t, s).ImageSha256; got != sha {
			t.Errorf("imageSha256 = %q, want %q", got, sha)
		}
	})
}

func TestListGames(t *testing.T) {
	t.Run("store/ListGames が登録したゲームを ID の順に、タイトルとブランドとともに返す", func(t *testing.T) {
		s, _ := openTemp(t)
		ctx := context.Background()
		const laterID = "0192d4e8-0000-7000-8000-000000000002"
		for _, g := range []NewGame{
			{ID: laterID, Title: "Later", Brand: "Brand"},
			{ID: testGameID, Title: "Earlier"},
		} {
			g.SaveFolderPath, g.ExePath = "/save-"+g.ID, "/game.exe"
			g.CreatedAt = time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
			if err := s.CreateGame(ctx, g); err != nil {
				t.Fatalf("CreateGame: %v", err)
			}
		}

		got, err := s.ListGames(ctx)
		if err != nil {
			t.Fatalf("ListGames: %v", err)
		}
		want := []GameListItem{
			{ID: testGameID, Title: "Earlier"},
			{ID: laterID, Title: "Later", Brand: "Brand"},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("ListGames (-want +got):\n%s", diff)
		}
	})

	t.Run("store/ListGames が画像の sha256 を返す", func(t *testing.T) {
		s, _ := openTemp(t)
		createTestGame(t, s)
		ctx := context.Background()
		const sha = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
		if err := s.SetImageSha256(ctx, testGameID, sha, time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatalf("SetImageSha256: %v", err)
		}

		got, err := s.ListGames(ctx)
		if err != nil {
			t.Fatalf("ListGames: %v", err)
		}
		want := []GameListItem{{ID: testGameID, Title: "Game", ImageSha256: sha}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("ListGames (-want +got):\n%s", diff)
		}
	})
}

func TestDeleteGame(t *testing.T) {
	const otherGameID = "0192d4e8-0000-7000-8000-000000000002"
	playedAt := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	// setup は、セーブフォルダを saveDir にした testGameID と、ほかのゲームを登録し、それぞれにセッションを 1 件ずつ入れる。
	setup := func(t *testing.T, saveDir string) *Store {
		t.Helper()
		s, _ := openTemp(t)
		ctx := context.Background()
		for _, g := range []NewGame{
			{ID: testGameID, Title: "Game", SaveFolderPath: saveDir, ExePath: "/game.exe", CreatedAt: playedAt},
			{ID: otherGameID, Title: "Other", SaveFolderPath: "/other", ExePath: "/other.exe", CreatedAt: playedAt},
		} {
			if err := s.CreateGame(ctx, g); err != nil {
				t.Fatalf("CreateGame: %v", err)
			}
		}
		for i, gameID := range []string{testGameID, otherGameID} {
			if err := s.CreateSession(ctx, metasync.Session{
				ID: fmt.Sprintf("0192d4e8-0000-7000-8000-0000000000c%d", i), GameID: gameID, PlayedAt: playedAt, DurationSec: 60,
			}); err != nil {
				t.Fatalf("CreateSession: %v", err)
			}
		}
		return s
	}
	count := func(t *testing.T, s *Store, query string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRow(query, testGameID).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	unregisterCases := []struct {
		name    string
		prepare func(t *testing.T, s *Store)
	}{
		{"8-X1 ゲーム情報・ローカル情報・プレイ履歴を消し、ほかのゲームとセーブフォルダは残す", func(*testing.T, *Store) {}},
		{"8-U1 ゲームの tombstone の記録があるゲームも同じく解除し、セーブフォルダは残す", func(t *testing.T, s *Store) {
			if err := s.RecordRemoteDeleted(context.Background(), testGameID, syncore.Tombstone{DeletedAt: playedAt, DeviceName: "Laptop"}); err != nil {
				t.Fatalf("RecordRemoteDeleted: %v", err)
			}
		}},
	}
	for _, tc := range unregisterCases {
		t.Run(tc.name, func(t *testing.T) {
			saveDir := t.TempDir()
			savePath := filepath.Join(saveDir, "slot1.sav")
			if err := os.WriteFile(savePath, []byte("save"), 0o600); err != nil {
				t.Fatalf("write save: %v", err)
			}
			s := setup(t, saveDir)
			ctx := context.Background()
			tc.prepare(t, s)

			if err := s.DeleteGame(ctx, testGameID); err != nil {
				t.Fatalf("DeleteGame: %v", err)
			}
			for _, q := range []string{
				`SELECT count(*) FROM games WHERE id = ?`,
				`SELECT count(*) FROM game_locals WHERE game_id = ?`,
				`SELECT count(*) FROM play_sessions WHERE game_id = ?`,
			} {
				if n := count(t, s, q); n != 0 {
					t.Errorf("%s = %d, want 0", q, n)
				}
			}
			ids, err := s.GameIDs(ctx)
			if err != nil {
				t.Fatalf("GameIDs: %v", err)
			}
			if diff := cmp.Diff([]string{otherGameID}, ids); diff != "" {
				t.Errorf("GameIDs (-want +got):\n%s", diff)
			}
			sessions, err := s.Sessions(ctx, otherGameID)
			if err != nil {
				t.Fatalf("Sessions: %v", err)
			}
			if len(sessions) != 1 {
				t.Errorf("ほかのゲームのセッション = %v, want 1 件", sessions)
			}
			if b, err := os.ReadFile(savePath); err != nil || string(b) != "save" {
				t.Errorf("セーブ = %q, %v, want 変わらずに残る", b, err)
			}
		})
	}

	t.Run("3章/Pull ジャーナル/ジャーナルが残るゲームの登録の解除は ErrPullInProgress で拒否する", func(t *testing.T) {
		s := setup(t, "/save")
		ctx := context.Background()
		if err := s.InsertPullOperation(ctx, "0192d4e8-0000-7000-8000-0000000000d1", testGameID,
			"/save", "/.cloudlaunch-stage-x", "/.cloudlaunch-old-x", playedAt); err != nil {
			t.Fatalf("InsertPullOperation: %v", err)
		}

		if err := s.DeleteGame(ctx, testGameID); !errors.Is(err, ErrPullInProgress) {
			t.Fatalf("DeleteGame error = %v, want ErrPullInProgress", err)
		}
		if n := count(t, s, `SELECT count(*) FROM games WHERE id = ?`); n != 1 {
			t.Errorf("games の行 = %d, want 1", n)
		}
	})

	t.Run("store/登録の解除は、別の接続の書き込みと重なっても、終わるのを待ってから書く", func(t *testing.T) {
		s := setup(t, "/save")

		if err := runWhileOtherWrites(t, s, func() error { return s.DeleteGame(context.Background(), testGameID) }); err != nil {
			t.Fatalf("DeleteGame: %v", err)
		}
		if n := count(t, s, `SELECT count(*) FROM games WHERE id = ?`); n != 0 {
			t.Errorf("games の行 = %d, want 0", n)
		}
	})

	t.Run("store/登録していないゲームの登録の解除は sql.ErrNoRows を返す", func(t *testing.T) {
		s, _ := openTemp(t)

		if err := s.DeleteGame(context.Background(), testGameID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("DeleteGame error = %v, want sql.ErrNoRows", err)
		}
	})
}
