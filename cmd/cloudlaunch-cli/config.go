// config のコマンド（R2 の接続情報と deviceName、仕様書 3 章）。値の検証と保存は settings が行い、ここは端末で尋ねて出すだけにする。
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"

	"github.com/fuyu28/CloudLaunch_v3/internal/platform"
	"github.com/fuyu28/CloudLaunch_v3/internal/settings"
	"github.com/fuyu28/CloudLaunch_v3/internal/store"
)

func openSettings(ctx context.Context, name string, args []string, addFlags func(*flag.FlagSet)) (*settings.Settings, *store.Store, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	dataDir := addDataDirFlag(fs)
	if addFlags != nil {
		addFlags(fs)
	}
	if err := fs.Parse(args); err != nil {
		return nil, nil, err
	}
	s, dir, err := openStore(ctx, *dataDir)
	if err != nil {
		return nil, nil, err
	}
	return newSettings(s, dir), s, nil
}

// newSettings は、config で書く資格情報と、status・push などで読む資格情報の置き場所を揃えるため、CLI のどこからもこれで作る。
func newSettings(s *store.Store, dir string) *settings.Settings {
	return settings.New(settings.Config{Local: s, Credentials: platform.NewCredentialStore(platform.R2CredentialTarget, dir)})
}

// prompter は、Enter だけなら今の値を返す。GUI の設定画面が、保存した値を入力欄に入れてから保存させるのと揃える。
type prompter struct {
	in  *bufio.Reader
	out io.Writer
}

// newPrompter は、標準入力が端末でなければ拒否する。シークレットは端末でないと読めない（term.ReadPassword）ので、ほかの項目を
// 入れさせた後で失敗させないよう、最初に確かめる。config device-name もパイプで受け付けず、2 つのコマンドの振る舞いを揃える。
func newPrompter(out io.Writer) (prompter, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return prompter{}, errors.New("config は端末から実行してください。値は対話で尋ねます")
	}
	return prompter{in: bufio.NewReader(os.Stdin), out: out}, nil
}

func (p prompter) ask(label, current string) (string, error) {
	if current == "" {
		_, _ = fmt.Fprintf(p.out, "%s: ", label)
	} else {
		_, _ = fmt.Fprintf(p.out, "%s [%s]: ", label, current)
	}
	line, err := p.in.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read %s: %w", label, err)
	}
	if v := strings.TrimSpace(line); v != "" {
		return v, nil
	}
	return current, nil
}

// askSecret は、入力を画面に出さずに読む。空なら空を返し、SaveRemote が保存してある値を残す。
func (p prompter) askSecret(label string, saved bool) (string, error) {
	if saved {
		_, _ = fmt.Fprintf(p.out, "%s [保存済み]: ", label)
	} else {
		_, _ = fmt.Fprintf(p.out, "%s: ", label)
	}
	fd := int(os.Stdin.Fd())
	// ReadPassword はエコーを切るが、入力中に Ctrl-C で終わると戻さないので、端末に打った文字が出ないまま残る
	if state, err := term.GetState(fd); err == nil {
		interrupted := make(chan os.Signal, 1)
		signal.Notify(interrupted, os.Interrupt)
		done := make(chan struct{})
		defer func() {
			signal.Stop(interrupted)
			close(done)
		}()
		go func() {
			select {
			case <-interrupted:
				_ = term.Restore(fd, state)
				_, _ = fmt.Fprintln(p.out)
				os.Exit(130)
			case <-done:
			}
		}()
	}
	b, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(p.out)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", label, err)
	}
	return strings.TrimSpace(string(b)), nil
}

// passedFlags は、値ではなく渡したかどうかで見る。空の値を渡して項目を空にできるようにするため。
func passedFlags(fs *flag.FlagSet) map[string]bool {
	passed := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { passed[f.Name] = true })
	return passed
}

// configRemote は、全部を尋ね終えてから SaveRemote でまとめて検証して保存する。何も変えなければ保存しない。
// --endpoint・--bucket・--region のどれかを渡すと尋ねずに保存する。
func configRemote(ctx context.Context, args []string, stdout io.Writer) error {
	var flags settings.RemoteInput
	var fset *flag.FlagSet
	set, s, err := openSettings(ctx, "config remote", args, func(fs *flag.FlagSet) {
		fset = fs
		fs.StringVar(&flags.Endpoint, "endpoint", "", "エンドポイント。--endpoint・--bucket・--region のどれかを渡すと、尋ねずに保存する")
		fs.StringVar(&flags.Bucket, "bucket", "", "バケット")
		fs.StringVar(&flags.Region, "region", "", "Region（R2 は auto）")
	})
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	if passed := passedFlags(fset); passed["endpoint"] || passed["bucket"] || passed["region"] {
		return configRemoteFromFlags(ctx, set, flags, passed, stdout)
	}
	p, err := newPrompter(stdout)
	if err != nil {
		return err
	}
	// 保存した値を読めなくても、入れ直して保存すれば直るので、今の値を出さずに尋ねる。GUI の設定画面と揃える
	saved, err := set.SavedRemote(ctx)
	if err != nil {
		saved = settings.SavedRemote{}
		_, _ = fmt.Fprintf(stdout, "保存した接続情報を読めませんでした。入れ直してください: %v\n", err)
	}

	in := settings.RemoteInput{}
	for _, q := range []struct {
		label   string
		current string
		dst     *string
	}{
		{"エンドポイント", saved.Endpoint, &in.Endpoint},
		{"バケット", saved.Bucket, &in.Bucket},
		// Enter だけでは今の値が残り、空に戻せないので、「空なら auto」ではなく値で案内する
		{"Region（R2 は auto）", saved.Region, &in.Region},
		{"アクセスキー ID", saved.AccessKeyID, &in.AccessKeyID},
	} {
		if *q.dst, err = p.ask(q.label, q.current); err != nil {
			return err
		}
	}
	if in.SecretAccessKey, err = p.askSecret("シークレットアクセスキー", saved.HasSecret); err != nil {
		return err
	}

	if in.SecretAccessKey == "" && in.Endpoint == saved.Endpoint && in.Bucket == saved.Bucket &&
		in.Region == saved.Region && in.AccessKeyID == saved.AccessKeyID {
		_, err = fmt.Fprintln(stdout, "変更しなかったので、保存しませんでした")
		return err
	}
	if err := set.SaveRemote(ctx, in); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "保存しました")
	return err
}

