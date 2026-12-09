package launch_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fuyu28/CloudLaunch_v3/internal/launch"
)

const exePath = `C:\Games\Foo\foo.exe`

var t0 = time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)

type result struct {
	running bool
	err     error
}

// fakeProcesses は、Running が呼ばれるたびに results を先頭から返す。使い切ったら、実行中ではないと返す。
// onCall は、n 回目（1 から数える）の呼び出しの後に呼ばれる。
type fakeProcesses struct {
	results []result
	calls   int
	paths   []string
	onCall  func(n int)
}

func (f *fakeProcesses) Running(exePath string) (bool, error) {
	f.paths = append(f.paths, exePath)
	f.calls++
	r := result{}
	if f.calls <= len(f.results) {
		r = f.results[f.calls-1]
	}
	if f.onCall != nil {
		f.onCall(f.calls)
	}
	return r.running, r.err
}

// fakeClock は、Sleep で時刻を進める。
type fakeClock struct {
	now    time.Time
	sleeps []time.Duration
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	return nil
}

type env struct {
	procs   *fakeProcesses
	clock   *fakeClock
	started []string
	l       *launch.Launcher
}

func newEnv(results []result, startErr error) *env {
	return newEnvWith(results, startErr, launch.Config{})
}

// newEnvWith は、cfg の CheckInterval と MinDuration を使い、ほかの項目を偽物で埋める。
func newEnvWith(results []result, startErr error, cfg launch.Config) *env {
	e := &env{procs: &fakeProcesses{results: results}, clock: &fakeClock{now: t0}}
	cfg.Processes = e.procs
	cfg.Start = func(exePath string) error {
		e.started = append(e.started, exePath)
		return startErr
	}
	cfg.Now = e.clock.Now
	cfg.Sleep = e.clock.Sleep
	e.l = launch.New(cfg)
	return e
}

func notFound() error {
	return fmt.Errorf("stat game executable: %w", fs.ErrNotExist)
}

func TestStart(t *testing.T) {
	t.Run("8-P2 起動の操作をした時点で実行中なら、起動せずにエラーを返す", func(t *testing.T) {
		e := newEnv([]result{{running: true}}, nil)
		p, err := e.l.Start(exePath)
		if !errors.Is(err, launch.ErrGameRunning) {
			t.Fatalf("Start = %v, %v, want ErrGameRunning", p, err)
		}
		if len(e.started) != 0 {
			t.Errorf("started = %v, want none", e.started)
		}
	})

	t.Run("8-P2 起動の操作をした時点で実行中かを調べられなければ、起動せずにエラーを返す", func(t *testing.T) {
		e := newEnv([]result{{err: errors.New("list processes failed")}}, nil)
		if p, err := e.l.Start(exePath); err == nil {
			t.Fatalf("Start = %v, nil, want an error", p)
		}
		if len(e.started) != 0 {
			t.Errorf("started = %v, want none", e.started)
		}
	})

	t.Run("7章/起動/実行ファイルが見つからなければ、起動せずにエラーを返す", func(t *testing.T) {
		e := newEnv([]result{{err: notFound()}}, nil)
		p, err := e.l.Start(exePath)
		if !errors.Is(err, launch.ErrExeNotFound) {
			t.Fatalf("Start = %v, %v, want ErrExeNotFound", p, err)
		}
		if len(e.started) != 0 {
			t.Errorf("started = %v, want none", e.started)
		}
	})

	t.Run("7章/起動/起動に失敗したら、待機に入らずにエラーを返す", func(t *testing.T) {
		startErr := errors.New("start failed")
		e := newEnv(nil, startErr)
		p, err := e.l.Start(exePath)
		if !errors.Is(err, startErr) || p != nil {
			t.Fatalf("Start = %v, %v, want nil, %v", p, err, startErr)
		}
		if diff := cmp.Diff([]string{exePath}, e.started); diff != "" {
			t.Errorf("started (-want +got):\n%s", diff)
		}
		// 起動の前の 1 回だけ調べ、待機の確認をしない
		if e.procs.calls != 1 {
			t.Errorf("Running calls = %d, want 1", e.procs.calls)
		}
	})
}

