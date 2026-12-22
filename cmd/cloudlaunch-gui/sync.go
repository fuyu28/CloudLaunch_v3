// 1 ゲームの確認と転送（仕様書 7 章）。確認した plan は Go の側にゲームごとに持ち、Svelte にはトークンだけを渡す。
// 承認はトークンで受け付け、利用者が見ていない plan を実行しない。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sync/errgroup"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/settings"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

const (
	progressEvent = "sync:progress"
	checkedEvent  = "sync:checked"
	// progressInterval は、小さなファイルの多いセーブでイベントが詰まらないよう、進捗を送る最短の間隔
	progressInterval = 100 * time.Millisecond
	// checkAllLimit は、全ゲームの確認で同時に確かめるゲームの数。#140 で決めた仮の値で、ログに出す時間を見て #87 で見直す
	checkAllLimit = 4
	metaErrorNote = "ゲーム情報を同期できませんでした"
)

func init() {
	application.RegisterEvent[ProgressEvent](progressEvent)
	application.RegisterEvent[CheckedEvent](checkedEvent)
}

// CheckedEvent は、全ゲームの確認で、1 ゲームの確認が終わるたびに送る。Run は CheckAll に渡された値で、フロントが古い
// 全ゲームの確認の結果を捨てるのに使う。
type CheckedEvent struct {
	Run    int       `json:"run"`
	GameID string    `json:"gameId"`
	View   CheckView `json:"view"`
}

type ProgressEvent struct {
	GameID   string           `json:"gameId"`
	Progress syncore.Progress `json:"progress"`
	Percent  int              `json:"percent"`
	Text     string           `json:"text"`
}

type SyncService struct {
	logger      *slog.Logger
	games       gameInfoReader
	emit        func(ProgressEvent)
	emitChecked func(CheckedEvent)

	mu sync.Mutex
	// cores と setup は、設定を保存すると差し替わる。確認と転送は、始めるときにロックの中で読んだものを最後まで使う
	cores cores
	// setup は、リモートの接続情報か deviceName を用意できなかったときに入る。このときは確認を受け付けない
	setup setupErrors
	// replacing は、設定を保存してコアを差し替える間、確認と転送を始めないために使う
	replacing bool
	ops       map[string]*gameOp
	// playing は、起動の操作から終了を見つけるまでのゲーム。確認と転送を受け付けない
	playing map[string]bool
	tokens  uint64
	// closed は、終了の処理を始めた後に転送と設定の保存を始めないために使う
	closed bool
	// checkAlls は、走っている全ゲームの確認を打ち切る関数。設定の保存と終了で打ち切り、残りのゲームを確かめさせない
	checkAlls   map[uint64]context.CancelFunc
	checkAllSeq uint64
	// remoteReads は、取り込みの画面がコアを借りてリモートを読んでいる操作を打ち切る関数。設定の保存と終了で打ち切る
	remoteReads   map[uint64]context.CancelFunc
	remoteReadSeq uint64
	// imports は、走っている取り込みを打ち切る関数。終了でだけ打ち切り、設定の保存は拒む
	imports   map[uint64]context.CancelFunc
	importSeq uint64
	// emitMu は、全ゲームの確認の結果のイベントを、複数の goroutine から重ねて送らないために使う
	emitMu sync.Mutex
	// writers は、走っている転送と設定の保存。終了のときに、DB を閉じる前に終わるのを待つ
	writers sync.WaitGroup
}

// gameOp は、ゲームごとの今の操作。確認中と転送中は cancel が、確認を終えて承認を待つ間は plan が入る。ダイアログを閉じても
// plan は次の確認まで捨てず、詳細の「同期…」から開き直せるようにする。承認の後に local・remote が変わっていれば syncore が
// ErrPlanStale で止めるので、古い plan で利用者の見ていない転送はしない。
type gameOp struct {
	token string
	// seq は、token の元の番号。全ゲームの確認が、始めた後の手動の確認を置き換えないために使う
	seq          uint64
	cancel       context.CancelFunc
	plan         *syncore.Plan
	transferring bool
	// background は、全ゲームの確認の中の確認であることを表す。設定の保存を拒まずに打ち切られる
	background bool
	// launch は、起動前の確認であることを表す。返事を待つ間の plan を、後から始まった全ゲームの確認に置き換えさせない
	launch bool
}

