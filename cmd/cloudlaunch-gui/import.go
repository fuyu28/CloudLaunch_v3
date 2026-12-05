// リモートのゲームの取り込みの画面（仕様書 8 章「2 台目の PC での取り込み」）。リモートにつないだコアは SyncService から借り、
// 設定の保存でコアを差し替える扱いを 1 か所にまとめる。
package main

import (
	"context"
	"fmt"
	"log/slog"
)

type ImportService struct {
	sync   *SyncService
	logger *slog.Logger
}

// RemoteGamesView は、Setup か Error があれば Games を使わない。
type RemoteGamesView struct {
	// Setup は、接続情報か deviceName を用意できていないときに入り、設定画面へ移らせる
	Setup string `json:"setup"`
	Error string `json:"error"`
	// Games は gameId の順に並ぶ
	Games []RemoteGameView `json:"games"`
	// Skipped は、取り込めないゲームがあるときに入る（仕様書 8-N10）
	Skipped string `json:"skipped"`
}

type RemoteGameView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Brand     string `json:"brand"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *ImportService) RemoteGames(ctx context.Context) RemoteGamesView {
	c, setup, refused := s.sync.beginRemote()
	if setup != "" {
		return RemoteGamesView{Setup: setup}
	}
	if refused != "" {
		return RemoteGamesView{Error: refused}
	}
	defer s.sync.endRemote()

	res, err := c.meta.RemoteGames(ctx)
	if err != nil {
		s.logger.Error("list remote games failed", "err", err)
		return RemoteGamesView{Error: "リモートのゲームを読み込めませんでした: " + err.Error()}
	}
	view := RemoteGamesView{Games: make([]RemoteGameView, 0, len(res.Games))}
	for _, g := range res.Games {
		view.Games = append(view.Games, RemoteGameView{ID: g.ID, Title: g.Title, Brand: g.Brand, UpdatedAt: formatTime(g.UpdatedAt)})
	}
	if res.Skipped > 0 {
		view.Skipped = fmt.Sprintf("取り込めないゲームが %d 件あります（詳細はログ）", res.Skipped)
	}
	return view
}