func TestCheckStart(t *testing.T) {
	tests := []struct {
		name    string
		result  result
		want    error
		wantErr bool
	}{
		{
			name:   "8-P2 起動前の同期の確認より先に、実行中なら起動できないことを返す",
			result: result{running: true},
			want:   launch.ErrGameRunning,
		},
		{
			name:    "8-P2 起動前の同期の確認より先に、実行中かを調べられなければ起動できないことを返す",
			result:  result{err: errors.New("list processes failed")},
			wantErr: true,
		},
		{
			name:   "7章/起動/起動前の同期の確認より先に、実行ファイルが見つからなければ起動できないことを返す",
			result: result{err: notFound()},
			want:   launch.ErrExeNotFound,
		},
		{
			name:   "7章/起動/起動前の同期の確認より先に、実行中でなければ起動できることを返す",
			result: result{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv([]result{tt.result}, nil)
			err := e.l.CheckStart(exePath)
			switch {
			case tt.want != nil && !errors.Is(err, tt.want):
				t.Errorf("CheckStart = %v, want %v", err, tt.want)
			case tt.wantErr && err == nil:
				t.Error("CheckStart = nil, want an error")
			case tt.want == nil && !tt.wantErr && err != nil:
				t.Errorf("CheckStart = %v, want nil", err)
			}
			// 確かめるだけで、起動しない
			if len(e.started) != 0 {
				t.Errorf("started = %v, want none", e.started)
			}
		})
	}
}

func TestWait(t *testing.T) {
	sec := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Second) }
	tests := []struct {
		name string
		// results は、起動の前の確認（実行中でない）に続く、待機の確認の結果
		results []result
		want    []launch.Check
	}{
		{
			name:    "8-P3 起動した後、5 秒ごとに実行中かを調べる",
			results: []result{{running: true}, {running: true}, {}, {}},
			want:    []launch.Check{{At: sec(5), Running: true}, {At: sec(10), Running: true}, {At: sec(15)}, {At: sec(20)}},
		},
		{
			name: "8-P3 起動したプロセスが終わっても、実行ファイルが動いていれば待ち続ける",
			// 偽の Start はすぐ戻るので、起動したプロセスは起動した時点で終わっている
			results: []result{{running: true}, {running: true}, {running: true}, {}, {}},
			want: []launch.Check{
				{At: sec(5), Running: true}, {At: sec(10), Running: true}, {At: sec(15), Running: true}, {At: sec(20)}, {At: sec(25)},
			},
		},
		{
			name:    "8-P3 調べたときに実行ファイルが見つからなければ、実行中ではないとして扱う",
			results: []result{{running: true}, {err: notFound()}, {err: notFound()}},
			want:    []launch.Check{{At: sec(5), Running: true}, {At: sec(10)}, {At: sec(15)}},
		},
		{
			name:    "8-P3 調べたときにエラーなら、実行中ではないとして扱う",
			results: []result{{running: true}, {err: errors.New("list processes failed")}, {}},
			want:    []launch.Check{{At: sec(5), Running: true}, {At: sec(10)}, {At: sec(15)}},
		},
		{
			name:    "8-P4 続けて 2 回実行中でなければ、終了とする",
			results: []result{{}, {}, {running: true}},
			want:    []launch.Check{{At: sec(5)}, {At: sec(10)}},
		},
		{
			name:    "8-P4 1 回だけ実行中でなく、次に実行中なら、終了としない",
			results: []result{{running: true}, {}, {running: true}, {}, {}},
			want:    []launch.Check{{At: sec(5), Running: true}, {At: sec(10)}, {At: sec(15), Running: true}, {At: sec(20)}, {At: sec(25)}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(append([]result{{}}, tt.results...), nil)
			p, err := e.l.Start(exePath)
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			got, err := e.l.Wait(context.Background(), p, nil)
			if err != nil {
				t.Fatalf("Wait: %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("checks (-want +got):\n%s", diff)
			}
			for i, d := range e.clock.sleeps {
				if d != 5*time.Second {
					t.Errorf("sleeps[%d] = %v, want 5s", i, d)
				}
			}
			for i, path := range e.procs.paths {
				if path != exePath {
					t.Errorf("Running paths[%d] = %q, want %q", i, path, exePath)
				}
			}
		})
	}

	t.Run("7章/起動/起動した時刻と調べた時刻を順に返す", func(t *testing.T) {
		e := newEnv([]result{{}, {running: true}, {}, {}}, nil)
		p, err := e.l.Start(exePath)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if !p.StartedAt.Equal(t0) {
			t.Errorf("StartedAt = %v, want %v", p.StartedAt, t0)
		}
		got, err := e.l.Wait(context.Background(), p, nil)
		if err != nil {
			t.Fatalf("Wait: %v", err)
		}
		want := []launch.Check{{At: sec(5), Running: true}, {At: sec(10)}, {At: sec(15)}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("checks (-want +got):\n%s", diff)
		}
	})

	t.Run("8-P7 終了を見つける前に打ち切られたら、終了を通知せずに止まる", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		// 実行中であり続け、待機の 2 回目の確認の後に打ち切る
		e := newEnv([]result{{}, {running: true}, {running: true}, {running: true}}, nil)
		e.procs.onCall = func(n int) {
			if n == 3 {
				cancel()
			}
		}
		p, err := e.l.Start(exePath)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		got, err := e.l.Wait(ctx, p, nil)
		if !errors.Is(err, context.Canceled) || got != nil {
			t.Fatalf("Wait = %v, %v, want nil, context.Canceled", got, err)
		}
		if e.procs.calls != 3 {
			t.Errorf("Running calls = %d, want 3", e.procs.calls)
		}
	})

	t.Run("8-P7 最後の確認の途中で打ち切られたら、終了を通知せずに止まる", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		// 待機の 1 回目は実行中でなく、2 回目の確認の途中で打ち切られて、実行中でないと返る
		e := newEnv([]result{{}, {}, {}}, nil)
		e.procs.onCall = func(n int) {
			if n == 3 {
				cancel()
			}
		}
		p, err := e.l.Start(exePath)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		got, err := e.l.Wait(ctx, p, nil)
		if !errors.Is(err, context.Canceled) || got != nil {
			t.Fatalf("Wait = %v, %v, want nil, context.Canceled", got, err)
		}
	})

	t.Run("8-P5 調べるたびに、その時点の時間を知らせる", func(t *testing.T) {
		e := newEnv([]result{{}, {running: true}, {running: true}, {}, {}}, nil)
		p, err := e.l.Start(exePath)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		var got []time.Duration
		if _, err := e.l.Wait(context.Background(), p, func(d time.Duration) { got = append(got, d) }); err != nil {
			t.Fatalf("Wait: %v", err)
		}
		want := []time.Duration{5 * time.Second, 10 * time.Second, 10 * time.Second, 10 * time.Second}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("notified (-want +got):\n%s", diff)
		}
	})
}

