// ゲームの登録と編集の画面（仕様書 8 章「ゲーム情報」「画像」）と、登録した後の旧履歴の照合（9-K4）。入力の検査も Go で行い、
// Svelte は欄ごとに返した文を出すだけにする。
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fuyu28/CloudLaunch_v3/internal/legacy"
	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/store"
)

// dialogCancelled は、Windows の Wails がダイアログのキャンセルで返すエラーの文。そのエラーの値は Wails の internal の
// パッケージにあり、errors.Is で比べられないので、文で見分ける。ほかの OS はキャンセルで空のパスを返す。
const dialogCancelled = "cancelled by user"

type GameService struct {
	store  *store.Store
	meta   *metasync.Core
	logger *slog.Logger
	sync   *SyncService
	// pick は、Wails のアプリを作った後に入れる。サービスはアプリより先に作るため
	pick func(opts *application.OpenFileDialogOptions) (string, error)
}

// GameForm は、登録と編集の画面で入れた値。ImagePath が空なら画像を変えない。編集では SaveFolderPath を使わない。
type GameForm struct {
	Title          string `json:"title"`
	Brand          string `json:"brand"`
	SaveFolderPath string `json:"saveFolderPath"`
	ExePath        string `json:"exePath"`
	ImagePath      string `json:"imagePath"`
	// RemoveImage は、編集で今の画像を外すことを表す。ImagePath があればそちらを優先する
	RemoveImage bool `json:"removeImage"`
}

// FieldCheck は、1 つの欄の検査の結果。Error があれば登録しない。
type FieldCheck struct {
	Error string `json:"error"`
}

type FormCheck struct {
	Title      FieldCheck `json:"title"`
	SaveFolder FieldCheck `json:"saveFolder"`
	Exe        FieldCheck `json:"exe"`
	Image      FieldCheck `json:"image"`
}

func (c FormCheck) ok() bool {
	return c.Title.Error == "" && c.SaveFolder.Error == "" && c.Exe.Error == "" && c.Image.Error == ""
}

// RegisterView は、登録の結果。GameID が空なら登録していない。そのときは Check・Error・Confirm のどれかに理由が入る。
type RegisterView struct {
	Check  FormCheck `json:"check"`
	Error  string    `json:"error"`
	GameID string    `json:"gameId"`
	// Confirm は、リモートに同じタイトルの未取り込みのゲームがあるときに入る確認の文。承認されたら、confirmed を true にして
	// Register を呼び直す
	Confirm string `json:"confirm"`
	// Legacy は、未紐付けの旧履歴があるときだけ入る（仕様書 9-K4）
	Legacy *LegacyView `json:"legacy"`
	// Warning は、登録はできたが、旧履歴と照合できなかったときに入る
	Warning string `json:"warning"`
}

// LegacyView は、取り込む旧ゲームの選択肢。Suggested があれば提案として先に出し（9-K1）、なければ Candidates から選ばせる（9-K2）。
type LegacyView struct {
	Suggested *LegacyGameView `json:"suggested"`
	// Candidates は、Suggested を除いた候補
	Candidates []LegacyGameView `json:"candidates"`
}

type LegacyGameView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Summary は、件数・合計時間・最後に遊んだ日時
	Summary string `json:"summary"`
}

type LinkView struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

// EditView は、編集の画面に出す今の値。Error があれば、ほかの項目を使わない。
type EditView struct {
	Error string   `json:"error"`
	Form  GameForm `json:"form"`
	// HasImage は、画像を設定しているかを表す。取得する前でキャッシュになくても、外せるようにする
	HasImage bool `json:"hasImage"`
	// ImageURL は、キャッシュに画像があるときだけ入る
	ImageURL string `json:"imageUrl"`
}

// SaveGameView は、編集の保存の結果。Saved が false なら、Check か Error に理由が入る。
type SaveGameView struct {
	Check FormCheck `json:"check"`
	Error string    `json:"error"`
	Saved bool      `json:"saved"`
}

func (g *GameService) CheckForm(form GameForm) FormCheck {
	c, _ := checkForm(form, true)
	return c
}

func (g *GameService) CheckEdit(form GameForm) FormCheck {
	c, _ := checkEditForm(form, true)
	return c
}

