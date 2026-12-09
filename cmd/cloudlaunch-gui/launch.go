// ゲームの起動と終了の待機（仕様書 8-P2〜8-P4）、プレイ履歴の記録（8-P5〜8-P8）と、起動前・終了後の確認（7 章）。起動の
// 操作から終了後の確認までの状態は Go の側に持ち、変わるたびにイベントで画面に知らせる。
package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fuyu28/CloudLaunch_v3/internal/launch"
	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

const (
	launchEvent = "launch:games"
	exitedEvent = "launch:exited"

	skipPullWarning     = "同期せずに起動しました。終了後は競合になります"
	skipConflictWarning = "同期せずに起動しました。終了後も競合のままです"
	uncheckedWarning    = "同期を確かめられずに起動しました"
)

func init() {
	application.RegisterEvent[LaunchEvent](launchEvent)
	application.RegisterEvent[ExitedEvent](exitedEvent)
}

// LaunchEvent は、起動の操作から終了後の確認までの間のゲームの一覧が変わるたびに、一覧全体を送る。
type LaunchEvent struct {
	Games []LaunchGame `json:"games"`
}

type LaunchPhase string

const (
	// LaunchChecking は、起動前か終了後の確認の途中と、起動前の転送の途中
	LaunchChecking LaunchPhase = "checking"
	// LaunchWaiting は、起動前の確認ダイアログの返事を待つ間
	LaunchWaiting LaunchPhase = "waiting"
	LaunchPlaying LaunchPhase = "playing"
)

// LaunchGame は、起動の操作をした順に並べる。画面の下の帯には、Phase がプレイ中の行だけを出す。
type LaunchGame struct {
	GameID string      `json:"gameId"`
	Title  string      `json:"title"`
	Phase  LaunchPhase `json:"phase"`
	// Warning は、同期せずに起動したか、同期を確かめられずに起動したときに、帯のプレイ中の行に添える
	Warning string `json:"warning"`
	// Elapsed は、プレイ中のその時点までのプレイ時間（8-P5）で、帯のプレイ中の行に出す
	Elapsed string `json:"elapsed"`
	// skipWarning は、返事を待つ間に「同期せずに起動」を選ばれたときの Warning
	skipWarning string
}

// ExitedEvent は、終了後の確認が終わったときに送る。Confirm は、判定が Push で、確認ダイアログを確かめの段階から開く
// ことを表す（仕様書 7 章）。
type ExitedEvent struct {
	GameID  string    `json:"gameId"`
	Title   string    `json:"title"`
	View    CheckView `json:"view"`
	Confirm bool      `json:"confirm"`
	// RecordError は、プレイ履歴を記録できなかったときに、ホームの上の帯に出す
	RecordError string `json:"recordError"`
}

// LaunchView の ExeNotFound は、実行ファイルが見つからずに起動しなかったことを表し、詳細から編集の画面へ移らせる。
type LaunchView struct {
	Error       string `json:"error"`
	ExeNotFound bool   `json:"exeNotFound"`
	// Check と Transfer は、起動前の確認と転送の結果で、カードの判定に出す。しなかったときは nil
	Check    *CheckView    `json:"check"`
	Transfer *TransferView `json:"transfer"`
	// Dialog は、判定が Pull か競合のときの、起動前の確認ダイアログ。返事を待つ間は起動せず、SyncAndLaunch・
	// LaunchUnsynced・Abort のどれかで返事を受ける。確かめの段階の操作の名前は「〜して起動」にしてある
	Dialog *DialogView `json:"dialog"`
	// ConfirmFirst は、Dialog を、おすすめの側の確かめの段階から開くことを表す（判定が Pull のとき）
	ConfirmFirst bool `json:"confirmFirst"`
}

type launchStore interface {
	GameLocal(ctx context.Context, gameID string) (syncore.GameLocal, error)
	CreateSession(ctx context.Context, sess metasync.Session) error
}

type LaunchService struct {
	locals     launchStore
	sync       *SyncService
	launcher   *launch.Launcher
	logger     *slog.Logger
	emit       func(LaunchEvent)
	emitExited func(ExitedEvent)
	// front は、終了後の確認ダイアログを出すときに、ゲームの後ろにあるアプリのウィンドウを前に出す
	front func()

	mu      sync.Mutex
	entries []LaunchGame
	closed  bool
	// stop は、終了のときに待機と終了後の確認を打ち切る。打ち切った待機は、終了を通知しない（仕様書 8-P7）
	ctx  context.Context
	stop context.CancelFunc
	// waits は、起動のための DB の読み込みと、待機と終了後の確認。終了のときに、終わるのを待つ
	waits sync.WaitGroup
}

