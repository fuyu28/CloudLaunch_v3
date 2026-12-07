// 設定画面（R2 の接続情報と deviceName、仕様書 3 章。ログのフォルダを開く操作）。保存したら、再起動せずにコアを作り直して
// 差し替え、接続情報なら R2 につながるかを確かめる。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/fuyu28/CloudLaunch_v3/internal/objstore"
	"github.com/fuyu28/CloudLaunch_v3/internal/settings"
)

type SettingsService struct {
	settings *settings.Settings
	sync     *SyncService
	open     func(ctx context.Context) (cores, setupErrors)
	logger   *slog.Logger
	logPath  string
	// selectFile は、Wails のアプリを作った後に入れる。サービスはアプリより先に作るため
	selectFile func(path string) error
}

// SettingsView は、設定画面に出す値。シークレットは WebView に渡さず、保存してあるかだけを渡す。
type SettingsView struct {
	Endpoint    string `json:"endpoint"`
	Region      string `json:"region"`
	Bucket      string `json:"bucket"`
	AccessKeyID string `json:"accessKeyId"`
	SecretSaved bool   `json:"secretSaved"`
	DeviceName  string `json:"deviceName"`
	// RemoteError と DeviceError は、その欄の値を読めなかったときに入る。読めなくても、入れ直して保存すれば直るので、
	// 欄は空のまま出す
	RemoteError string `json:"remoteError"`
	DeviceError string `json:"deviceError"`
	LogPath     string `json:"logPath"`
}

// RemoteForm は、設定画面で入れた接続情報。SecretAccessKey が空なら、保存してある値を残す。
type RemoteForm struct {
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
}

// SaveView は、保存の結果。Status と Error はどちらか一方だけが入る。Warning は、保存はできたが手を打つ必要のあることで、
// Status と一緒に入る。Error に入れると、設定画面が保存に失敗したと扱い、読み直しと保存の通知をしないため分ける。
type SaveView struct {
	Status  string `json:"status"`
	Error   string `json:"error"`
	Warning string `json:"warning"`
}

// checkTimeout は、応答のないホストに向けたときに、SDK の再試行で保存の結果がいつまでも返らないようにする上限。
const checkTimeout = 15 * time.Second

func (v *SettingsService) Load(ctx context.Context) SettingsView {
	view := SettingsView{LogPath: v.logPath}
	if r, err := v.settings.SavedRemote(ctx); err != nil {
		v.logger.Error("read settings failed", "err", err)
		view.RemoteError = "保存した接続情報を読めませんでした。入れ直して保存してください: " + err.Error()
	} else {
		view.Endpoint, view.Region, view.Bucket, view.AccessKeyID, view.SecretSaved = r.Endpoint, r.Region, r.Bucket, r.AccessKeyID, r.HasSecret
	}
	if name, err := v.settings.DeviceName(ctx); err != nil {
		v.logger.Error("read device name failed", "err", err)
		view.DeviceError = "deviceName を決められませんでした。入れて保存してください: " + err.Error()
	} else {
		view.DeviceName = name
	}
	return view
}

// SaveRemote は、保存してコアを作り直した後に、新しい接続情報で R2 につながるかを確かめる。つながらなくても、保存した値は
// 残す。つながらない理由が、接続情報ではなくネットワークの一時的な不調でありうるため。
func (v *SettingsService) SaveRemote(ctx context.Context, f RemoteForm) SaveView {
	view, c, setup := v.save(ctx, func(ctx context.Context) error {
		return v.settings.SaveRemote(ctx, settings.RemoteInput{
			Endpoint: f.Endpoint, Region: f.Region, Bucket: f.Bucket, AccessKeyID: f.AccessKeyID, SecretAccessKey: f.SecretAccessKey,
		})
	})
	if c == nil || c.remote == nil {
		return view
	}
	// 読むだけで書き込みを途中で止める心配がないので、save と違い、呼び出しが取り消されたら止める
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if err := c.remote.Check(ctx); err != nil {
		v.logger.Warn("remote check failed", "err", err)
		// バケット名は、settings が保存するときの正規化（前後の空白を除く）に合わせる
		view.Warning = "R2 につながりません: " + checkMessage(err, strings.TrimSpace(f.Bucket))
		return view
	}
	// deviceName を決められないときは、同期できない理由の直後に、つながったと続けない
	if setup.ok() {
		view.Status += "。R2 につながりました"
	}
	return view
}

func checkMessage(err error, bucket string) string {
	switch {
	case errors.Is(err, objstore.ErrAccessDenied):
		// 使えるバケットを限ったキーでは、R2 はないバケットにも 403 を返すので、バケット名の誤りもここに入る
		return "アクセスキー ID・シークレットアクセスキー・バケット名のどれかが違うか、このキーにバケット「" + bucket + "」を読む権限がありません"
	case errors.Is(err, objstore.ErrBucketNotFound):
		return "バケット「" + bucket + "」がありません"
	case errors.Is(err, objstore.ErrBadRequest):
		return "R2 が接続情報を受け付けません。アクセスキー ID の長さ（コピーで欠けていないか）と Region を確かめてください"
	case errors.Is(err, objstore.ErrUnreachable):
		return "エンドポイントに届きません。エンドポイントの URL とネットワークを確かめてください"
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("%d 秒以内に応答がありませんでした", int(checkTimeout.Seconds()))
	default:
		return err.Error()
	}
}

// OpenLogs は、ログのフォルダを gui.log を選んだ状態で開く。開けたときは空を返す。Windows では、explorer が窓を開けなくても
// エラーを返さない。Wails が explorer の終了コードを見ないため。
func (v *SettingsService) OpenLogs() SaveView {
	if err := v.selectFile(v.logPath); err != nil {
		return SaveView{Error: "ログのフォルダを開けませんでした: " + err.Error()}
	}
	return SaveView{}
}

func (v *SettingsService) SaveDeviceName(ctx context.Context, name string) SaveView {
	view, _, _ := v.save(ctx, func(ctx context.Context) error { return v.settings.SaveDeviceName(ctx, name) })
	return view
}

// save は、終了の処理を始めた後か、確認中か転送中のゲームがあれば、何も書かずに拒否する。走っている操作のコアと表示が
// 食い違わないようにするため。書けなければ、コアを差し替えない。保存できたときだけ、作り直したコアと、用意できなかった理由を返す。
func (v *SettingsService) save(ctx context.Context, write func(context.Context) error) (SaveView, *cores, setupErrors) {
	// 画面の再読み込みなどで呼び出しが取り消されても、書き込みとコアの作り直しを途中で止めない。止めると、取り消しのエラーが
	// 同期の設定のエラーとして残り、保存し直すか再起動するまで確認できなくなる
	ctx = context.WithoutCancel(ctx)
	if refused := v.sync.beginReplace(); refused != "" {
		return SaveView{Error: refused}, nil, setupErrors{}
	}
	if err := write(ctx); err != nil {
		v.sync.endReplace(nil, setupErrors{})
		if errors.Is(err, settings.ErrInvalidSettings) {
			return SaveView{Error: "入力を確かめてください: " + err.Error()}, nil, setupErrors{}
		}
		v.logger.Error("save settings failed", "err", err)
		return SaveView{Error: "保存できませんでした: " + err.Error()}, nil, setupErrors{}
	}
	c, setup := v.open(ctx)
	v.sync.endReplace(&c, setup)
	if !setup.ok() {
		setup.log(v.logger)
		return SaveView{Status: "保存しました。" + setupMessage(setup)}, &c, setup
	}
	return SaveView{Status: "保存しました"}, &c, setup
}