// checkEditForm は、セーブフォルダを検査しない。編集では変えられず、登録した後にフォルダが消えていても、実行ファイルの
// パスを直せるようにするため。
func checkEditForm(form GameForm, readImage bool) (FormCheck, GameForm) {
	c, f := checkForm(form, readImage)
	c.SaveFolder = FieldCheck{}
	return c, f
}

func (g *GameService) LoadEdit(ctx context.Context, gameID string) EditView {
	info, err := g.store.GameInfo(ctx, gameID)
	if err != nil {
		g.logger.Error("load game info failed", "gameId", gameID, "err", err)
		return EditView{Error: "ゲームを読み込めませんでした: " + err.Error()}
	}
	local, err := g.store.GameLocal(ctx, gameID)
	if err != nil {
		g.logger.Error("load game local failed", "gameId", gameID, "err", err)
		return EditView{Error: "ゲームを読み込めませんでした: " + err.Error()}
	}
	return EditView{
		Form:     GameForm{Title: info.Title, Brand: info.Brand, SaveFolderPath: local.SaveFolderPath, ExePath: local.ExePath},
		HasImage: info.ImageSha256 != "",
		ImageURL: imageURL(g.meta, info.ImageSha256),
	}
}

// SaveEdit は、検査し直してから、original（LoadEdit で返した値）から変えた項目だけを書く。保存した時点の DB の値と
// 比べると、画面を開いている間に同期で入ったほかの PC の編集を、開いたときの値で戻してしまうため。変えた項目は実行ファイルの
// パスも含めて EditGame の 1 回で書き、どれも変えていなければ updatedAt を進めないよう呼ばない。1 回にまとめるのは、
// タイトルの重なり（仕様書 8-R2）で拒否したときに、実行ファイルのパスだけが書かれないようにするため。
func (g *GameService) SaveEdit(ctx context.Context, gameID string, original, form GameForm) SaveGameView {
	ctx = context.WithoutCancel(ctx)
	check, f := checkEditForm(form, false)
	if !check.ok() {
		return SaveGameView{Check: check}
	}
	_, o := checkEditForm(original, false)
	var edit store.GameEdit
	switch {
	case f.ImagePath != "":
		sha, err := g.cacheImage(f.ImagePath)
		if err != nil {
			check.Image.Error = imageError(err)
			return SaveGameView{Check: check}
		}
		edit.ImageSha256 = &sha
	case f.RemoveImage:
		edit.ImageSha256 = new(string)
	}
	if f.Title != o.Title {
		edit.Title = &f.Title
	}
	if f.Brand != o.Brand {
		edit.Brand = &f.Brand
	}
	if edit == (store.GameEdit{}) && f.ExePath == o.ExePath {
		return SaveGameView{Check: check, Saved: true}
	}
	write := func() error { return g.store.EditGame(ctx, gameID, edit, time.Now()) }
	var err error
	if f.ExePath == o.ExePath {
		err = write()
	} else {
		edit.ExePath = &f.ExePath
		// プレイ中に変えると、終了の待機は起動したときの exe を調べ続け、仕様書 8-P3 の「ローカル設定の実行ファイル」とずれる。
		// 待機が新しいパスを読み直すと、別の exe に変えた時点で、動いているゲームを終了と取り違える
		var set bool
		set, err = g.sync.unlessPlaying(gameID, write)
		if err == nil && !set {
			check.Exe.Error = "プレイ中は実行ファイルを変えられません。ゲームを終了してから保存してください"
			return SaveGameView{Check: check}
		}
	}
	switch {
	case errors.Is(err, store.ErrDuplicateTitle):
		check.Title.Error = duplicateTitleError
		return SaveGameView{Check: check}
	case err != nil:
		return g.saveFailed(gameID, err)
	}
	return SaveGameView{Check: check, Saved: true}
}

const (
	duplicateTitleError      = "同じタイトルのゲームがすでに登録されています"
	duplicateSaveFolderError = "このセーブフォルダは、ほかのゲームですでに登録されています"
)

func (g *GameService) saveFailed(gameID string, err error) SaveGameView {
	g.logger.Error("save game failed", "gameId", gameID, "err", err)
	return SaveGameView{Error: "保存できませんでした: " + err.Error()}
}

