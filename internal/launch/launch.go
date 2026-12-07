// GUI から起動したゲームの、起動の時点の実行中の確認と、終了の待機（仕様書 8-P2〜8-P4）。
package launch

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

var (
	// ErrGameRunning は、起動の操作をした時点でゲームが実行中だったことを表す（8-P2）。
	ErrGameRunning = errors.New("game is already running")
	// ErrExeNotFound は、登録した実行ファイルが見つからないことを表す。
	ErrExeNotFound = errors.New("game executable not found")
)

// ProcessChecker は、実行ファイルのパスでゲームのプロセスが実行中かを返す。実行ファイルがなければ、fs.ErrNotExist を
// 包んだエラーを返す。
type ProcessChecker interface {
	Running(exePath string) (bool, error)
}

type Config struct {
	Processes ProcessChecker
	// Start は、ゲームを起動して、起動したプロセスの終了を待たずに戻る。
	Start  func(exePath string) error
	Now    func() time.Time
	Sleep  func(ctx context.Context, d time.Duration) error
	Logger *slog.Logger
}

type Launcher struct {
	cfg Config
}

func New(cfg Config) *Launcher {
	return &Launcher{cfg: cfg}
}

type Play struct {
	ExePath   string
	StartedAt time.Time
}

type Check struct {
	At      time.Time
	Running bool
}

func (l *Launcher) Start(exePath string) (*Play, error) {
	return nil, errors.New("not implemented")
}

func (l *Launcher) Wait(ctx context.Context, p *Play) ([]Check, error) {
	return nil, errors.New("not implemented")
}
