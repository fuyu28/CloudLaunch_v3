// GUI から起動したゲームの、起動の時点の実行中の確認と、終了の待機（仕様書 8-P2〜8-P4）と、プレイ時間の計算
// （8-P5・8-P6）。起動したプロセスの終了は待たず、登録した実行ファイルが実行中かを調べ続ける（8-P3）。プレイ履歴の
// 記録は呼び出す側が行う。
package launch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"
)

const (
	checkInterval = 5 * time.Second
	minDuration   = 60 * time.Second
	// maxGap を超える間は、PC がスリープしていたとみなして数えない（8-P5）。e2e で間隔を縮めても変えない
	maxGap = 30 * time.Second
	// stoppedChecks は、終了とみなすまでに続けて実行中でない回数（8-P4）
	stoppedChecks = 2
)

var (
	// ErrGameRunning は、起動の操作をした時点でゲームが実行中だったことを表す（8-P2）。
	ErrGameRunning = errors.New("game is already running")
	ErrExeNotFound = errors.New("game executable not found")
)

// ProcessChecker は、実行ファイルのパスでゲームのプロセスが実行中かを返す。実行ファイルがなければ、fs.ErrNotExist を
// 包んだエラーを返す。
type ProcessChecker interface {
	Running(exePath string) (bool, error)
}

// Config の Now・Sleep・Logger は、nil なら time.Now・実際に待つ処理・slog.Default を使う。
type Config struct {
	Processes ProcessChecker
	// Start は、ゲームを起動して、起動したプロセスの終了を待たずに戻る。
	Start func(exePath string) error
	Now   func() time.Time
	// Sleep は、d だけ待つ。ctx が打ち切られたら、そのエラーを返す。
	Sleep  func(ctx context.Context, d time.Duration) error
	Logger *slog.Logger
	// CheckInterval は、待機の中で調べる間隔（8-P3）。0 なら 5 秒
	CheckInterval time.Duration
	// MinDuration は、記録する最短の時間（8-P6）。0 なら 60 秒
	MinDuration time.Duration
}

type Launcher struct {
	cfg Config
}

func New(cfg Config) *Launcher {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.CheckInterval == 0 {
		cfg.CheckInterval = checkInterval
	}
	if cfg.MinDuration == 0 {
		cfg.MinDuration = minDuration
	}
	return &Launcher{cfg: cfg}
}

type Play struct {
	ExePath   string
	StartedAt time.Time
}

// Check は、待機の中で 1 回調べた結果。プレイ時間（8-P5）は、Play.StartedAt とこの列から求める。
type Check struct {
	At      time.Time
	Running bool
}

// CheckStart は、Start と同じ確かめを、起動せずに行う。起動前の同期の確認（仕様書 7 章）より先に呼び、同期を選んだ後に
// 起動できないと分かることを避ける。Start は起動の直前にもう一度確かめる（8-P2）。
func (l *Launcher) CheckStart(exePath string) error {
	running, err := l.cfg.Processes.Running(exePath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %w", ErrExeNotFound, err)
	case err != nil:
		return fmt.Errorf("check game running: %w", err)
	case running:
		return ErrGameRunning
	}
	return nil
}

// Start は、実行中でないと確かめられたときだけ起動する（8-P2）。調べられないときも、アプリの外で起動したプレイを
// 途中から数えないよう、起動しない。
func (l *Launcher) Start(exePath string) (*Play, error) {
	if err := l.CheckStart(exePath); err != nil {
		return nil, err
	}
	startedAt := l.cfg.Now()
	if err := l.cfg.Start(exePath); err != nil {
		return nil, fmt.Errorf("start game: %w", err)
	}
	return &Play{ExePath: exePath, StartedAt: startedAt}, nil
}

// Wait は、終了を見つけたら、調べた結果を順に返す。ctx が打ち切られたら、終了を見つける前でも、結果を返さずに
// ctx のエラーを返す（8-P7）。onCheck は nil でなければ、調べるたびに、その時点までの PlayTime の時間を受け取る。
func (l *Launcher) Wait(ctx context.Context, p *Play, onCheck func(time.Duration)) ([]Check, error) {
	var checks []Check
	stopped := 0
	for stopped < stoppedChecks {
		if err := l.cfg.Sleep(ctx, l.cfg.CheckInterval); err != nil {
			return nil, err
		}
		running, err := l.cfg.Processes.Running(p.ExePath)
		// 調べている間に打ち切られたら、その結果で終了とせずに止まる（8-P7）
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 見つからないときは 8-P3 のとおり実行中でないとする。ほかの失敗も、続いたときに待機が終わらなくならないよう、
		// 実行中でないとする。ゲームが動いていれば、終了後の Push は syncore が断る
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			l.cfg.Logger.Warn("check game running failed", "exePath", p.ExePath, "err", err)
		}
		if err != nil {
			running = false
		}
		checks = append(checks, Check{At: l.cfg.Now(), Running: running})
		if onCheck != nil {
			// 終了の後と同じ計算を使い、途中で知らせる時間と記録する時間を食い違わせない
			d, _ := l.PlayTime(p, checks)
			onCheck(d)
		}
		if running {
			stopped = 0
		} else {
			stopped++
		}
	}
	return checks, nil
}

// PlayTime は、8-P5 の時間を秒未満を切り捨てて返し、record で 8-P6 の最短の時間に届いたかを返す。
func (l *Launcher) PlayTime(p *Play, checks []Check) (d time.Duration, record bool) {
	prev := p.StartedAt
	for _, c := range checks {
		if gap := c.At.Sub(prev); c.Running && gap <= maxGap {
			d += gap
		}
		prev = c.At
	}
	d = d.Truncate(time.Second)
	return d, d >= l.cfg.MinDuration
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