type CheckView struct {
	// Superseded は、同じゲームの新しい確認に置き換えられたことを表す。このときはほかの項目を使わず、表示も変えない
	Superseded bool `json:"superseded"`
	// Status は、詳細に出す判定の説明。確認に失敗したときは空
	Status string `json:"status"`
	Badge  Badge  `json:"badge"`
	// Error は、空でなければ失敗の文言として出す
	Error string `json:"error"`
	// Dialog は、確認した plan があり、どちらかの向きに転送できるときに入る
	Dialog *DialogView `json:"dialog"`
	// MetaError は、メタ情報の同期に失敗したときに入る。判定の結果には混ぜず、別の注記として出す（仕様書 8-M3）
	MetaError string `json:"metaError"`
}

// Badge は、ホームのカードに出す判定。Svelte は Kind からアイコンと色を選ぶ。
type Badge struct {
	Kind  BadgeKind `json:"kind"`
	Label string    `json:"label"`
}

type BadgeKind string

const (
	BadgeUpload   BadgeKind = "upload"
	BadgeDownload BadgeKind = "download"
	BadgeConflict BadgeKind = "conflict"
	BadgeSynced   BadgeKind = "synced"
	BadgeError    BadgeKind = "error"
	BadgeDeleted  BadgeKind = "deleted"
	BadgeCanceled BadgeKind = "canceled"
)

// DialogView は、確認ダイアログ。判定どおりの同期と、上書き（仕様書 7 章）の両方を、向きごとのカードから選ぶ。
type DialogView struct {
	// Token は、Transfer へそのまま返す
	Token     string `json:"token"`
	Title     string `json:"title"`
	Situation string `json:"situation"`
	Warning   string `json:"warning"`
	// Sides は、この PC（アップロード）とリモート（ダウンロード）の順に並べる
	Sides []SideView `json:"sides"`
}

type SideView struct {
	// Direction は、このカードを選んだときの転送の向き
	Direction TransferDirection `json:"direction"`
	Name      string            `json:"name"`
	// Tag は、判定どおりの側なら「おすすめ」、上書きになる側なら「上書き」。選べなければ空
	Tag         string     `json:"tag"`
	Recommended bool       `json:"recommended"`
	Rows        []FieldRow `json:"rows"`
	Action      string     `json:"action"`
	// Detail は、転送で変わるものか、選べない理由
	Detail   string `json:"detail"`
	Disabled bool   `json:"disabled"`
	// Confirm は、このカードを選んだ後に出す確かめの段階。選べなければ nil
	Confirm *ConfirmView `json:"confirm"`
}

// ConfirmView は、確かめの段階。カードの段階を経ずに単独でも出せるよう、操作の名前を自分で持つ。
type ConfirmView struct {
	Message string `json:"message"`
	Action  string `json:"action"`
	// Files は、削除・変更・追加の順に並べる。local と remote が同じなら空
	Files []FileChange `json:"files"`
}

type FileChange struct {
	// Label は、変わり方（削除・変更・追加）
	Label string `json:"label"`
	Path  string `json:"path"`
}

type FieldRow struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type TransferDirection string

const (
	TransferUpload   TransferDirection = "upload"
	TransferDownload TransferDirection = "download"
)

// TransferView の ExeNotFound は、実行ファイルが見つからずに失敗したことを表し、カードから編集の画面へ移らせる。確認
// （Status）は実行ファイルを確かめないので、CheckView には持たせない。
type TransferView struct {
	Status      string `json:"status"`
	Badge       Badge  `json:"badge"`
	Error       string `json:"error"`
	ExeNotFound bool   `json:"exeNotFound"`
}

