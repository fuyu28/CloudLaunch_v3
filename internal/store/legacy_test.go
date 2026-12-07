package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fuyu28/CloudLaunch_v3/internal/legacy"
)

func TestLinkLegacySessions(t *testing.T) {
	t.Run("9-K3 途中で失敗したら DB は取り込む前のまま", func(t *testing.T) {
		s, _ := openTemp(t)
		ctx := context.Background()
		createTestGame(t, s)
		sess := legacy.Session{
			ID: "0123456789abcdef0123456789abcd01", GameID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1", GameTitle: "ゲーム",
			PlayedAt: time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), DurationSec: 60,
		}
		if _, err := s.AddLegacySessions(ctx, []legacy.Session{sess}); err != nil {
			t.Fatalf("AddLegacySessions: %v", err)
		}
		// 最後の書き込みの、旧履歴からの削除で失敗させる。通常のプレイ履歴への追加を別に確定していれば、追加が残る
		if _, err := s.db.Exec(`CREATE TRIGGER fail_delete_legacy BEFORE DELETE ON legacy_sessions BEGIN SELECT RAISE(ABORT, 'injected'); END`); err != nil {
			t.Fatalf("create trigger: %v", err)
		}

		if _, err := s.LinkLegacySessions(ctx, sess.GameID, testGameID); err == nil || !strings.Contains(err.Error(), "injected") {
			t.Fatalf("LinkLegacySessions error = %v, want 旧履歴の削除で仕込んだ失敗", err)
		}
		sessions, err := s.Sessions(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sessions: %v", err)
		}
		if len(sessions) != 0 {
			t.Errorf("Sessions = %+v, want 空", sessions)
		}
		got, err := s.LegacySessions(ctx)
		if err != nil {
			t.Fatalf("LegacySessions: %v", err)
		}
		if diff := cmp.Diff([]legacy.Session{sess}, got); diff != "" {
			t.Errorf("LegacySessions (-want +got):\n%s", diff)
		}
	})
}

func TestAddLegacySessions(t *testing.T) {
	valid := legacy.Session{
		ID: "0123456789abcdef0123456789abcd01", GameID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1", GameTitle: "ゲーム",
		PlayedAt: time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), DurationSec: 1,
	}
	invalidID := valid
	invalidID.ID = "0192d4e8-0000-7000-8000-0000000000c1"

	for _, tt := range []struct {
		name    string
		invalid legacy.Session
	}{
		{"32 桁の小文字 16 進でない ID", invalidID},
	} {
		t.Run("store/AddLegacySessions は"+tt.name+"があれば何も入れない", func(t *testing.T) {
			s, _ := openTemp(t)
			ctx := context.Background()

			if _, err := s.AddLegacySessions(ctx, []legacy.Session{valid, tt.invalid}); err == nil {
				t.Errorf("AddLegacySessions がエラーを返さなかった")
			}
			got, err := s.LegacySessions(ctx)
			if err != nil {
				t.Fatalf("LegacySessions: %v", err)
			}
			if len(got) != 0 {
				t.Errorf("LegacySessions = %v, want 空", got)
			}
		})
	}
}