func newLaunchService(games launchStore, sync *SyncService, launcher *launch.Launcher, logger *slog.Logger) *LaunchService {
	ctx, stop := context.WithCancel(context.Background())
	return &LaunchService{
		locals:   games,
		sync:     sync,
		launcher: launcher,
		logger:   logger,
		emit: func(e LaunchEvent) {
			application.Get().Event.Emit(launchEvent, e)
		},
		emitExited: func(e ExitedEvent) {
			application.Get().Event.Emit(exitedEvent, e)
		},
		front: func() {},
		ctx:   ctx,
		stop:  stop,
	}
}

// Games は、画面を読み込み直したときに、起動の操作から終了後の確認までの間のゲームを読み直すのに使う。
func (l *LaunchService) Games() []LaunchGame {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.entries)
}

// Launch は、起動前の確認（仕様書 7 章）をしてから起動する。判定が Pull か競合なら、起動せずに確認ダイアログを返す。
// 確かめられなかったときは、起動を続け、帯の行に警告を添える。起動できたら、終了を待たずに戻る。
func (l *LaunchService) Launch(ctx context.Context, gameID string) LaunchView {
	if refused := l.reserve(gameID); refused != "" {
		return LaunchView{Error: refused}
	}
	// 実行中と実行ファイルがないことは、同期の確認より先に伝える。確認ダイアログで同期を選んだ後に起動できないと分かると、
	// 同期だけして起動しないことになる
	local, _, refused := l.readGame(ctx, gameID)
	if refused != "" {
		l.drop(gameID)
		return LaunchView{Error: refused}
	}
	if err := l.launcher.CheckStart(local.ExePath); err != nil {
		l.drop(gameID)
		l.logger.Info("launch refused", "gameId", gameID, "err", err)
		return explainLaunchError(err)
	}
	v, refused := l.sync.checkBeforeLaunch(ctx, gameID)
	if refused != "" {
		l.drop(gameID)
		return LaunchView{Error: refused}
	}
	if v.Superseded {
		// 終了の処理か、呼び出しの取り消しで、確認が打ち切られた
		l.drop(gameID)
		return LaunchView{Error: "確認が打ち切られたので、起動しませんでした"}
	}
	if v.Dialog != nil && (v.Badge.Kind == BadgeDownload || v.Badge.Kind == BadgeConflict) {
		skip := skipPullWarning
		if v.Badge.Kind == BadgeConflict {
			skip = skipConflictWarning
		}
		l.setPhase(gameID, LaunchWaiting, skip)
		return LaunchView{Check: &v, Dialog: launchDialog(*v.Dialog), ConfirmFirst: v.Badge.Kind == BadgeDownload}
	}
	// リモートで削除されていても、ローカルのセーブで遊ぶことは妨げないので、警告せずに起動する
	warning := ""
	if v.Error != "" && v.Badge.Kind != BadgeDeleted {
		warning = uncheckedWarning
	}
	lv := l.start(ctx, gameID, warning)
	lv.Check = &v
	return lv
}

// SyncAndLaunch は、起動前の確認ダイアログで承認された転送をしてから起動する。転送が失敗したかキャンセルされたら、
// 起動しない（仕様書 7 章「見送り・オフライン」）。
func (l *LaunchService) SyncAndLaunch(ctx context.Context, gameID, token string, direction TransferDirection) LaunchView {
	if _, refused := l.answer(gameID); refused != "" {
		return LaunchView{Error: refused}
	}
	tv := l.sync.Transfer(ctx, gameID, token, direction)
	if tv.Error != "" {
		l.drop(gameID)
		return LaunchView{Error: "同期できなかったので、起動しませんでした", Transfer: &tv}
	}
	lv := l.start(ctx, gameID, "")
	lv.Transfer = &tv
	return lv
}

// LaunchUnsynced は、起動前の確認ダイアログで「同期せずに起動」を選ばれたときに、同期せずに起動し、帯の行に警告を添える。
func (l *LaunchService) LaunchUnsynced(ctx context.Context, gameID string) LaunchView {
	warning, refused := l.answer(gameID)
	if refused != "" {
		return LaunchView{Error: refused}
	}
	return l.start(ctx, gameID, warning)
}

// Abort は、起動前の確認ダイアログが閉じられたときに、起動を取りやめる。返事を待っていなければ何もしない。
func (l *LaunchService) Abort(gameID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := l.indexLocked(gameID); i >= 0 && l.entries[i].Phase == LaunchWaiting {
		l.dropLocked(gameID)
	}
}

