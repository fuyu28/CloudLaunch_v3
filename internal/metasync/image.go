// ゲームの画像の同期とキャッシュ（仕様書 8 章「画像」）。画像は sha256 をキーにして、リモートの images/ と、ローカルの
// キャッシュのフォルダに、変換せずに置く。
package metasync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// maxImageSize は、仕様書 8-I2・8-V13 の 10 MiB。
const maxImageSize = 10 << 20

var (
	// ErrImageTooLarge と ErrImageFormat は、8-I2 で拒否した理由。画像を設定する画面が、理由を分けて伝えるために使う
	ErrImageTooLarge = errors.New("image exceeds 10 MiB")
	ErrImageFormat   = errors.New("image is not PNG, JPEG or WebP")
)

var (
	pngMagic  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegMagic = []byte{0xff, 0xd8, 0xff}
)

func (c *Core) imagePath(sha string) string {
	return filepath.Join(c.cfg.ImageDir, sha)
}

// CacheImage は、画像を検証して（仕様書 8-I2）キャッシュに入れ、sha256 を返す。上限の 1 バイト先までしか読まない。
// リモートには触れない。リモートへは、次の同期で game.json を PUT する前に PUT する（8-I1）。
func (c *Core) CacheImage(r io.Reader) (string, error) {
	body, err := readCheckedImage(r)
	if err != nil {
		return "", err
	}
	sha := sha256Hex(body)
	// Windows では、表示や同期で開かれているファイルへのリネームが失敗するので、すでにあれば書き直さない
	if _, err := os.Stat(c.imagePath(sha)); err == nil {
		return sha, nil
	}
	if err := c.writeCache(sha, body); err != nil {
		return "", err
	}
	return sha, nil
}

// SetImage は、画像をキャッシュに入れて、DB のゲーム情報の imageSha256 にし、sha256 を返す。r が nil なら画像を外して空を返す。
// リモートには触れず、次の同期で反映する（仕様書 8-M2）。
func (c *Core) SetImage(ctx context.Context, gameID string, r io.Reader, now time.Time) (string, error) {
	// 登録していないゲームの ID を打ち間違えたときに、どこからも参照されない画像をキャッシュに残さない
	if _, err := c.cfg.Local.GameInfo(ctx, gameID); err != nil {
		return "", err
	}
	var sha string
	if r != nil {
		var err error
		if sha, err = c.CacheImage(r); err != nil {
			return "", err
		}
	}
	if err := c.cfg.Local.SetImageSha256(ctx, gameID, sha, now); err != nil {
		return "", err
	}
	return sha, nil
}

// CachedImage は、キャッシュにある sha の画像のパスを返す。キャッシュになければ fs.ErrNotExist を包んで返す。中身が sha と
// 一致するか（8-I4）は確かめない。sha が sha256 の表記でなければエラーにし、キャッシュのフォルダの外を指すパスを返さない。
func (c *Core) CachedImage(sha string) (string, error) {
	if !ValidSHA256(sha) {
		return "", fmt.Errorf("image %q: not a sha256 hex", sha)
	}
	path := c.imagePath(sha)
	// キャッシュに置かれたリンクから外のファイルを返さないよう、リンクをたどらずに調べ、通常のファイルだけを返す
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("stat cached image: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("cached image %s: %w", sha, fs.ErrNotExist)
	}
	return path, nil
}

// CheckImage は、CacheImage と同じく画像を検証する（仕様書 8-I2）が、キャッシュには入れない。上限の 1 バイト先までしか読まない。
func CheckImage(r io.Reader) error {
	_, err := readCheckedImage(r)
	return err
}

func readCheckedImage(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxImageSize+1))
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}
	if err := checkImage(body); err != nil {
		return nil, fmt.Errorf("8-I2: %w", err)
	}
	return body, nil
}

