package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

const otherGameID = "0192d4e8-0000-7000-8000-000000000002"

func newTestGame(id, title, saveDir string) NewGame {
	return NewGame{ID: id, Title: title, SaveFolderPath: saveDir, ExePath: "/game.exe", CreatedAt: testCreatedAt}
}

func gameIDs(t *testing.T, s *Store) []string {
	t.Helper()
	ids, err := s.GameIDs(context.Background())
	if err != nil {
		t.Fatalf("GameIDs: %v", err)
	}
	return ids
}

// checkRegisterResult は、登録の結果が wantErr と合い、拒否したときは何も登録していないことを確かめる。
func checkRegisterResult(t *testing.T, s *Store, err, wantErr error) {
	t.Helper()
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	want := []string{testGameID, otherGameID}
	if wantErr != nil {
		want = []string{testGameID}
	}
	if diff := cmp.Diff(want, gameIDs(t, s)); diff != "" {
		t.Errorf("GameIDs (-want +got):\n%s", diff)
	}
}

func TestCreateGameDuplicates(t *testing.T) {
	tests := []struct {
		name      string
		existing  NewGame
		tombstone bool
		add       NewGame
		wantErr   error
	}{
		{
			name:     "8-R1 新しく登録するとき、同じタイトルのゲームがあれば拒否する",
			existing: newTestGame(testGameID, "Game", `C:\Games\A`),
			add:      newTestGame(otherGameID, "Game", `C:\Games\B`),
			wantErr:  ErrDuplicateTitle,
		},
		{
			name:     "8-R1 前後の空白を除いて同じタイトルなら拒否する",
			existing: newTestGame(testGameID, " Game", `C:\Games\A`),
			add:      newTestGame(otherGameID, "\u3000Game\t", `C:\Games\B`),
			wantErr:  ErrDuplicateTitle,
		},
		{
			name:     "8-R1 大文字と小文字が違うだけのタイトルは拒否しない",
			existing: newTestGame(testGameID, "Game", `C:\Games\A`),
			add:      newTestGame(otherGameID, "GAME", `C:\Games\B`),
		},
		{
			name:      "8-R1 tombstone の記録があるゲームと同じタイトルも拒否する",
			existing:  newTestGame(testGameID, "Game", `C:\Games\A`),
			tombstone: true,
			add:       newTestGame(otherGameID, "Game", `C:\Games\B`),
			wantErr:   ErrDuplicateTitle,
		},
		{
			name:     "8-R3 新しく登録するとき、同じセーブフォルダのゲームがあれば拒否する",
			existing: newTestGame(testGameID, "Game", `C:\Games\Save`),
			add:      newTestGame(otherGameID, "Other", `C:\Games\Save`),
			wantErr:  ErrDuplicateSaveFolder,
		},
		{
			name:     "8-R3 区切り・.・..・末尾の区切りと大文字小文字の違いを揃えて比べる",
			existing: newTestGame(testGameID, "Game", `C:\Games\Säve`),
			add:      newTestGame(otherGameID, "Other", ` c:/games//x/../SÄVE/./ `),
			wantErr:  ErrDuplicateSaveFolder,
		},
		{
			name:     "8-R3 共有フォルダの根元も、末尾の区切りを揃えて比べる",
			existing: newTestGame(testGameID, "Game", `\\server\share`),
			add:      newTestGame(otherGameID, "Other", `\\SERVER\share\`),
			wantErr:  ErrDuplicateSaveFolder,
		},
		{
			name:     "8-R3 一方がもう一方の中にあるだけなら拒否しない",
			existing: newTestGame(testGameID, "Game", `C:\Games\Save`),
			add:      newTestGame(otherGameID, "Other", `C:\Games\Save\Sub`),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := openTemp(t)
			ctx := context.Background()
			if err := s.CreateGame(ctx, tt.existing); err != nil {
				t.Fatalf("CreateGame: %v", err)
			}
			if tt.tombstone {
				if err := s.RecordRemoteDeleted(ctx, testGameID, syncore.Tombstone{DeletedAt: testCreatedAt, DeviceName: "PC"}); err != nil {
					t.Fatalf("RecordRemoteDeleted: %v", err)
				}
			}

			err := s.CreateGame(ctx, tt.add)
			checkRegisterResult(t, s, err, tt.wantErr)
		})
	}
}

func TestRegisterGameDuplicates(t *testing.T) {
	tests := []struct {
		name    string
		saveDir string
		wantErr error
	}{
		{
			name:    "8-R1 取り込みでは、同じタイトルのゲームがあっても拒否しない",
			saveDir: `C:\Games\B`,
		},
		{
			name:    "8-R3 取り込みでも、同じセーブフォルダのゲームがあれば拒否する",
			saveDir: `c:\games\a\`,
			wantErr: ErrDuplicateSaveFolder,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := openTemp(t)
			ctx := context.Background()
			if err := s.CreateGame(ctx, newTestGame(testGameID, "Game", `C:\Games\A`)); err != nil {
				t.Fatalf("CreateGame: %v", err)
			}

			remote := metasync.GameInfo{ID: otherGameID, Title: "Game", CreatedAt: testCreatedAt, UpdatedAt: testCreatedAt}
			err := s.RegisterGame(ctx, remote, tt.saveDir, "/game.exe")
			checkRegisterResult(t, s, err, tt.wantErr)
		})
	}
}

func TestEditGameDuplicates(t *testing.T) {
	ctx := context.Background()
	str := func(s string) *string { return &s }
	// setup は、testGameID に「Game」を、otherGameID に otherTitle を登録する。otherGameID は取り込みで登録し、同じタイトルも
	// 入れられるようにする
	setup := func(t *testing.T, otherTitle string) *Store {
		t.Helper()
		s, _ := openTemp(t)
		if err := s.CreateGame(ctx, newTestGame(testGameID, "Game", `C:\Games\A`)); err != nil {
			t.Fatalf("CreateGame: %v", err)
		}
		other := metasync.GameInfo{ID: otherGameID, Title: otherTitle, CreatedAt: testCreatedAt, UpdatedAt: testCreatedAt}
		if err := s.RegisterGame(ctx, other, `C:\Games\B`, "/other.exe"); err != nil {
			t.Fatalf("RegisterGame: %v", err)
		}
		return s
	}
	info := func(t *testing.T, s *Store) metasync.GameInfo {
		t.Helper()
		g, err := s.GameInfo(ctx, otherGameID)
		if err != nil {
			t.Fatalf("GameInfo: %v", err)
		}
		return g
	}

	t.Run("8-R2 タイトルを変えて、ほかのゲームと同じタイトルになるなら、何も書き換えずに拒否する", func(t *testing.T) {
		s := setup(t, "Other")
		beforeInfo := info(t, s)

		edit := GameEdit{Title: str(" Game "), Brand: str("Brand"), ExePath: str("/new.exe")}
		err := s.EditGame(ctx, otherGameID, edit, testCreatedAt.Add(time.Hour))
		if !errors.Is(err, ErrDuplicateTitle) {
			t.Fatalf("EditGame error = %v, want ErrDuplicateTitle", err)
		}
		if diff := cmp.Diff(beforeInfo, info(t, s)); diff != "" {
			t.Errorf("GameInfo (-before +after):\n%s", diff)
		}
		local, err := s.GameLocal(ctx, otherGameID)
		if err != nil {
			t.Fatalf("GameLocal: %v", err)
		}
		if local.ExePath != "/other.exe" {
			t.Errorf("exe = %q, want /other.exe", local.ExePath)
		}
	})

	t.Run("8-R2 前後の空白だけを変える編集は、タイトルを変えない編集として拒否しない", func(t *testing.T) {
		s := setup(t, " Game")

		if err := s.EditGame(ctx, otherGameID, GameEdit{Title: str("Game")}, testCreatedAt.Add(time.Hour)); err != nil {
			t.Fatalf("EditGame: %v", err)
		}
		if got := info(t, s).Title; got != "Game" {
			t.Errorf("title = %q, want Game", got)
		}
	})

	t.Run("8-R2 タイトルを変えない編集は、ほかのゲームと同じタイトルでも拒否しない", func(t *testing.T) {
		s := setup(t, "Game")

		now := testCreatedAt.Add(time.Hour)
		if err := s.EditGame(ctx, otherGameID, GameEdit{Title: str("Game"), Brand: str("Brand")}, now); err != nil {
			t.Fatalf("EditGame: %v", err)
		}
		want := metasync.GameInfo{ID: otherGameID, Title: "Game", Brand: "Brand", CreatedAt: testCreatedAt, UpdatedAt: now}
		if diff := cmp.Diff(want, info(t, s)); diff != "" {
			t.Errorf("GameInfo (-want +got):\n%s", diff)
		}
	})

	t.Run("8-R2 リモートの game.json の取り込みは、同じタイトルのゲームがあっても拒否しない", func(t *testing.T) {
		s := setup(t, "Other")

		remote := metasync.GameInfo{ID: otherGameID, Title: "Game", CreatedAt: testCreatedAt, UpdatedAt: testCreatedAt.Add(time.Hour)}
		replaced, err := s.ReplaceGameInfo(ctx, remote)
		if err != nil || !replaced {
			t.Fatalf("ReplaceGameInfo = %v, %v, want true, nil", replaced, err)
		}
		if diff := cmp.Diff(remote, info(t, s)); diff != "" {
			t.Errorf("GameInfo (-want +got):\n%s", diff)
		}
	})
}