// reserve は、同じゲームの起動の操作を重ねて受け付けない。返事を待つ間のゲームは受け付け直す。画面を読み込み直すと、
// 確認ダイアログが消えて Abort が届かず、起動できないまま残るため。
func (l *LaunchService) reserve(gameID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return "終了しているところです"
	}
	i := l.indexLocked(gameID)
	switch {
	case i < 0:
		l.entries = append(l.entries, LaunchGame{GameID: gameID, Phase: LaunchChecking})
	case l.entries[i].Phase == LaunchWaiting:
		l.entries[i].Phase = LaunchChecking
	default:
		return "起動しているところです"
	}
	l.emitLocked()
	return ""
}

// answer は、返事を待つ間のゲームだけを受け付け、確認中に戻す。返事を重ねて受け付けないため。
func (l *LaunchService) answer(gameID string) (skipWarning, refused string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := l.indexLocked(gameID)
	if i < 0 || l.entries[i].Phase != LaunchWaiting {
		return "", "起動の確認が終わっています。もう一度起動してください"
	}
	l.entries[i].Phase = LaunchChecking
	l.emitLocked()
	return l.entries[i].skipWarning, ""
}

func (l *LaunchService) setPhase(gameID string, phase LaunchPhase, skipWarning string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := l.indexLocked(gameID); i >= 0 {
		l.entries[i].Phase = phase
		l.entries[i].skipWarning = skipWarning
		l.emitLocked()
	}
}

func (l *LaunchService) drop(gameID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dropLocked(gameID)
}

// dropLocked は、起動前の確認の plan を、全ゲームの確認で置き換えられるように戻す。起動を取りやめたときと、起動前の確認の
// 後に起動できなかったときに、そのゲームが全ゲームの確認から外れ続けないため。
func (l *LaunchService) dropLocked(gameID string) {
	if i := l.indexLocked(gameID); i >= 0 {
		l.entries = slices.Delete(l.entries, i, i+1)
		l.emitLocked()
	}
	l.sync.releaseLaunch(gameID)
}

func (l *LaunchService) indexLocked(gameID string) int {
	return slices.IndexFunc(l.entries, func(g LaunchGame) bool { return g.GameID == gameID })
}

// start は、起動して、終了を別の goroutine で待つ。終了を見つけたら、終了後の確認をする。
func (l *LaunchService) start(ctx context.Context, gameID, warning string) LaunchView {
	// SyncService のプレイ中の印は、実行ファイルのパスを読む前に付ける。起動の途中に確認や転送を始めさせないためと、読んだ後に
	// 編集で実行ファイルを変えさせず、起動して待つ exe と DB の exe をずらさないため。帯には、起動できてから出す。実行中で
	// 断ったときや、UAC の確認を取りやめたときに、プレイ中と出さないため
	if refused := l.sync.beginPlay(gameID); refused != "" {
		l.drop(gameID)
		return LaunchView{Error: refused}
	}
	local, title, refused := l.readGame(ctx, gameID)
	if refused != "" {
		l.sync.endPlay(gameID)
		l.drop(gameID)
		return LaunchView{Error: refused}
	}
	// Start は UAC の確認の間も戻らないので、終了のときに待つ waits に数えない。数えると、確認を出したままアプリを閉じたときに、
	// 終了の処理が確認に答えるまで止まる
	p, err := l.launcher.Start(local.ExePath)
	if err != nil {
		l.sync.endPlay(gameID)
		l.drop(gameID)
		l.logger.Error("launch failed", "gameId", gameID, "err", err)
		return explainLaunchError(err)
	}
	l.logger.Info("game launched", "gameId", gameID, "exePath", local.ExePath, "warning", warning)

	l.mu.Lock()
	defer l.mu.Unlock()
	i := l.indexLocked(gameID)
	if l.closed || i < 0 {
		// 起動の途中にアプリを閉じ始めたので、待たない（8-P7）
		l.sync.endPlay(gameID)
		l.dropLocked(gameID)
		return LaunchView{}
	}
	l.entries[i] = LaunchGame{GameID: gameID, Title: title, Phase: LaunchPlaying, Warning: warning, Elapsed: formatElapsed(0)}
	l.emitLocked()
	l.waits.Add(1)
	go func() {
		defer l.waits.Done()
		checks, err := l.launcher.Wait(l.ctx, p, func(d time.Duration) { l.setElapsed(gameID, formatElapsed(d)) })
		// SyncService の印を外してから、帯から外す。逆の順だと、画面が同期の操作を押せるようにした後の一瞬に押された確認を、
		// Go がプレイ中として断り、カードにエラーが残る
		l.sync.endPlay(gameID)
		if err != nil {
			l.logger.Info("stopped waiting for game", "gameId", gameID, "err", err)
			l.drop(gameID)
			return
		}
		l.logger.Info("game exited", "gameId", gameID, "checks", len(checks))
		l.setPhase(gameID, LaunchChecking, "")
		recordError := l.record(gameID, p, checks)
		l.checkAfterExit(gameID, title, recordError)
	}()
	return LaunchView{}
}