// checkImage は、大きさと形式を確かめる。形式は先頭のバイトだけで判定し、画像として解読できるかは確かめない。
func checkImage(body []byte) error {
	if len(body) > maxImageSize {
		return ErrImageTooLarge
	}
	webp := len(body) >= 12 && string(body[:4]) == "RIFF" && string(body[8:12]) == "WEBP"
	if !bytes.HasPrefix(body, pngMagic) && !bytes.HasPrefix(body, jpegMagic) && !webp {
		return ErrImageFormat
	}
	return nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// writeCache は、同じフォルダの一時ファイルに書いてからリネームする。途中まで書いたファイルを sha256 の名前で残さないため。
// キャッシュはリモートから取り直せるので、fsync はしない。
func (c *Core) writeCache(sha string, body []byte) error {
	if err := os.MkdirAll(c.cfg.ImageDir, 0o700); err != nil {
		return fmt.Errorf("create image cache dir: %w", err)
	}
	f, err := os.CreateTemp(c.cfg.ImageDir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create image cache file: %w", err)
	}
	_, werr := f.Write(body)
	if err := errors.Join(werr, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return fmt.Errorf("write image cache file: %w", err)
	}
	if err := os.Rename(f.Name(), c.imagePath(sha)); err != nil {
		_ = os.Remove(f.Name())
		// 同期ロックを握らないので、別のプロセスが同じ画像を同時に書くことがある。Windows では、相手が宛先を開いていると
		// 置き換えが失敗する。中身は sha256 で決まり同じなので、宛先がもうあれば成功とする
		if _, serr := os.Stat(c.imagePath(sha)); serr == nil {
			return nil
		}
		return fmt.Errorf("rename image cache file: %w", err)
	}
	return nil
}

// uploadImage は、g の画像がリモートになければ、キャッシュから PUT する。画像は書き換えない object なので、キーがあれば
// 中身は同じとみなす。そのため、壊れた中身を一度 PUT すると直らないので、PUT の前に sha256 を確かめ、違えばキャッシュから
// 消す。キャッシュにない（壊れていた）ときは、ログに残して ImageMissing を返す（8-I4）。
func (c *Core) uploadImage(ctx context.Context, g GameInfo) (ImageOutcome, error) {
	if g.ImageSha256 == "" {
		return ImageNone, nil
	}
	// 画像は増える一方なので、配下の全部ではなく、キーそのものを接頭辞にして一覧する
	key := imagesPrefix(g.ID) + g.ImageSha256
	keys, err := c.cfg.Remote.List(ctx, key)
	if err != nil {
		return 0, fmt.Errorf("list images: %w", err)
	}
	if slices.Contains(keys, key) {
		return ImageUnchanged, nil
	}
	body, state, err := c.readCachedImage(g.ImageSha256)
	if err != nil {
		return 0, err
	}
	switch state {
	case cacheMissing:
		c.cfg.Logger.Warn("skip image upload: image is neither cached nor in remote", "gameId", g.ID, "imageSha256", g.ImageSha256)
		return ImageMissing, nil
	case cacheCorrupted:
		c.cfg.Logger.Warn("skip image upload: cached image is corrupted", "gameId", g.ID, "imageSha256", g.ImageSha256)
		if err := os.Remove(c.imagePath(g.ImageSha256)); err != nil {
			return 0, fmt.Errorf("remove corrupted cached image: %w", err)
		}
		return ImageMissing, nil
	}
	if err := c.cfg.Remote.Put(ctx, key, bytes.NewReader(body), int64(len(body))); err != nil {
		return 0, fmt.Errorf("put image: %w", err)
	}
	return ImageUploaded, nil
}

type cacheState int

const (
	// cacheUnknown は、読めなかったときに返す。ゼロ値を cacheMissing にすると、err を見ずに state だけを見た呼び出し側が、
	// 読めないキャッシュを「ない」と扱うため
	cacheUnknown cacheState = iota
	cacheMissing
	cacheCorrupted
	cacheValid
)

// readCachedImage は、中身の sha256 が sha と一致するときだけ cacheValid と中身を返す。一致しないファイルは消さない。
func (c *Core) readCachedImage(sha string) ([]byte, cacheState, error) {
	body, err := os.ReadFile(c.imagePath(sha))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, cacheMissing, nil
	}
	if err != nil {
		return nil, cacheUnknown, fmt.Errorf("read cached image: %w", err)
	}
	if sha256Hex(body) != sha {
		return nil, cacheCorrupted, nil
	}
	return body, cacheValid, nil
}

// cacheRemoteImage は、sha の画像がキャッシュになければ取得して入れる（8-I3）。リモートにないものと、不正なもの
// （8-V12〜8-V14）は、ログに残して画像なしのまま返す。上限の 1 バイト先までしか読まない。
func (c *Core) cacheRemoteImage(ctx context.Context, gameID, sha string) (ImageOutcome, error) {
	if sha == "" {
		return ImageNone, nil
	}
	if _, err := os.Stat(c.imagePath(sha)); err == nil {
		return ImageUnchanged, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("stat cached image: %w", err)
	}
	body, found, err := c.getLimited(ctx, imagesPrefix(gameID)+sha, maxImageSize)
	if err != nil {
		return 0, err
	}
	if !found {
		c.cfg.Logger.Warn("skip image missing in remote", "gameId", gameID, "imageSha256", sha)
		return ImageMissing, nil
	}
	if err := validateRemoteImage(body, sha); err != nil {
		c.cfg.Logger.Warn("skip invalid remote image", "gameId", gameID, "imageSha256", sha, "err", err)
		return ImageInvalid, nil
	}
	if err := c.writeCache(sha, body); err != nil {
		return 0, err
	}
	return ImageDownloaded, nil
}

func validateRemoteImage(body []byte, sha string) error {
	if len(body) > maxImageSize {
		return fmt.Errorf("8-V13: image exceeds %d bytes", maxImageSize)
	}
	if got := sha256Hex(body); got != sha {
		return fmt.Errorf("8-V12: sha256 %s does not match key", got)
	}
	if err := checkImage(body); err != nil {
		return fmt.Errorf("8-V14: %w", err)
	}
	return nil
}