// Register は、検査し直してから新しく登録する。confirmed が false なら、先にリモートの同名を確かめる（remoteSameTitle）。
// 画像は登録の前にキャッシュに入れ、入れられなければ登録しない。登録した後の旧履歴の照合に失敗しても、登録は取り消さない。
func (g *GameService) Register(ctx context.Context, form GameForm, confirmed bool) RegisterView {
	// 画面の再読み込みなどで呼び出しが取り消されても、登録と照合を途中で止めない。登録できたのに失敗と出さないため
	ctx = context.WithoutCancel(ctx)
	// 画像は CacheImage が同じ 8-I2 を検査するので、ここでは読まない。同じ最大 10 MiB を 2 回読まないため
	check, f := checkForm(form, false)
	if !check.ok() {
		return RegisterView{Check: check}
	}
	// 画像をキャッシュに入れる前に確かめ、確認で戻ったときに使わない画像をキャッシュに増やさない
	if !confirmed {
		title, ok, err := g.remoteSameTitle(ctx, f.Title)
		if err != nil {
			return RegisterView{Check: check, Error: "登録を打ち切りました。もう一度登録してください"}
		}
		if ok {
			return RegisterView{Check: check, Confirm: fmt.Sprintf(
				"リモートに、この PC にまだ取り込んでいない「%s」があります。同じゲームなら、「リモートにあるゲームを取り込む」から"+
					"取り込んでください。別のゲームとして新しく登録しますか。", title)}
		}
	}
	var sha string
	if f.ImagePath != "" {
		var err error
		if sha, err = g.cacheImage(f.ImagePath); err != nil {
			check.Image.Error = imageError(err)
			return RegisterView{Check: check}
		}
	}
	u, err := uuid.NewV7()
	if err != nil {
		return RegisterView{Error: "ゲーム ID を振れませんでした: " + err.Error()}
	}
	gameID := u.String()
	err = g.store.CreateGame(ctx, store.NewGame{
		ID: gameID, Title: f.Title, Brand: f.Brand, SaveFolderPath: f.SaveFolderPath, ExePath: f.ExePath, ImageSha256: sha,
		CreatedAt: time.Now(),
	})
	switch {
	case errors.Is(err, store.ErrDuplicateTitle):
		check.Title.Error = duplicateTitleError
		return RegisterView{Check: check}
	case errors.Is(err, store.ErrDuplicateSaveFolder):
		check.SaveFolder.Error = duplicateSaveFolderError
		return RegisterView{Check: check}
	case err != nil:
		g.logger.Error("register game failed", "err", err)
		return RegisterView{Error: "登録できませんでした: " + err.Error()}
	}

	view := RegisterView{Check: check, GameID: gameID}
	view.Legacy, view.Warning = matchLegacy(ctx, g.store, g.logger, gameID, f.Title, "登録")
	return view
}

// remoteSameTitle は、リモートの未取り込みのゲーム（仕様書 8-N1 の一覧）に、title と同じタイトル（8-R1 の比べ方）の
// ゲームがあれば、そのタイトルを返す。接続情報が未設定のとき、コアを借りられないとき、一覧を読めなかったときは、確認を
// 出さずに登録を続けるよう false を返す。設定の保存か終了で読み込みを打ち切ったときだけ、エラーを返して登録を止める。
// 確認を飛ばして登録しないためと、終了のときに閉じていく DB へ書かないため。
func (g *GameService) remoteSameTitle(ctx context.Context, title string) (string, bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	id, c, setup, refused := g.sync.beginRemoteRead(cancel)
	if setup != "" || refused != "" {
		return "", false, nil
	}
	defer g.sync.endRemoteRead(id)
	res, err := c.meta.RemoteGames(ctx)
	// 読み終えた直後に打ち切られると、RemoteGames は nil を返しうるので、ctx でも確かめる
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return "", false, context.Canceled
	}
	if err != nil {
		g.logger.Warn("list remote games for the same title failed", "err", err)
		return "", false, nil
	}
	for _, r := range res.Games {
		if store.SameTitle(r.Title, title) {
			return r.Title, true, nil
		}
	}
	return "", false, nil
}