// gameInfoReader は、確認ダイアログの見出しに出すタイトルを読む。メタ情報の同期で変わったタイトルを出すため、確認の後に読む。
type gameInfoReader interface {
	GameInfo(ctx context.Context, gameID string) (metasync.GameInfo, error)
}

func newSyncService(c cores, games gameInfoReader, logger *slog.Logger, setup setupErrors) *SyncService {
	return &SyncService{
		cores:  c,
		games:  games,
		logger: logger,
		setup:  setup,
		emit: func(e ProgressEvent) {
			application.Get().Event.Emit(progressEvent, e)
		},
		emitChecked: func(e CheckedEvent) {
			application.Get().Event.Emit(checkedEvent, e)
		},
		ops:         map[string]*gameOp{},
		playing:     map[string]bool{},
		checkAlls:   map[uint64]context.CancelFunc{},
		remoteReads: map[uint64]context.CancelFunc{},
		imports:     map[uint64]context.CancelFunc{},
	}
}

// Check は、同じゲームの前の確認を打ち切ってから確かめる。
func (s *SyncService) Check(ctx context.Context, gameID string) CheckView {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	op, c, refused := s.beginCheck(gameID, cancel, false, 0)
	if refused != "" {
		return CheckView{Error: refused, Badge: errorBadge}
	}
	return s.check(ctx, gameID, op, c)
}

// checkBeforeLaunch は、起動前の確認（仕様書 7 章）。refused が空でなければ、起動を断る。接続情報か deviceName を用意できず
// に確かめられないときは、view.Error に入れて refused を空にし、起動を続けさせる（7 章「見送り・オフライン」）。
func (s *SyncService) checkBeforeLaunch(ctx context.Context, gameID string) (view CheckView, refused string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	op, c, unchecked, refused := s.beginLaunchCheck(gameID, cancel)
	switch {
	case refused != "":
		return CheckView{}, refused
	case unchecked != "":
		return CheckView{Error: unchecked, Badge: errorBadge}, ""
	}
	return s.check(ctx, gameID, op, c), ""
}

// beginLaunchCheck は、断る条件を beginPlay と揃える。手動の確認は打ち切らずに断る。打ち切ると、画面はその確認の応答を
// 新しい確認に置き換えられたとして捨て、「確認中」のまま残るため。全ゲームの確認の中の確認は、beginPlay と同じく打ち切る。
func (s *SyncService) beginLaunchCheck(gameID string, cancel context.CancelFunc) (op *gameOp, c cores, unchecked, refused string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.closed:
		return nil, cores{}, "", "終了しているところです"
	case s.replacing:
		return nil, cores{}, "", "設定を保存しているところです。保存が終わってからもう一度起動してください"
	case s.playing[gameID]:
		return nil, cores{}, "", "起動しているところです"
	}
	if prev := s.ops[gameID]; prev != nil {
		if prev.transferring {
			return nil, cores{}, "", "転送中なので起動できません。転送が終わってからもう一度起動してください"
		}
		if prev.cancel != nil && !prev.background {
			return nil, cores{}, "", "確認中なので起動できません。確認が終わってからもう一度起動してください"
		}
	}
	if !s.setup.ok() {
		return nil, cores{}, setupMessage(s.setup) + "。「設定」から直してください", ""
	}
	op, c = s.startCheckLocked(gameID, cancel, false)
	op.launch = true
	return op, c, "", ""
}

