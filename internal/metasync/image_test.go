package metasync_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/objstore/memstore"
)

// maxImageSize は、仕様書 8-I2・8-V13 の 10 MiB。
const maxImageSize = 10 << 20

var (
	pngMagic  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegMagic = []byte{0xff, 0xd8, 0xff}
	webpMagic = []byte("RIFF\x00\x00\x00\x00WEBP")

	testPNG   = imageBody(pngMagic, "test")
	testImage = sha256Hex(testPNG)
)

// imageBody は、magic で始まり、note で中身を区別する画像の本文を返す。形式は先頭のバイトだけで判定する（ADR）ので、
// 画像として解読できる必要はない。
func imageBody(magic []byte, note string) []byte {
	return append(append([]byte{}, magic...), note...)
}

// imageOfSize は、magic で始まる size バイトの本文を返す。
func imageOfSize(magic []byte, size int) []byte {
	return append(append([]byte{}, magic...), bytes.Repeat([]byte{0}, size-len(magic))...)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// putOrder は、PUT したキーを呼んだ順に返す。
func (e *env) putOrder() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string{}, e.puts...)
}

func (e *env) cachedImage(t *testing.T, sha string) ([]byte, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.imageDir, sha))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		t.Fatalf("read cache %s: %v", sha, err)
	}
	return b, true
}