func TestPlayTime(t *testing.T) {
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	s := time.Second
	tests := []struct {
		name       string
		checks     []launch.Check
		want       time.Duration
		wantRecord bool
	}{
		{
			name: "8-P5 隣り合う時刻の間のうち、後の時刻に実行中のものだけを足す",
			// 0〜5 と 10〜15 だけを足す。5〜10 は後の時刻（10）に実行中でない
			checks: []launch.Check{
				{At: at(5 * s), Running: true}, {At: at(10 * s)}, {At: at(15 * s), Running: true}, {At: at(20 * s)}, {At: at(25 * s)},
			},
			want: 10 * s,
		},
		{
			name: "8-P5 間が 30 秒を超えたものは足さない",
			// 0〜30 の 30 秒は足し、30〜61 の 31 秒は足さない
			checks: []launch.Check{
				{At: at(30 * s), Running: true}, {At: at(61 * s), Running: true}, {At: at(66 * s)}, {At: at(71 * s)},
			},
			want: 30 * s,
		},
		{
			name: "8-P5 秒未満は切り捨てる",
			// 間ごとに切り捨てると 2 + 2 = 4 秒になる。足してから切り捨てて 5.4 → 5 秒
			checks: []launch.Check{
				{At: at(2700 * time.Millisecond), Running: true}, {At: at(5400 * time.Millisecond), Running: true},
				{At: at(8 * s)}, {At: at(10 * s)},
			},
			want: 5 * s,
		},
		{
			name: "8-P6 60 秒未満なら記録しない",
			checks: []launch.Check{
				{At: at(30 * s), Running: true}, {At: at(59 * s), Running: true}, {At: at(64 * s)}, {At: at(69 * s)},
			},
			want: 59 * s,
		},
		{
			name: "8-P6 60 秒ちょうどなら記録する",
			checks: []launch.Check{
				{At: at(30 * s), Running: true}, {At: at(60 * s), Running: true}, {At: at(65 * s)}, {At: at(70 * s)},
			},
			want:       60 * s,
			wantRecord: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(nil, nil)
			got, record := e.l.PlayTime(&launch.Play{ExePath: exePath, StartedAt: t0}, tt.checks)
			if got != tt.want || record != tt.wantRecord {
				t.Errorf("PlayTime = %v, %v, want %v, %v", got, record, tt.want, tt.wantRecord)
			}
		})
	}
}

func TestConfig(t *testing.T) {
	t.Run("8章/プレイ時間の計測/調べる間隔と記録する最短の時間を Config で変えられる", func(t *testing.T) {
		results := []result{{}, {running: true}, {running: true}, {running: true}, {}, {}}
		e := newEnvWith(results, nil, launch.Config{CheckInterval: time.Second, MinDuration: 3 * time.Second})
		p, err := e.l.Start(exePath)
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		checks, err := e.l.Wait(context.Background(), p, nil)
		if err != nil {
			t.Fatalf("Wait: %v", err)
		}
		want := []time.Duration{time.Second, time.Second, time.Second, time.Second, time.Second}
		if diff := cmp.Diff(want, e.clock.sleeps); diff != "" {
			t.Errorf("sleeps (-want +got):\n%s", diff)
		}
		if d, record := e.l.PlayTime(p, checks); d != 3*time.Second || !record {
			t.Errorf("PlayTime = %v, %v, want 3s, true", d, record)
		}
	})
}
