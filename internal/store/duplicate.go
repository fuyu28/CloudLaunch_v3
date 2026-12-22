// 登録・編集の重複の検査（仕様書 8 章「ゲーム ID と登録の重複防止」）。列の値の一致では表せない比べ方をするので、SQL の
// UNIQUE 制約にせず、書き込みのトランザクションの中で登録済みの全行を読んで比べる。登録済みには、ゲームの tombstone の記録
// があるゲームも含む。記録は game_locals の列で、games の行は残るため。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrDuplicateTitle は、ほかの登録済みのゲームと同じタイトルなので、登録か編集を拒否したことを表す（仕様書 8-R1・8-R2）。
var ErrDuplicateTitle = errors.New("a game with the same title is already registered")

// ErrDuplicateSaveFolder は、ほかの登録済みのゲームと同じセーブフォルダなので、登録を拒否したことを表す（仕様書 8-R3）。
var ErrDuplicateSaveFolder = errors.New("a game with the same save folder is already registered")

// SameTitle は、仕様書 8-R1 の比べ方（前後の空白を除いた完全一致、大文字と小文字を区別する）で比べる。GUI のリモートの
// 同名の確認も、ずれないようこれで比べる。
func SameTitle(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

// ensureTitleUnused は、gameID 以外の登録済みのゲームに title と同じタイトル（SameTitle）があれば ErrDuplicateTitle を返す。
func ensureTitleUnused(ctx context.Context, tx *sql.Tx, gameID, title string) error {
	rows, err := tx.QueryContext(ctx, `SELECT title FROM games WHERE id <> ?`, gameID)
	if err != nil {
		return fmt.Errorf("select games: %w", err)
	}
	titles, err := scanAll(rows, scanString)
	if err != nil {
		return fmt.Errorf("select games: %w", err)
	}
	for _, t := range titles {
		if SameTitle(t, title) {
			return fmt.Errorf("title %q: %w", title, ErrDuplicateTitle)
		}
	}
	return nil
}

// ensureSaveFolderUnused は、登録済みのゲームに saveFolderPath と同じセーブフォルダ（saveFolderKey）があれば
// ErrDuplicateSaveFolder を返す。
func ensureSaveFolderUnused(ctx context.Context, tx *sql.Tx, saveFolderPath string) error {
	rows, err := tx.QueryContext(ctx, `SELECT save_folder_path FROM game_locals`)
	if err != nil {
		return fmt.Errorf("select game_locals: %w", err)
	}
	paths, err := scanAll(rows, scanString)
	if err != nil {
		return fmt.Errorf("select game_locals: %w", err)
	}
	key := saveFolderKey(saveFolderPath)
	for _, p := range paths {
		if saveFolderKey(p) == key {
			return fmt.Errorf("save folder %q: %w", saveFolderPath, ErrDuplicateSaveFolder)
		}
	}
	return nil
}

// saveFolderKey は、仕様書 8-R3 の比べ方に揃えたパスを返す。\ を / に置き換えてから Clean するのは、開発用の Linux でも
// Windows と同じく両方を区切りとして扱い、結果を OS で変えないため。strings.ToUpper は文字ごとに Unicode の単純な大文字への
// 対応で揃えるので、syncore の 6-M5 の検査と同じ揃え方になる。リンクや subst はたどらない。
//
// Windows の Clean は、共有フォルダの根元（\\server\share\）の末尾の区切りを残すので、ここで外す。ドライブの根元（C:\）は
// 外さない。C: は、そのドライブの今のフォルダを指す別のパスであるため。
func saveFolderKey(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	p = filepath.Clean(filepath.FromSlash(p))
	if vol := filepath.VolumeName(p); len(vol) > len("C:") && p == vol+string(filepath.Separator) {
		p = vol
	}
	return strings.ToUpper(p)
}

func scanString(rows *sql.Rows) (string, error) {
	var s string
	if err := rows.Scan(&s); err != nil {
		return "", fmt.Errorf("scan: %w", err)
	}
	return s, nil
}