// cacheFiles は、キャッシュのフォルダにあるファイルの名前を返す。フォルダがなければ空を返す。
func (e *env) cacheFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(e.imageDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read cache dir: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (e *env) setImage(t *testing.T, body []byte, now time.Time) string {
	t.Helper()
	sha, err := e.core.SetImage(context.Background(), testGameID, bytes.NewReader(body), now)
	if err != nil {
		t.Fatalf("SetImage: %v", err)
	}
	return sha
}

// remoteGameJSONWithImage は、ローカルより新しく、imageSha256 が sha の game.json を返す。
func remoteGameJSONWithImage(sha string) string {
	return fmt.Sprintf(`{"id":%q,"title":%q,"imageSha256":%q,"createdAt":%q,"updatedAt":%q}`,
		testGameID, remoteTitle, sha, olderStamp, newerStamp)
}

func TestSyncImage(t *testing.T) {
	ctx := context.Background()
	later := testPlayedAt.Add(time.Hour)

	t.Run("8-I1 画像を PUT してから game.json を PUT する", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, later)

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoUploaded, Image: metasync.ImageUploaded}, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{imageKey(sha), gameKey}, e.putOrder()); diff != "" {
			t.Errorf("PUT したキーの順 (-want +got):\n%s", diff)
		}
		if body := e.remoteBody(t, imageKey(sha)); body != string(testPNG) {
			t.Errorf("リモートの画像が違う: %q", body)
		}
	})

	t.Run("8-I1 画像の PUT に失敗したら、game.json を PUT しない", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, later)
		errInjected := errors.New("injected")
		e.remote.Before = func(op memstore.Op, key string) error {
			if op == memstore.OpPut && key == imageKey(sha) {
				return errInjected
			}
			if op == memstore.OpPut && key == gameKey {
				t.Errorf("game.json を PUT した")
			}
			return nil
		}

		if _, err := e.core.Sync(ctx, testGameID); !errors.Is(err, errInjected) {
			t.Errorf("Sync = %v, want %v", err, errInjected)
		}
	})

	t.Run("8-I1 リモートに画像があれば PUT しない", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, later)
		e.putRemote(imageKey(sha), string(testPNG))

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoUploaded, Image: metasync.ImageUnchanged}, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{gameKey}, e.putOrder()); diff != "" {
			t.Errorf("PUT したキー (-want +got):\n%s", diff)
		}
	})

	t.Run("8-I3 game.json が指す画像がキャッシュになければ取得する", func(t *testing.T) {
		e := newBareEnv(t)
		e.putRemote(gameKey, remoteGameJSONWithImage(testImage))
		e.putRemote(imageKey(testImage), string(testPNG))

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoDownloaded, Image: metasync.ImageDownloaded}, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		if b, ok := e.cachedImage(t, testImage); !ok || !bytes.Equal(b, testPNG) {
			t.Errorf("キャッシュの画像 = %q (ok %v), want %q", b, ok, testPNG)
		}
	})

	t.Run("8-I3 game.json が指す画像がキャッシュにあれば取得しない", func(t *testing.T) {
		e := newBareEnv(t)
		e.setImage(t, testPNG, testPlayedAt) // キャッシュに入れる。DB はこの後リモートの game.json で置き換わる
		e.putRemote(gameKey, remoteGameJSONWithImage(testImage))
		e.putRemote(imageKey(testImage), string(testPNG))

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoDownloaded, Image: metasync.ImageUnchanged}, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		for _, key := range e.getKeys() {
			if key == imageKey(testImage) {
				t.Errorf("キャッシュにある画像を GET した")
			}
		}
	})

	tooLarge := imageOfSize(pngMagic, maxImageSize+1)
	gif := imageBody([]byte("GIF89a"), "gif")
	invalid := []struct {
		name string
		key  string
		body []byte
	}{
		{"8-V12 中身の sha256 がキーと違う画像はキャッシュに入れない", testImage, imageBody(pngMagic, "other")},
		{"8-V13 10 MiB を超える画像はキャッシュに入れない", sha256Hex(tooLarge), tooLarge},
		{"8-V14 PNG・JPEG・WebP でない画像はキャッシュに入れない", sha256Hex(gif), gif},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			e := newBareEnv(t)
			e.putRemote(gameKey, remoteGameJSONWithImage(tt.key))
			e.putRemote(imageKey(tt.key), string(tt.body))

			got, err := e.core.Sync(ctx, testGameID)
			if err != nil {
				t.Fatalf("Sync: %v", err)
			}
			if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoDownloaded, Image: metasync.ImageInvalid}, got); diff != "" {
				t.Errorf("Result (-want +got):\n%s", diff)
			}
			if files := e.cacheFiles(t); len(files) != 0 {
				t.Errorf("キャッシュに入れた: %v", files)
			}
		})
	}

	t.Run("8-I4 キャッシュの画像の中身が sha256 と違えば、画像を PUT せずに game.json を PUT する", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, later)
		path := filepath.Join(e.imageDir, sha)
		if err := os.WriteFile(path, imageBody(pngMagic, "corrupted"), 0o600); err != nil {
			t.Fatalf("corrupt cache: %v", err)
		}

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		if diff := cmp.Diff(metasync.Result{GameInfo: metasync.GameInfoUploaded, Image: metasync.ImageMissing}, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{gameKey}, e.putOrder()); diff != "" {
			t.Errorf("PUT したキー (-want +got):\n%s", diff)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("壊れたキャッシュの画像が残っている: %v", err)
		}
	})

	t.Run("8-I4 画像がキャッシュにもリモートにもなければ、imageSha256 を入れたまま game.json を PUT する", func(t *testing.T) {
		e := newBareEnv(t)
		execDB(t, e.dbPath, `UPDATE games SET image_sha256 = ? WHERE id = ?`, testImage, testGameID)
		e.addSession(t, sessionA, 60)

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		want := metasync.Result{GameInfo: metasync.GameInfoUploaded, Image: metasync.ImageMissing, UploadedSessions: 1}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
		if body := e.remoteBody(t, gameKey); !strings.Contains(body, `"imageSha256":"`+testImage+`"`) {
			t.Errorf("game.json に imageSha256 がない: %s", body)
		}
		if got := e.localGameInfo(t).ImageSha256; got != testImage {
			t.Errorf("DB の imageSha256 = %q, want %q", got, testImage)
		}
	})

	t.Run("8章/画像/取得する画像がリモートになければ、画像なしで続ける", func(t *testing.T) {
		e := newBareEnv(t)
		e.putRemote(gameKey, remoteGameJSONWithImage(testImage))
		e.putRemoteSession(t, sessionA, 60)

		got, err := e.core.Sync(ctx, testGameID)
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
		want := metasync.Result{GameInfo: metasync.GameInfoDownloaded, Image: metasync.ImageMissing, DownloadedSessions: 1}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Result (-want +got):\n%s", diff)
		}
	})

	t.Run("8章/画像/画像の GET に失敗したら、プレイ履歴を同期せずにエラーを返す", func(t *testing.T) {
		e := newBareEnv(t)
		e.putRemote(gameKey, remoteGameJSONWithImage(testImage))
		e.putRemote(imageKey(testImage), string(testPNG))
		e.addSession(t, sessionA, 60)
		errInjected := errors.New("injected")
		e.remote.Before = func(op memstore.Op, key string) error {
			if op == memstore.OpGet && key == imageKey(testImage) {
				return errInjected
			}
			if strings.Contains(key, "/sessions/") {
				t.Errorf("プレイ履歴を同期した: op %d, key %s", op, key)
			}
			return nil
		}

		if _, err := e.core.Sync(ctx, testGameID); !errors.Is(err, errInjected) {
			t.Errorf("Sync = %v, want %v", err, errInjected)
		}
	})

	t.Run("8章/画像/画像を変えても、古い画像を削除しない", func(t *testing.T) {
		e := newBareEnv(t)
		first := e.setImage(t, testPNG, later)
		if _, err := e.core.Sync(ctx, testGameID); err != nil {
			t.Fatalf("Sync 1: %v", err)
		}
		e.remote.Before = func(op memstore.Op, key string) error {
			if op == memstore.OpDelete {
				t.Errorf("削除した: %s", key)
			}
			return nil
		}
		second := e.setImage(t, imageBody(jpegMagic, "second"), later.Add(time.Hour))
		if _, err := e.core.Sync(ctx, testGameID); err != nil {
			t.Fatalf("Sync 2: %v", err)
		}

		for _, sha := range []string{first, second} {
			e.remoteBody(t, imageKey(sha))
		}
	})

	t.Run("8章/画像/2 台の PC で、設定した画像が相手のキャッシュに入る", func(t *testing.T) {
		remote := memstore.New()
		pcA, pcB := newEnvOn(t, remote), newEnvOn(t, remote)
		sha := pcA.setImage(t, testPNG, later)
		for _, pc := range []*env{pcA, pcB} {
			if _, err := pc.core.Sync(ctx, testGameID); err != nil {
				t.Fatalf("Sync: %v", err)
			}
		}

		if got := pcB.localGameInfo(t).ImageSha256; got != sha {
			t.Errorf("PC B の imageSha256 = %q, want %q", got, sha)
		}
		if b, ok := pcB.cachedImage(t, sha); !ok || !bytes.Equal(b, testPNG) {
			t.Errorf("PC B のキャッシュの画像 = %q (ok %v), want %q", b, ok, testPNG)
		}
	})
}