// CheckAll は、アプリの起動時と一覧の更新のときに、gameIDs のゲームを確かめる（仕様書 7 章）。結果は 1 ゲームずつイベントで
// 送り、確認ダイアログは開かせない。転送中と確認中のゲームは飛ばす。接続情報か deviceName を用意できていなければ、帯で伝えて
// いるので、どのゲームも確かめない。1 ゲームの失敗で残りを止めないよう、errgroup のキャンセルは使わない。設定の保存と終了で
// 打ち切られたら、残りのゲームは確かめない。
func (s *SyncService) CheckAll(ctx context.Context, gameIDs []string, run int) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	id, since, ok := s.beginCheckAll(cancel)
	if !ok {
		return
	}
	defer s.endCheckAll(id)

	start := time.Now()
	var checked atomic.Int64
	var g errgroup.Group
	g.SetLimit(checkAllLimit)
	for _, gameID := range gameIDs {
		if ctx.Err() != nil {
			break
		}
		g.Go(func() error {
			if ctx.Err() != nil {
				return nil
			}
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			op, c, refused := s.beginCheck(gameID, cancel, true, since)
			if refused != "" {
				return nil
			}
			checked.Add(1)
			if v := s.check(ctx, gameID, op, c); !v.Superseded {
				s.emitMu.Lock()
				s.emitChecked(CheckedEvent{Run: run, GameID: gameID, View: v})
				s.emitMu.Unlock()
			}
			return nil
		})
	}
	_ = g.Wait()
	s.logger.Info("checked all games", "games", checked.Load(), "elapsed", time.Since(start), "canceled", ctx.Err() != nil)
}

// beginCheckAll は、終了の処理を始めていれば false を返す。since は、始めた時点の確認の番号。全ゲームの確認は、終わるまで
// イベントを送るので、終了のときに待つ writers に数える。
func (s *SyncService) beginCheckAll(cancel context.CancelFunc) (id, since uint64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, 0, false
	}
	s.checkAllSeq++
	s.checkAlls[s.checkAllSeq] = cancel
	s.writers.Add(1)
	return s.checkAllSeq, s.tokens, true
}

func (s *SyncService) endCheckAll(id uint64) {
	defer s.writers.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.checkAlls, id)
}

// check は、判定し、base の記録に当たれば確認を取らずに記録して（仕様書 4 章）、メタ情報を同期する（8 章）。ゲームの
// tombstone があれば、gamesync が 8-T2 の扱いにする。
func (s *SyncService) check(ctx context.Context, gameID string, op *gameOp, c cores) CheckView {
	defer s.writers.Done()
	plan, res, err := c.games.CheckWithMeta(ctx, gameID)
	// 見出しのタイトルを DB から読むのは、ダイアログを作るときだけにし、ロックの外で読む
	view := checkView(plan, err, func() string { return s.gameTitle(ctx, gameID) })

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ops[gameID] != op {
		return CheckView{Superseded: true}
	}
	if ctx.Err() != nil {
		// 設定の保存か終了で打ち切った。打ち切りで失敗した判定を、カードに出さない
		delete(s.ops, gameID)
		return CheckView{Superseded: true}
	}
	if err != nil {
		s.logger.Error("check failed", "gameId", gameID, "err", err)
	}
	if res.MetaErr != nil {
		view.MetaError = metaErrorNote
	}
	if view.Dialog == nil {
		delete(s.ops, gameID)
		return view
	}
	op.cancel = nil
	op.plan = &plan
	view.Dialog.Token = op.token
	return view
}

// gameTitle は、読めなくても確認の結果は使えるので、ログに残して代わりの文言を返す。打ち切られた確認の結果は捨てるので、
// そのときは読まない。
func (s *SyncService) gameTitle(ctx context.Context, gameID string) string {
	if ctx.Err() != nil {
		return ""
	}
	g, err := s.games.GameInfo(ctx, gameID)
	if err != nil {
		s.logger.Warn("read game title failed", "gameId", gameID, "err", err)
		return "このゲーム"
	}
	return g.Title
}

// beginCheck は、確認を始められなければ、その理由の文言を返す。background の確認は、走っている確認を打ち切らずに飛ばす。
// 全ゲームの確認を始めた後（since より後）に手動で確認したゲームも、その plan を置き換えずに飛ばす。どちらも、利用者が
// 押した確認のほうを優先するためである。確認はメタ情報の同期で DB に書くので、終了のときに待つ writers に数える。
func (s *SyncService) beginCheck(gameID string, cancel context.CancelFunc, background bool, since uint64) (*gameOp, cores, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, cores{}, "終了しているところです"
	}
	if s.replacing {
		return nil, cores{}, "設定を保存しているところです。保存が終わってからもう一度確認してください"
	}
	if !s.setup.ok() {
		return nil, cores{}, setupMessage(s.setup) + "。「設定」から直してください"
	}
	if s.playing[gameID] {
		return nil, cores{}, "プレイ中なので確認できません"
	}
	if prev := s.ops[gameID]; prev != nil {
		if prev.transferring {
			return nil, cores{}, "転送中なので確認できません"
		}
		if background && (prev.cancel != nil || prev.launch || !prev.background && prev.seq > since) {
			return nil, cores{}, "確認中です"
		}
	}
	op, c := s.startCheckLocked(gameID, cancel, background)
	return op, c, ""
}