// matchLegacy は、照合に失敗したら、警告の文を返す。登録（verb）は取り消さない。
func matchLegacy(ctx context.Context, st *store.Store, logger *slog.Logger, gameID, title, verb string) (*LegacyView, string) {
	m, err := legacy.Match(ctx, st, title)
	if err != nil {
		logger.Error("match legacy sessions failed", "gameId", gameID, "err", err)
		return nil, "ゲームは" + verb + "しましたが、旧版のプレイ履歴との照合に失敗しました: " + err.Error()
	}
	return legacyView(m), ""
}

func (g *GameService) cacheImage(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return g.meta.CacheImage(f)
}

// LinkLegacy は、選ばせた旧ゲームを取り込む。押させたことを、仕様書 9-K1 の確認とみなす。
func (g *GameService) LinkLegacy(ctx context.Context, gameID, legacyGameID string) LinkView {
	ctx = context.WithoutCancel(ctx)
	res, err := legacy.Link(ctx, g.store, legacyGameID, gameID)
	if err != nil {
		g.logger.Error("link legacy sessions failed", "gameId", gameID, "legacyGameId", legacyGameID, "err", err)
		return LinkView{Error: "取り込めませんでした: " + err.Error()}
	}
	if res == (legacy.LinkResult{}) {
		// 照合の後に、別の画面や CLI で取り込んだときに当たる
		return LinkView{Error: "この旧ゲームの未紐付けのプレイ履歴はありません（取り込み済みです）"}
	}
	status := fmt.Sprintf("旧版のプレイ履歴を %d 件取り込みました", res.Linked)
	if res.Dropped > 0 {
		status += fmt.Sprintf("（既にある %d 件は取り込まずに旧履歴から消しました）", res.Dropped)
	}
	return LinkView{Status: status}
}

// PickSaveFolder・PickExe・PickImage は、キャンセルされたら空を返す。current があれば、その近くの、あるフォルダから開く。
func (g *GameService) PickSaveFolder(current string) (string, error) {
	return g.pickPath(&application.OpenFileDialogOptions{
		Title: "セーブフォルダを選ぶ", CanChooseDirectories: true, CanCreateDirectories: true, Directory: startDir(current),
	})
}

func (g *GameService) PickExe(current string) (string, error) {
	opts := &application.OpenFileDialogOptions{Title: "ゲーム本体の実行ファイルを選ぶ", CanChooseFiles: true, Directory: startDir(current)}
	if runtime.GOOS == "windows" {
		opts.Filters = []application.FileFilter{{DisplayName: "実行ファイル (*.exe)", Pattern: "*.exe"}}
	}
	return g.pickPath(opts)
}

func (g *GameService) PickImage(current string) (string, error) {
	return g.pickPath(&application.OpenFileDialogOptions{
		Title: "画像を選ぶ", CanChooseFiles: true, Directory: startDir(current),
		Filters: []application.FileFilter{{DisplayName: "画像 (*.png, *.jpg, *.webp)", Pattern: "*.png;*.jpg;*.jpeg;*.webp"}},
	})
}

// startDir は、current から親へたどり、最初にあるフォルダを返す。なければ空を返す。Windows の Wails は、開くフォルダが
// ないとダイアログを出さずにエラーを返すため。まだないセーブフォルダを入れた欄からも開けるようにする。
func startDir(current string) string {
	current = strings.TrimSpace(current)
	if current == "" || !filepath.IsAbs(current) {
		return ""
	}
	for dir := filepath.Clean(current); ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

// pickPath は、キャンセルを空のパスにそろえる。
func (g *GameService) pickPath(opts *application.OpenFileDialogOptions) (string, error) {
	p, err := g.pick(opts)
	if err != nil && err.Error() == dialogCancelled {
		return "", nil
	}
	return p, err
}

// checkForm は、前後の空白を除き、パスを filepath.Clean で整えた値も返す。登録にはこの値を使う。readImage が false なら、
// 画像は絶対パスかどうかだけを確かめる。
func checkForm(form GameForm, readImage bool) (FormCheck, GameForm) {
	f := GameForm{
		Title:          strings.TrimSpace(form.Title),
		Brand:          strings.TrimSpace(form.Brand),
		SaveFolderPath: cleanPath(form.SaveFolderPath),
		ExePath:        cleanPath(form.ExePath),
		ImagePath:      cleanPath(form.ImagePath),
		RemoveImage:    form.RemoveImage,
	}
	var c FormCheck
	if f.Title == "" {
		c.Title.Error = "タイトルを入れてください"
	}
	c.SaveFolder = checkSaveFolder(f.SaveFolderPath)
	c.Exe = checkExe(f.ExePath)
	switch {
	case f.ImagePath == "":
	case !filepath.IsAbs(f.ImagePath):
		c.Image.Error = "絶対パスで入れてください"
	case readImage:
		c.Image = checkImageFile(f.ImagePath)
	}
	return c, f
}

func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// checkSaveFolder は、フォルダがなければ拒否する。ゲームは一度起動してから登録するので、ないのは打ち間違いで、そのまま
// 登録すると確認がいつも「変更なし」になり、セーブが同期されていないことに気づけないため。
func checkSaveFolder(p string) FieldCheck {
	if r := checkAbs(p, "セーブフォルダ"); r.Error != "" {
		return r
	}
	info, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return FieldCheck{Error: "フォルダが見つかりません"}
	case err != nil:
		return FieldCheck{Error: "フォルダを確かめられません: " + err.Error()}
	case !info.IsDir():
		return FieldCheck{Error: "フォルダではなく、ファイルを指しています"}
	}
	return FieldCheck{}
}