// imageCheckCases は、CheckImage と CacheImage で同じ 8-I2 の検査をしていることを確かめるために、両方で使う。
// want が nil なら受け入れる。呼び出し側が拒否の理由を利用者に伝えられるよう、大きさと形式を別のエラーで返すことも確かめる。
var imageCheckCases = []struct {
	name string
	body []byte
	want error
}{
	{"8-I2 PNG の画像を受け入れる", imageBody(pngMagic, "png"), nil},
	{"8-I2 JPEG の画像を受け入れる", imageBody(jpegMagic, "jpeg"), nil},
	{"8-I2 WebP の画像を受け入れる", imageBody(webpMagic, "webp"), nil},
	{"8-I2 ちょうど 10 MiB の画像を受け入れる", imageOfSize(pngMagic, maxImageSize), nil},
	{"8-I2 10 MiB を超える画像を拒否する", imageOfSize(pngMagic, maxImageSize+1), metasync.ErrImageTooLarge},
	{"8-I2 GIF の画像を拒否する", imageBody([]byte("GIF89a"), "gif"), metasync.ErrImageFormat},
	{"8-I2 WebP でない RIFF を拒否する", imageBody([]byte("RIFF\x00\x00\x00\x00WAVE"), "wav"), metasync.ErrImageFormat},
	{"8-I2 先頭が足りない PNG を拒否する", pngMagic[:7], metasync.ErrImageFormat},
	{"8-I2 空の画像を拒否する", nil, metasync.ErrImageFormat},
}