// configRemoteFromFlags は、渡さなかったフラグの項目を今の値のままにする。アクセスキーはフラグで受け取らず、保存してあるものを
// 使う。コマンドラインの引数はシェルの履歴やプロセスの一覧に残るので、シークレットは対話でだけ入れる。
func configRemoteFromFlags(ctx context.Context, set *settings.Settings, flags settings.RemoteInput, passed map[string]bool, stdout io.Writer) error {
	saved, err := set.SavedRemote(ctx)
	if err != nil {
		return err
	}
	if saved.AccessKeyID == "" || !saved.HasSecret {
		return errors.New("アクセスキーが保存されていません。先に、フラグを付けずに config remote を端末から実行してください")
	}
	pick := func(name, flagValue, savedValue string) string {
		if passed[name] {
			return flagValue
		}
		return savedValue
	}
	in := settings.RemoteInput{
		Endpoint:    pick("endpoint", flags.Endpoint, saved.Endpoint),
		Bucket:      pick("bucket", flags.Bucket, saved.Bucket),
		Region:      pick("region", flags.Region, saved.Region),
		AccessKeyID: saved.AccessKeyID,
	}
	if err := set.SaveRemote(ctx, in); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "保存しました")
	return err
}

// configDeviceName は、何も変えなければ保存しない。保存していないときに出したホスト名を Enter だけで書くと、ホスト名を変えても
// 古い名前が残るため。--name を渡すと尋ねずに保存する。
func configDeviceName(ctx context.Context, args []string, stdout io.Writer) error {
	var flagName string
	var fset *flag.FlagSet
	set, s, err := openSettings(ctx, "config device-name", args, func(fs *flag.FlagSet) {
		fset = fs
		fs.StringVar(&flagName, "name", "", "deviceName。渡すと、尋ねずに保存する")
	})
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	if passedFlags(fset)["name"] {
		if err := set.SaveDeviceName(ctx, flagName); err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "保存しました")
		return err
	}
	p, err := newPrompter(stdout)
	if err != nil {
		return err
	}
	// ホスト名が検証を通らなければ、今の値を出さずに尋ね、入れた名前を保存して直せるようにする
	current, err := set.DeviceName(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "今の deviceName を決められません: %v\n", err)
	}
	name, err := p.ask("deviceName", current)
	if err != nil {
		return err
	}
	if name == current {
		_, err = fmt.Fprintln(stdout, "変更しなかったので、保存しませんでした")
		return err
	}
	if err := set.SaveDeviceName(ctx, name); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "保存しました")
	return err
}

// configShow は、シークレットを出さず、保存してあるかだけを出す。
func configShow(ctx context.Context, args []string, stdout io.Writer) error {
	set, s, err := openSettings(ctx, "config show", args, nil)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	r, err := set.SavedRemote(ctx)
	if err != nil {
		return err
	}
	secret := "なし"
	if r.HasSecret {
		secret = "保存済み"
	}
	region := r.Region
	if region == "" {
		region = "-（auto）"
	}
	device, deviceErr := set.DeviceName(ctx)
	if deviceErr != nil {
		device = "決められません: " + deviceErr.Error()
	}
	if _, err := fmt.Fprintf(stdout, "エンドポイント: %s\nバケット: %s\nRegion: %s\nアクセスキー ID: %s\nシークレットアクセスキー: %s\ndeviceName: %s\n",
		orDash(r.Endpoint), orDash(r.Bucket), region, orDash(r.AccessKeyID), secret, device); err != nil {
		return err
	}
	// settings.Remote が ErrRemoteNotConfigured を返す条件と同じ
	if r.Endpoint == "" || r.Bucket == "" || r.AccessKeyID == "" || !r.HasSecret {
		if _, err := fmt.Fprintln(stdout, "接続情報は未設定です。cloudlaunch-cli config remote で入れてください"); err != nil {
			return err
		}
	}
	return nil
}
