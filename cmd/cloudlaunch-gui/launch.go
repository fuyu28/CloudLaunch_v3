// ゲームの起動と終了の待機（仕様書 8-P2〜8-P4）。プレイ中のゲームは Go の側に持ち、変わるたびにイベントで画面に知らせる。
package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fuyu28/CloudLaunch_v3/internal/launch"
	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

const playingEvent = "launch:playing"

func init() {
	application.RegisterEvent[PlayingEvent](playingEvent)
}

// PlayingEvent は、プレイ中のゲームの一覧が変わるたびに、一覧全体を送る。
type PlayingEvent struct {
	Games []PlayingGame `json:"games"`
}

// PlayingGame は、画面の下の帯の 1 行。起動した順に並べる。
type PlayingGame struct {
	GameID string `json:"gameId"`
	Title  string `json:"title"`
}

// LaunchView の ExeNotFound は、実行ファイルが見つからずに起動しなかったことを表し、詳細から編集の画面へ移らせる。
type LaunchView struct {
	Error       string `json:"error"`
	ExeNotFound bool   `json:"exeNotFound"`
}

type launchGameReader interface {
	GameLocal(ctx context.Context, gameID string) (syncore.GameLocal, error)
	GameInfo(ctx context.Context, gameID string) (metasync.GameInfo, error)
}

type LaunchService struct {
	games    launchGameReader
	sync     *SyncService
	launcher *launch.Launcher
	logger   *slog.Logger
	emit     func(PlayingEvent)

	mu      sync.Mutex
	playing []PlayingGame
	closed  bool
	// stop は、終了のときに待機を打ち切る。打ち切った待機は、終了を通知しない（仕様書 8-P7）
	ctx  context.Context
	stop context.CancelFunc
	// waits は、起動の操作と待機。終了のときに、終わるのを待つ
	waits sync.WaitGroup
}

func newLaunchService(games launchGameReader, sync *SyncService, launcher *launch.Launcher, logger *slog.Logger) *LaunchService {
	ctx, stop := context.WithCancel(context.Background())
	return &LaunchService{
		games:    games,
		sync:     sync,
		launcher: launcher,
		logger:   logger,
		emit: func(e PlayingEvent) {
			application.Get().Event.Emit(playingEvent, e)
		},
		ctx:  ctx,
		stop: stop,
	}
}

// Playing は、画面を読み込み直したときに、プレイ中のゲームを読み直すのに使う。
func (l *LaunchService) Playing() []PlayingGame {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.playing)
}

// Launch は、起動できたら、終了を待たずに戻る。終了は別の goroutine で待ち、プレイ中の一覧から外してイベントで知らせる。
func (l *LaunchService) Launch(ctx context.Context, gameID string) LaunchView {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return LaunchView{Error: "終了しているところです"}
	}
	l.waits.Add(1)
	l.mu.Unlock()

	local, err := l.games.GameLocal(ctx, gameID)
	if err != nil {
		l.waits.Done()
		l.logger.Error("read game local failed", "gameId", gameID, "err", err)
		return LaunchView{Error: "ゲームの設定を読めませんでした: " + err.Error()}
	}
	title := "このゲーム"
	if g, err := l.games.GameInfo(ctx, gameID); err != nil {
		l.logger.Warn("read game title failed", "gameId", gameID, "err", err)
	} else {
		title = g.Title
	}

	// プレイ中の印は、実行中の確認と起動の前に付ける。起動の途中に確認や転送を始めさせないため
	if refused := l.sync.beginPlay(gameID); refused != "" {
		l.waits.Done()
		return LaunchView{Error: refused}
	}
	l.add(PlayingGame{GameID: gameID, Title: title})
	p, err := l.launcher.Start(local.ExePath)
	if err != nil {
		l.finish(gameID)
		l.waits.Done()
		l.logger.Error("launch failed", "gameId", gameID, "err", err)
		return explainLaunchError(err)
	}
	l.logger.Info("game launched", "gameId", gameID, "exePath", local.ExePath)
	go func() {
		defer l.waits.Done()
		defer l.finish(gameID)
		checks, err := l.launcher.Wait(l.ctx, p)
		if err != nil {
			l.logger.Info("stopped waiting for game", "gameId", gameID, "err", err)
			return
		}
		l.logger.Info("game exited", "gameId", gameID, "checks", len(checks))
	}()
	return LaunchView{}
}

func (l *LaunchService) add(g PlayingGame) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.playing = append(l.playing, g)
	l.emitLocked()
}

func (l *LaunchService) finish(gameID string) {
	l.sync.endPlay(gameID)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.playing = slices.DeleteFunc(l.playing, func(g PlayingGame) bool { return g.GameID == gameID })
	l.emitLocked()
}

// emitLocked は、一覧を変えた順にイベントが届くよう、ロックの中で送る。
func (l *LaunchService) emitLocked() {
	l.emit(PlayingEvent{Games: slices.Clone(l.playing)})
}

// ServiceShutdown は、待機を打ち切り、起動の操作と待機が終わるまで待つ。
func (l *LaunchService) ServiceShutdown() error {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.stop()
	l.waits.Wait()
	return nil
}

func explainLaunchError(err error) LaunchView {
	switch {
	case errors.Is(err, launch.ErrGameRunning):
		return LaunchView{Error: "ゲームはすでに実行中です。終了してから起動してください"}
	case errors.Is(err, launch.ErrExeNotFound):
		return LaunchView{Error: "登録した実行ファイルが見つかりません。ゲームの実行ファイルのパスを直してください", ExeNotFound: true}
	}
	return LaunchView{Error: "起動できませんでした: " + err.Error()}
}