// startCheckLocked は、走っている前の確認を打ち切って、新しい確認を始める。
func (s *SyncService) startCheckLocked(gameID string, cancel context.CancelFunc, background bool) (*gameOp, cores) {
	if prev := s.ops[gameID]; prev != nil && prev.cancel != nil {
		prev.cancel()
	}
	s.tokens++
	op := &gameOp{token: strconv.FormatUint(s.tokens, 10), seq: s.tokens, cancel: cancel, background: background}
	s.ops[gameID] = op
	s.writers.Add(1)
	return op, s.cores
}

// setupMessage は、接続情報と deviceName のうち、直す必要のあるものをすべて挙げる。設定画面の中でも出すので、
// 設定画面へ移る案内は含めない。
func setupMessage(e setupErrors) string {
	var msgs []string
	switch {
	case e.remote == nil:
	case errors.Is(e.remote, settings.ErrRemoteNotConfigured):
		msgs = append(msgs, "接続情報が未設定です")
	default:
		msgs = append(msgs, "接続情報を読めません: "+e.remote.Error())
	}
	if e.device != nil {
		msgs = append(msgs, "deviceName を決められません: "+e.device.Error())
	}
	return strings.Join(msgs, "。")
}

// settingsNotice は、同期の設定を用意できなかったときに、一覧の上の帯に出す文言を返す。接続情報のほか、deviceName の
// 既定のホスト名が検証を通らないときも、設定画面で deviceName を保存すれば直るので、帯から設定画面へ移れるようにする。
func (s *SyncService) settingsNotice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setup.ok() {
		return ""
	}
	return setupMessage(s.setup)
}

// beginReplace は、設定を保存できなければ、その理由の文言を返す。返さなければ、endReplace を呼ぶまで、新しい確認と転送を
// 始めず、終了の処理は endReplace まで待つ。
func (s *SyncService) beginReplace() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "アプリを終了しているところなので、保存できません"
	}
	if s.replacing {
		return "設定を保存しているところです。保存が終わってからもう一度保存してください"
	}
	for _, op := range s.ops {
		if op.transferring || op.cancel != nil && !op.background {
			return "確認中か転送中のゲームがあるので、保存できません。終わってからもう一度保存してください"
		}
	}
	// 古い接続先で登録している途中に、コアを差し替えない
	if len(s.imports) > 0 {
		return "リモートのゲームを取り込んでいるので、保存できません。終わってからもう一度保存してください"
	}
	// 全ゲームの確認と取り込みの画面の一覧の読み込みは、待つと接続先を直したいときに時間切れまで保存できないので、打ち切る。
	// 打ち切った確認は、endReplace が ops を消すので結果を返さない。確かめ直しは、保存の後にフロントが頼む。一覧は、取り込みの
	// 画面を開き直したときに読み直す
	for _, cancel := range s.checkAlls {
		cancel()
	}
	for _, cancel := range s.remoteReads {
		cancel()
	}
	for _, op := range s.ops {
		if op.background && op.cancel != nil {
			op.cancel()
		}
	}
	s.replacing = true
	s.writers.Add(1)
	return ""
}

