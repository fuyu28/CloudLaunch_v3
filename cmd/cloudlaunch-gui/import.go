// リモートのゲームの取り込みの画面（仕様書 8 章「2 台目の PC での取り込み」）。リモートにつないだコアは SyncService から借り、
// 設定の保存でコアを差し替える扱いを 1 か所にまとめる。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/fuyu28/CloudLaunch_v3/internal/legacy"
	"github.com/fuyu28/CloudLaunch_v3/internal/store"
)

type ImportService struct {
	sync   *SyncService
	store  *store.Store
	logger *slog.Logger
}

// ImportRow は、取り込むゲームごとに入力の段階で入れた値。
type ImportRow struct {
	GameID         string `json:"gameId"`
	SaveFolderPath string `json:"saveFolderPath"`
	ExePath        string `json:"exePath"`
}

type ImportCheck struct {
	SaveFolder FieldCheck `json:"saveFolder"`
	Exe        FieldCheck `json:"exe"`
}

func (c ImportCheck) ok() bool { return c.SaveFolder.Error == "" && c.Exe.Error == "" }

// ImportView は、まとめての取り込みの結果。Results が nil なら何も取り込んでおらず、Checks か Error に理由が入る。Checks と
// Results は、渡した行と同じ順に並ぶ。
type ImportView struct {
	Checks  []ImportCheck      `json:"checks"`
	Error   string             `json:"error"`
	Results []ImportResultView `json:"results"`
}

// ImportResultView は、1 ゲームの取り込みの結果。Imported が false なら Error に理由が入る。
type ImportResultView struct {
	GameID   string `json:"gameId"`
	Imported bool   `json:"imported"`
	Status   string `json:"status"`
	Error    string `json:"error"`
	// Legacy は、未紐付けの旧履歴があるときだけ入る（仕様書 9-K4）
	Legacy *LegacyView `json:"legacy"`
	// Warning は、取り込めたが、旧履歴と照合できなかったときに入る
	Warning string `json:"warning"`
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	id, c, setup, refused := s.sync.beginRemoteRead(cancel)
	if setup != "" {
		return RemoteGamesView{Setup: setup}
	}
	if refused != "" {
		return RemoteGamesView{Error: refused}
	}
	defer s.sync.endRemoteRead(id)

	res, err := c.meta.RemoteGames(ctx)
	if errors.Is(err, context.Canceled) {
		// 画面を離れたか、設定の保存か終了で打ち切った。画面を離れたなら、返しても誰も見ない
		return RemoteGamesView{Error: "読み込みを打ち切りました。もう一度読み込んでください"}
	}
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

// CheckRow は、登録の画面と同じ検査をする。
func (s *ImportService) CheckRow(row ImportRow) ImportCheck {
	c, _ := checkImportRow(row)
	return c
}

func checkImportRow(row ImportRow) (ImportCheck, ImportRow) {
	r := ImportRow{GameID: row.GameID, SaveFolderPath: cleanPath(row.SaveFolderPath), ExePath: cleanPath(row.ExePath)}
	return ImportCheck{SaveFolder: checkSaveFolder(r.SaveFolderPath), Exe: checkExe(r.ExePath)}, r
}

// Import は、全行を先に検査し、1 行でもエラーがあれば何も取り込まない。通れば 1 ゲームずつ順に取り込み、旧履歴と照合する。
// 失敗したゲームがあっても残りは続ける。登録の直前の読み直し（仕様書 8-N12）で止まったゲームは、同じ入力で押し直しても
// 取り込めないので、ほかのゲームを巻き添えにしない。
func (s *ImportService) Import(ctx context.Context, rows []ImportRow) ImportView {
	// 画面の再読み込みなどで呼び出しが取り消されても、取り込みと照合を途中で止めない。登録できたのに失敗と出さないため。
	// 終了のときだけ、beginImport に渡した cancel で打ち切る
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	checks := make([]ImportCheck, len(rows))
	cleaned := make([]ImportRow, len(rows))
	ok := true
	for i, row := range rows {
		checks[i], cleaned[i] = checkImportRow(row)
		ok = ok && checks[i].ok()
	}
	if !ok {
		return ImportView{Checks: checks}
	}
	id, c, refused := s.sync.beginImport(cancel)
	if refused != "" {
		return ImportView{Checks: checks, Error: refused}
	}
	defer s.sync.endImport(id)

	results := make([]ImportResultView, 0, len(rows))
	for _, row := range cleaned {
		results = append(results, s.importOne(ctx, c, row))
	}
	return ImportView{Checks: checks, Results: results}
}

func (s *ImportService) importOne(ctx context.Context, c cores, row ImportRow) ImportResultView {
	v := ImportResultView{GameID: row.GameID}
	if ctx.Err() != nil {
		v.Error = "取り込めませんでした: 終了しているところです"
		return v
	}
	g, err := c.meta.ImportGame(ctx, row.GameID, row.SaveFolderPath, row.ExePath)
	if err != nil {
		s.logger.Error("import game failed", "gameId", row.GameID, "err", err)
		v.Error = "取り込めませんでした: " + err.Error()
		return v
	}
	v.Imported = true
	v.Status = "取り込みました"
	// 読み直した game.json のタイトルで照合する
	m, err := legacy.Match(ctx, s.store, g.Title)
	if err != nil {
		s.logger.Error("match legacy sessions failed", "gameId", g.ID, "err", err)
		v.Warning = "ゲームは取り込みましたが、旧版のプレイ履歴との照合に失敗しました: " + err.Error()
		return v
	}
	v.Legacy = legacyView(m)
	return v
}