// record は、8-P6 の最短の時間に届いたプレイだけをプレイ履歴に記録する（8-P8）。失敗しても終了後の確認は続けるので、
// 帯に出す文言を返す。セーブの同期は記録の成否と関係がなく、止めると Push の確認が出ずにセーブが上がらないまま残るため。
func (l *LaunchService) record(gameID string, p *launch.Play, checks []launch.Check) string {
	d, ok := l.launcher.PlayTime(p, checks)
	if !ok {
		l.logger.Info("play too short to record", "gameId", gameID, "durationSec", int64(d/time.Second))
		return ""
	}
	sess := metasync.Session{GameID: gameID, PlayedAt: p.StartedAt, DurationSec: int64(d / time.Second)}
	u, err := uuid.NewV7()
	if err == nil {
		sess.ID = u.String()
		// 終了を見つけた後は、アプリを閉じ始めても記録する。8-P7 が記録しないのは、終了を見つける前に終わったプレイだけである。
		// 終了の処理はこの goroutine を待つので、DB はまだ閉じていない
		err = l.locals.CreateSession(context.WithoutCancel(l.ctx), sess)
	}
	if err != nil {
		l.logger.Error("record play session failed", "gameId", gameID, "playedAt", p.StartedAt, "durationSec", sess.DurationSec, "err", err)
		return "プレイ履歴を記録できませんでした"
	}
	l.logger.Info("play session recorded", "gameId", gameID, "sessionId", sess.ID, "durationSec", sess.DurationSec)
	return ""
}

// setElapsed は、プレイ中の行だけを書き換える。終了を見つけた後に届いた知らせで、確認中の行を変えないため。
func (l *LaunchService) setElapsed(gameID, elapsed string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := l.indexLocked(gameID); i >= 0 && l.entries[i].Phase == LaunchPlaying && l.entries[i].Elapsed != elapsed {
		l.entries[i].Elapsed = elapsed
		l.emitLocked()
	}
}

// checkAfterExit は、終了後の確認（仕様書 7 章）。判定が Push のときだけ、確認ダイアログを開かせる。ほかの判定と、確認の
// 失敗は、カードの判定を変えるだけにする。確認が打ち切られても、記録の失敗と記録した後の読み込み直しを画面に届けるよう、
// イベントは送る。打ち切られた判定（View.Superseded）は、画面がカードに出さない。
func (l *LaunchService) checkAfterExit(gameID, title, recordError string) {
	v := l.sync.Check(l.ctx, gameID)
	send := l.ctx.Err() == nil
	confirm := send && !v.Superseded && v.Dialog != nil && v.Badge.Kind == BadgeUpload

	l.mu.Lock()
	// 判定の結果を先に送り、状態を外すのは後にする。逆の順だと、カードが確認の前の判定を一瞬出す
	if send {
		l.emitExited(ExitedEvent{GameID: gameID, Title: title, View: v, Confirm: confirm, RecordError: recordError})
	}
	l.dropLocked(gameID)
	l.mu.Unlock()
	if confirm {
		l.front()
	}
}

// readGame は、DB を閉じた後に読まないよう、読む間だけ終了の処理を待たせる。
func (l *LaunchService) readGame(ctx context.Context, gameID string) (local syncore.GameLocal, title, refused string) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return syncore.GameLocal{}, "", "終了しているところです"
	}
	l.waits.Add(1)
	l.mu.Unlock()
	defer l.waits.Done()

	local, err := l.locals.GameLocal(ctx, gameID)
	if err != nil {
		l.logger.Error("read game local failed", "gameId", gameID, "err", err)
		return syncore.GameLocal{}, "", "ゲームの設定を読めませんでした: " + err.Error()
	}
	return local, l.sync.gameTitle(ctx, gameID), ""
}

// emitLocked は、一覧を変えた順にイベントが届くよう、ロックの中で送る。
func (l *LaunchService) emitLocked() {
	l.emit(LaunchEvent{Games: slices.Clone(l.entries)})
}

// ServiceShutdown は、待機と終了後の確認を打ち切り、起動の操作と待機が終わるまで待つ。
func (l *LaunchService) ServiceShutdown() error {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.stop()
	l.waits.Wait()
	return nil
}

// launchDialog は、確かめの段階の操作の名前を「〜して起動」にした写しを返す。元のダイアログは、起動を取りやめた後に詳細の
// 「同期…」から開くので、書き換えない。
func launchDialog(d DialogView) *DialogView {
	d.Sides = slices.Clone(d.Sides)
	for i, s := range d.Sides {
		if s.Confirm != nil {
			c := *s.Confirm
			c.Action += "して起動"
			d.Sides[i].Confirm = &c
		}
	}
	return &d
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