// endReplace は、c が nil ならコアを差し替えずに、確認と転送を受け付け直す。差し替えるときは、確認を終えて承認を待つ plan を
// 捨てる。古いコアで作った plan を新しい接続先で実行すると、利用者が見ていない相手に転送するため。捨てた plan の
// ダイアログから承認すると、Transfer は「状況が変わりました」で止まる。
func (s *SyncService) endReplace(c *cores, setup setupErrors) {
	defer s.writers.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	if c != nil {
		s.cores, s.setup = *c, setup
		clear(s.ops)
	}
	s.replacing = false
}

// beginRemoteRead は、取り込みの画面の一覧と、登録のときのリモートの同名の確認に、リモートを読むだけの操作のためにコアを貸す。接続情報か deviceName を用意できていなければ
// setup に、ほかの理由で貸せなければ refused に文言を返す。貸したら、設定の保存と終了は cancel で打ち切り、終了は
// endRemoteRead まで待つ。閉じた DB を読ませないため。
func (s *SyncService) beginRemoteRead(cancel context.CancelFunc) (id uint64, c cores, setup, refused string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, cores{}, "", "終了しているところです"
	}
	if s.replacing {
		return 0, cores{}, "", "設定を保存しているところです。保存が終わってからもう一度読み込んでください"
	}
	if !s.setup.ok() {
		return 0, cores{}, setupMessage(s.setup), ""
	}
	s.remoteReadSeq++
	s.remoteReads[s.remoteReadSeq] = cancel
	s.writers.Add(1)
	return s.remoteReadSeq, s.cores, "", ""
}

func (s *SyncService) endRemoteRead(id uint64) {
	defer s.writers.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.remoteReads, id)
}

// beginImport は、取り込みにコアを貸す。貸せなければ、その理由の文言を返す。貸したら、endImport を呼ぶまで設定の保存を拒み、
// 終了は cancel で打ち切って endImport まで待つ。
func (s *SyncService) beginImport(cancel context.CancelFunc) (id uint64, c cores, refused string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, cores{}, "終了しているところです"
	}
	if s.replacing {
		return 0, cores{}, "設定を保存しているところです。保存が終わってからもう一度取り込んでください"
	}
	if !s.setup.ok() {
		return 0, cores{}, setupMessage(s.setup) + "。「設定」から直してください"
	}
	s.importSeq++
	s.imports[s.importSeq] = cancel
	s.writers.Add(1)
	return s.importSeq, s.cores, ""
}

func (s *SyncService) endImport(id uint64) {
	defer s.writers.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.imports, id)
}

// Transfer は、token が今の確認のものでなければ実行しない。確認し直した後に、古いダイアログから承認されたときに当たる。
// 向きが判定と違えば上書きにする（仕様書 7 章）。承認の後に local・remote が変わったときは、syncore が ErrPlanStale で止める。
func (s *SyncService) Transfer(ctx context.Context, gameID, token string, direction TransferDirection) TransferView {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	op, c, refused := s.beginTransfer(gameID, token, cancel)
	if refused != "" {
		return TransferView{Error: refused, Badge: errorBadge}
	}
	defer s.finish(gameID, op)

	plan := *op.plan
	notify := throttleProgress(gameID, s.emit)
	var err error
	var overwrite bool
	switch direction {
	case TransferUpload:
		overwrite = plan.Decision != syncore.DecisionPush
		err = c.save.Push(ctx, plan, syncore.PushOptions{Overwrite: overwrite, Progress: notify})
	case TransferDownload:
		overwrite = plan.Decision != syncore.DecisionPull
		err = c.save.Pull(ctx, plan, syncore.PullOptions{Overwrite: overwrite, Progress: notify})
	default:
		err = fmt.Errorf("unknown transfer direction %q", direction)
	}
	if err == nil {
		return TransferView{Status: transferredLabel(plan, direction, overwrite), Badge: syncedBadge}
	}
	if errors.Is(err, context.Canceled) {
		// 止めた後の片付け（stage やジャーナルの削除）の失敗も err に含まれうるので、キャンセルでもログに残す
		s.logger.Info("transfer canceled", "gameId", gameID, "err", err)
		return TransferView{Error: "キャンセルしました", Badge: canceledBadge}
	}
	s.logger.Error("transfer failed", "gameId", gameID, "err", err)
	// 承認の後にほかの PC で削除されたときは、直後に 8-T2 の扱いにする（8-T7）。Push が PUT した object を残さないため。
	// 削除で消えた object を取得できずにも失敗し、ErrRemoteDeleted にならないので、どの失敗でも確かめる。ctx は
	// キャンセルと終了で打ち切れるよう、転送のものを使う
	t, deleted, terr := c.save.HandleTombstone(ctx, gameID)
	if deleted {
		v := TransferView{
			Error: fmt.Sprintf("リモートで削除されました（%s、%s）", t.DeviceName, formatTime(t.DeletedAt)),
			Badge: Badge{Kind: BadgeDeleted, Label: "削除済み"},
		}
		if terr != nil {
			s.logger.Error("delete game data failed", "gameId", gameID, "err", terr)
			v.Error += "。リモートのデータの削除に失敗しました。もう一度確認すると削除し直します"
		}
		return v
	}
	if terr != nil {
		s.logger.Warn("check tombstone after transfer failed", "gameId", gameID, "err", terr)
	}
	return TransferView{Error: explainSyncError(err), Badge: errorBadge, ExeNotFound: errors.Is(err, syncore.ErrGameExeNotFound)}
}

