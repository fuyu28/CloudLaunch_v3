// 一覧の画面に出すデータの組み立て。表示の文言も Go で決め、Svelte は受け取ったものを出すだけにする。
package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/store"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

// HomeService は Wails のサービスとして、フロントから呼ばれる。
type HomeService struct {
	store *store.Store
	sync  *SyncService
	// images は、画像のキャッシュの置き場所だけを使う
	images *metasync.Core
	banner string
	logger *slog.Logger
}

type HomeView struct {
	Games []GameCard `json:"games"`
	// Banner は、空でなければ画面の上の帯に出す
	Banner string `json:"banner"`
	// SettingsNotice は、空でなければ、設定画面へ移るボタンと一緒に画面の上の帯に出す
	SettingsNotice string `json:"settingsNotice"`
}

type GameCard struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Brand は、未設定なら空
	Brand string `json:"brand"`
	// ImageURL は、キャッシュに画像があるときだけ入る
	ImageURL string `json:"imageUrl"`
	// PlaySummary は、詳細に出す総プレイ時間と最終プレイ。ホームのカードには出さない
	PlaySummary string `json:"playSummary"`
}

func (h *HomeService) Load(ctx context.Context) (HomeView, error) {
	games, err := h.store.ListGames(ctx)
	if err != nil {
		return HomeView{}, err
	}
	cards := make([]GameCard, 0, len(games))
	for _, g := range games {
		// プレイ履歴を読めなくても、一覧と同期の操作は出せるので、そのゲームの表示だけを失敗にする
		summary := "プレイ時間を読めませんでした"
		if sessions, err := h.store.Sessions(ctx, g.ID); err != nil {
			h.logger.Error("read play sessions failed", "gameId", g.ID, "err", err)
		} else {
			summary = playSummary(sessions)
		}
		cards = append(cards, GameCard{
			ID: g.ID, Title: g.Title, Brand: g.Brand, ImageURL: imageURL(h.images, g.ImageSha256), PlaySummary: summary,
		})
	}
	return HomeView{Games: cards, Banner: h.banner, SettingsNotice: h.sync.settingsNotice()}, nil
}

// recoverBanner は、起動時の復旧が終わらなかったときに帯に出す文言を返す。失敗した行はジャーナルに残り、次の起動で
// 復旧し直す。それまでの Pull はジャーナルの書き込み（仕様書 6-L3）で失敗するので、ここでは同期を止めない。
func recoverBanner(err error, logPath string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, syncore.ErrSyncInProgress):
		return "別の同期が実行中だったので、起動時の復旧をしていません。同期が終わってから起動し直してください"
	default:
		return "起動時の復旧に失敗したゲームがあります。詳しくはログ（" + logPath + "）を見てください"
	}
}