// checkExe は、実行ファイルがなければ拒否する。なければ、仕様書 7 章のとおり Push も Pull も拒否されるため。.exe に
// 限るのは、ショートカットやバッチを選ぶと実行中の判定が外れるため。Linux は開発用なので拡張子を問わない。
func checkExe(p string) FieldCheck {
	if r := checkAbs(p, "実行ファイル"); r.Error != "" {
		return r
	}
	info, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return FieldCheck{Error: "実行ファイルが見つかりません"}
	case err != nil:
		return FieldCheck{Error: "実行ファイルを確かめられません: " + err.Error()}
	case !info.Mode().IsRegular():
		return FieldCheck{Error: "通常のファイルではありません"}
	case runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(p), ".exe"):
		return FieldCheck{Error: "拡張子が .exe のファイルを選んでください"}
	}
	return FieldCheck{}
}

func checkAbs(p, label string) FieldCheck {
	switch {
	case p == "":
		return FieldCheck{Error: label + "を入れてください"}
	case !filepath.IsAbs(p):
		return FieldCheck{Error: "絶対パスで入れてください"}
	}
	return FieldCheck{}
}

// checkImageFile は、キャッシュに入れずに 8-I2 を検査する。選び直すたびに、使わない画像をキャッシュに増やさないため。
func checkImageFile(p string) FieldCheck {
	f, err := os.Open(p)
	if err != nil {
		return FieldCheck{Error: imageError(err)}
	}
	defer func() { _ = f.Close() }()
	if err := metasync.CheckImage(f); err != nil {
		return FieldCheck{Error: imageError(err)}
	}
	return FieldCheck{}
}

// imageError は、登録ではキャッシュへの書き込みの失敗も受け取るので、8-I2 と見つからないとき以外は、理由を決めつけずに
// エラーをそのまま出す。
func imageError(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "画像のファイルが見つかりません"
	case errors.Is(err, metasync.ErrImageTooLarge):
		return "10 MiB を超える画像は使えません"
	case errors.Is(err, metasync.ErrImageFormat):
		return "PNG・JPEG・WebP の画像を選んでください"
	}
	return "画像を使えません: " + err.Error()
}

func legacyView(m legacy.MatchResult) *LegacyView {
	if len(m.Candidates) == 0 {
		return nil
	}
	v := &LegacyView{Candidates: []LegacyGameView{}}
	if m.Suggested != nil {
		s := legacyGameView(*m.Suggested)
		v.Suggested = &s
	}
	for _, c := range m.Candidates {
		if m.Suggested != nil && c.ID == m.Suggested.ID {
			continue
		}
		v.Candidates = append(v.Candidates, legacyGameView(c))
	}
	return v
}

func legacyGameView(g legacy.Game) LegacyGameView {
	d := time.Duration(g.TotalSec) * time.Second
	return LegacyGameView{
		ID:    g.ID,
		Title: g.Title,
		Summary: fmt.Sprintf("%d 件・合計 %d 時間 %d 分・最後に遊んだ日時 %s",
			g.Sessions, int(d.Hours()), int(d.Minutes())%60, formatTime(g.LastPlayedAt)),
	}
}