// beginTransfer は、転送を始められなければ、その理由の文言を返す。保存の途中なら、保存に失敗したときに確認し直さずに
// 済むよう、plan を捨てずに残す。
func (s *SyncService) beginTransfer(gameID, token string, cancel context.CancelFunc) (*gameOp, cores, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.replacing {
		return nil, cores{}, "設定を保存しているところです。保存が終わってからもう一度実行してください"
	}
	if s.playing[gameID] {
		return nil, cores{}, "プレイ中なので同期できません。ゲームを終了してからもう一度実行してください"
	}
	op := s.ops[gameID]
	if s.closed || op == nil || op.token != token || op.plan == nil || op.transferring {
		return nil, cores{}, "確認した後に状況が変わりました。もう一度確認してください"
	}
	op.transferring = true
	op.cancel = cancel
	s.writers.Add(1)
	return op, s.cores, ""
}

// beginPlay は、ゲームが確認中・転送中かプレイ中なら、起動を受け付けない理由の文言を返す。受け付けたら、endPlay を呼ぶまで、
// そのゲームの確認と転送を受け付けない。確認を終えて承認を待つ plan は残し、終了の後に詳細の「同期…」から開けるようにする。
// 承認の後に local が変わっていれば、syncore が ErrPlanStale で止める。
func (s *SyncService) beginPlay(gameID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "終了しているところです"
	}
	if s.playing[gameID] {
		return "起動しているところです"
	}
	if op := s.ops[gameID]; op != nil {
		if op.transferring {
			return "転送中なので起動できません。転送が終わってからもう一度起動してください"
		}
		// 全ゲームの確認の中の確認は、手動の「確かめ直す」と同じく打ち切る。待たせると、オフラインのときに確認が時間切れに
		// なるまで起動できず、オフラインを理由に起動を止めない（仕様書 7 章）ことに反する。打ち切った確認は ops から外したので、
		// 結果を返さない
		if op.cancel != nil && !op.background {
			return "確認中なので起動できません。確認が終わってからもう一度起動してください"
		}
		if op.cancel != nil {
			op.cancel()
			delete(s.ops, gameID)
		}
		op.launch = false
	}
	s.playing[gameID] = true
	return ""
}

// releaseLaunch は、起動前の確認ダイアログが閉じられた後に、その plan を全ゲームの確認で置き換えられるようにする。
func (s *SyncService) releaseLaunch(gameID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if op := s.ops[gameID]; op != nil {
		op.launch = false
	}
}

func (s *SyncService) endPlay(gameID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.playing, gameID)
}

// unlessPlaying は、ゲームがプレイ中なら fn を呼ばずに false を返す。ロックの中で呼ぶのは、確かめてから fn が終わるまでの間に
// 起動させないため。
func (s *SyncService) unlessPlaying(gameID string, fn func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.playing[gameID] {
		return false, nil
	}
	return true, fn()
}