func TestCheckImage(t *testing.T) {
	for _, tt := range imageCheckCases {
		t.Run(tt.name, func(t *testing.T) {
			if err := metasync.CheckImage(bytes.NewReader(tt.body)); !errors.Is(err, tt.want) {
				t.Errorf("CheckImage = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCacheImage(t *testing.T) {
	for _, tt := range imageCheckCases {
		t.Run(tt.name, func(t *testing.T) {
			e := newBareEnv(t)

			sha, err := e.core.CacheImage(bytes.NewReader(tt.body))
			if tt.want != nil {
				if !errors.Is(err, tt.want) {
					t.Errorf("CacheImage = %v, want %v", err, tt.want)
				}
				if files := e.cacheFiles(t); len(files) != 0 {
					t.Errorf("キャッシュに入れた: %v", files)
				}
				return
			}
			if err != nil {
				t.Fatalf("CacheImage: %v", err)
			}
			if want := sha256Hex(tt.body); sha != want {
				t.Errorf("sha256 = %s, want %s", sha, want)
			}
			if b, ok := e.cachedImage(t, sha); !ok || !bytes.Equal(b, tt.body) {
				t.Errorf("キャッシュの画像が違う (ok %v, %d バイト)", ok, len(b))
			}
			if diff := cmp.Diff([]string{sha}, e.cacheFiles(t)); diff != "" {
				t.Errorf("キャッシュのファイル (-want +got):\n%s", diff)
			}
		})
	}

	// Windows では、開かれているファイルへのリネームが失敗するので、キャッシュにある画像は書き直さない
	t.Run("8章/画像/キャッシュにある画像は書き直さない", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, testPlayedAt)
		path := filepath.Join(e.imageDir, sha)
		old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("chtimes: %v", err)
		}

		if _, err := e.core.CacheImage(bytes.NewReader(testPNG)); err != nil {
			t.Fatalf("CacheImage: %v", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if !info.ModTime().Equal(old) {
			t.Errorf("書き直した: mtime %v", info.ModTime())
		}
	})
}

func TestCachedImage(t *testing.T) {
	t.Run("8章/画像/CachedImage はキャッシュに入れた画像のパスを返す", func(t *testing.T) {
		e := newBareEnv(t)
		sha := e.setImage(t, testPNG, testPlayedAt)

		path, err := e.core.CachedImage(sha)
		if err != nil {
			t.Fatalf("CachedImage: %v", err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !bytes.Equal(b, testPNG) {
			t.Errorf("返したパスの中身が違う: %q", b)
		}
	})

	t.Run("8章/画像/CachedImage はキャッシュにない画像を fs.ErrNotExist にする", func(t *testing.T) {
		e := newBareEnv(t)

		if _, err := e.core.CachedImage(testImage); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("CachedImage = %v, want fs.ErrNotExist", err)
		}
	})

	t.Run("8章/画像/CachedImage はシンボリックリンクを fs.ErrNotExist にする", func(t *testing.T) {
		e := newBareEnv(t)
		outside := filepath.Join(t.TempDir(), "outside.png")
		if err := os.WriteFile(outside, testPNG, 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
		if err := os.MkdirAll(e.imageDir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Symlink(outside, filepath.Join(e.imageDir, testImage)); err != nil {
			t.Skipf("symlink を作れない（Windows では開発者モードが要る）: %v", err)
		}

		if path, err := e.core.CachedImage(testImage); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("CachedImage = %q, %v, want fs.ErrNotExist", path, err)
		}
	})

	t.Run("8章/画像/CachedImage は sha256 の表記でなければエラーにする", func(t *testing.T) {
		e := newBareEnv(t)
		// キャッシュのフォルダの外を指す名前と、フォルダの中にあっても sha256 の表記でない名前を拒否する
		if err := os.MkdirAll(e.imageDir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(e.imageDir, "not-sha"), testPNG, 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
		for _, sha := range []string{
			"",
			"not-sha",
			"../" + testImage[3:],
			strings.ToUpper(testImage),
			testImage[:63],
			testImage + "0",
		} {
			if path, err := e.core.CachedImage(sha); err == nil {
				t.Errorf("CachedImage(%q) = %q, want エラー", sha, path)
			} else if errors.Is(err, fs.ErrNotExist) {
				t.Errorf("CachedImage(%q) = %v, want fs.ErrNotExist でないエラー", sha, err)
			}
		}
	})
}

func TestSetImage(t *testing.T) {
	later := testPlayedAt.Add(time.Hour)

	t.Run("8章/画像/登録していないゲームには、画像をキャッシュに残さない", func(t *testing.T) {
		e := newBareEnv(t)

		if _, err := e.core.SetImage(t.Context(), "0192d4e8-0000-7000-8000-0000000000ff", bytes.NewReader(testPNG), later); err == nil {
			t.Error("SetImage がエラーを返さなかった")
		}
		if files := e.cacheFiles(t); len(files) != 0 {
			t.Errorf("キャッシュに入れた: %v", files)
		}
	})

	t.Run("8章/画像/nil を渡すと画像を外す", func(t *testing.T) {
		e := newBareEnv(t)
		e.setImage(t, testPNG, later)

		sha, err := e.core.SetImage(t.Context(), testGameID, nil, later.Add(time.Hour))
		if err != nil {
			t.Fatalf("SetImage: %v", err)
		}
		if sha != "" {
			t.Errorf("sha256 = %q, want 空", sha)
		}
		if got := e.localGameInfo(t).ImageSha256; got != "" {
			t.Errorf("imageSha256 = %q, want 空", got)
		}
	})
}