// ServiceShutdown は、Wails が終了するときに、DB を閉じる前に呼ぶ。転送を打ち切り、転送と設定の保存が終わるまで待つ。
// 閉じた DB に Push・Pull の後始末が当たって、中断と同じ状態を余分に残さないため。設定の保存は、資格情報を書いた後に
// DB を書くので、途中で DB が閉じると、新しいアクセスキーと古いエンドポイントの組が残るため。
func (s *SyncService) ServiceShutdown() error {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.checkAlls {
		cancel()
	}
	for _, cancel := range s.remoteReads {
		cancel()
	}
	for _, cancel := range s.imports {
		cancel()
	}
	for _, op := range s.ops {
		if op.cancel != nil {
			op.cancel()
		}
	}
	s.mu.Unlock()
	s.writers.Wait()
	return nil
}

// finish は、終わった操作がまだ今の操作のときだけ消す。転送中は新しい確認を受け付けないので、ほかの操作に置き換わってはいない。
func (s *SyncService) finish(gameID string, op *gameOp) {
	defer s.writers.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ops[gameID] == op {
		delete(s.ops, gameID)
	}
}

// Cancel は、転送中でなければ何もしない。
func (s *SyncService) Cancel(gameID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if op := s.ops[gameID]; op != nil && op.transferring {
		op.cancel()
	}
}

// throttleProgress は、syncore が直列に呼ぶ前提で、ロックを持たない。全体の数を知らせる最初の 1 回と、済んだ数が全体に
// 達した 1 回は、間隔によらず送る。
func throttleProgress(gameID string, emit func(ProgressEvent)) func(syncore.Progress) {
	var last time.Time
	return func(p syncore.Progress) {
		now := time.Now()
		if !last.IsZero() && p.FilesDone < p.FilesTotal && now.Sub(last) < progressInterval {
			return
		}
		last = now
		percent := progressPercent(p)
		emit(ProgressEvent{
			GameID:   gameID,
			Progress: p,
			Percent:  percent,
			Text:     fmt.Sprintf("%d / %d ファイル（%d%%）", p.FilesDone, p.FilesTotal, percent),
		})
	}
}

// progressPercent は、空のファイルだけを転送するときもバーが進むよう、サイズの合計が 0 ならファイルの数で割る。
func progressPercent(p syncore.Progress) int {
	switch {
	case p.BytesTotal > 0:
		return int(p.BytesDone * 100 / p.BytesTotal)
	case p.FilesTotal > 0:
		return p.FilesDone * 100 / p.FilesTotal
	default:
		return 100
	}
}

// formatCreatedAt は、manifest の createdAt がほかの PC の書いた値で解釈できないこともあるので、そのときは書かれたまま出す。
func formatCreatedAt(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return formatTime(t)
}

func formatTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
}

func explainSyncError(err error) string {
	switch {
	case errors.Is(err, syncore.ErrPlanStale):
		return "確認した後に状況が変わりました。もう一度確認してください"
	case errors.Is(err, syncore.ErrSyncInProgress):
		return "別の同期が実行中です。終わってからもう一度実行してください"
	case errors.Is(err, syncore.ErrGameRunning):
		return "ゲームが実行中です。終了してからもう一度実行してください"
	case errors.Is(err, syncore.ErrGameExeNotFound):
		return "登録した実行ファイルが見つかりません。ゲームの実行ファイルのパスを直してください"
	case errors.Is(err, syncore.ErrRemoteDeleted):
		return "リモートで削除されたゲームなので、同期しませんでした。もう一度確認してください"
	case errors.Is(err, syncore.ErrLocalMissing):
		return "ローカルにセーブがないので、アップロードで上書きできません。セーブフォルダの設定を確かめてください"
	case errors.Is(err, syncore.ErrRemoteMissing):
		return "リモートにセーブがないので、ダウンロードで上書きできません"
	}
	return "失敗しました: " + err.Error()
}
