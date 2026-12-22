// ゲームの登録（games と game_locals への書き込み）と登録の解除、同期コアが使うゲームのローカル情報の読み込みを行う。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

// NewGame の ID と日時は呼び出し側が決める。
type NewGame struct {
	ID             string
	Title          string
	Brand          string // 空文字なら未設定として NULL を書く
	SaveFolderPath string
	ExePath        string
	ImageSha256    string // 空文字なら画像なし
	CreatedAt      time.Time
}

// CreateGame は、ゲームを新しく登録する。updated_at を CreatedAt と同じにして書く。同じタイトル（仕様書 8-R1）か同じ
// セーブフォルダ（8-R3）のゲームが登録済みなら、ErrDuplicateTitle か ErrDuplicateSaveFolder を返す。
func (s *Store) CreateGame(ctx context.Context, g NewGame) error {
	info := metasync.GameInfo{
		ID: g.ID, Title: g.Title, Brand: g.Brand, ImageSha256: g.ImageSha256, CreatedAt: g.CreatedAt, UpdatedAt: g.CreatedAt,
	}
	return s.insertGame(ctx, info, g.SaveFolderPath, g.ExePath, true)
}

// RegisterGame は、リモートから取り込むゲームを登録する（仕様書 8-N3・8-N4）。CreateGame と違い、createdAt・updatedAt と
// imageSha256 も g のものをそのまま書く。base は書かない。タイトルはリモートのものを受け入れるので検査せず（8-R1）、
// 同じセーブフォルダのゲームが登録済みのときだけ ErrDuplicateSaveFolder を返す（8-R3）。
func (s *Store) RegisterGame(ctx context.Context, g metasync.GameInfo, saveFolderPath, exePath string) error {
	return s.insertGame(ctx, g, saveFolderPath, exePath, false)
}

// insertGame は、重なりの検査と INSERT を 1 つのトランザクションで行う。接続は _txlock=immediate なので、検査から
// INSERT までの間に別の接続の登録が入らない。
func (s *Store) insertGame(ctx context.Context, g metasync.GameInfo, saveFolderPath, exePath string, checkTitle bool) error {
	r, err := newGameRow(g)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if checkTitle {
		if err := ensureTitleUnused(ctx, tx, g.ID, g.Title); err != nil {
			return err
		}
	}
	if err := ensureSaveFolderUnused(ctx, tx, saveFolderPath); err != nil {
		return err
	}
	if err := r.insert(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO game_locals (game_id, save_folder_path, exe_path) VALUES (?, ?, ?)`,
		g.ID, saveFolderPath, exePath); err != nil {
		return fmt.Errorf("insert game_locals: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// ensureNoPullOperation は、ON DELETE RESTRICT の制約違反の代わりに ErrPullInProgress を返す。制約違反のエラーでは、
// 呼び出し側が復旧を案内できないため。間に入った InsertPullOperation を見逃さないよう、games の行を消す前に、同じ
// トランザクションの中で呼ぶ。
func ensureNoPullOperation(ctx context.Context, tx *sql.Tx, gameID string) error {
	var pulls int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM pull_operations WHERE game_id = ?`, gameID).Scan(&pulls); err != nil {
		return fmt.Errorf("select pull_operations: %w", err)
	}
	if pulls > 0 {
		return ErrPullInProgress
	}
	return nil
}

// ErrPullInProgress は、Pull ジャーナルが残っていて、ゲームの登録を解除できないことを表す。復旧で片付けてから解除する。
var ErrPullInProgress = errors.New("pull journal remains for the game")

// DeleteGame は、ゲームの登録を解除する（仕様書 8-X1）。ゲーム情報の行を消し、ON DELETE CASCADE でローカル情報とプレイ履歴も
// 消す。Pull ジャーナルが残っていれば ErrPullInProgress を返す。
func (s *Store) DeleteGame(ctx context.Context, gameID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureNoPullOperation(ctx, tx, gameID); err != nil {
		return fmt.Errorf("delete game %s: %w", gameID, err)
	}
	if err := execAffected(ctx, tx, "delete games", "game "+gameID, `DELETE FROM games WHERE id = ?`, gameID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (s *Store) GameIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM games ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("select games: %w", err)
	}
	ids, err := scanAll(rows, scanString)
	if err != nil {
		return nil, fmt.Errorf("select games: %w", err)
	}
	return ids, nil
}

// GameLocal は、base が未設定なら BaseManifestHash に空文字を返す。
func (s *Store) GameLocal(ctx context.Context, gameID string) (syncore.GameLocal, error) {
	var g syncore.GameLocal
	var base sql.NullString
	if err := s.db.QueryRowContext(ctx,
		`SELECT save_folder_path, exe_path, base_manifest_hash FROM game_locals WHERE game_id = ?`, gameID,
	).Scan(&g.SaveFolderPath, &g.ExePath, &base); err != nil {
		return syncore.GameLocal{}, fmt.Errorf("select game_locals: %w", err)
	}
	g.BaseManifestHash = base.String
	return g, nil
}

func (s *Store) SetBase(ctx context.Context, gameID, manifestHash string) error {
	return execAffected(ctx, s.db, "update base", "game "+gameID,
		`UPDATE game_locals SET base_manifest_hash = ? WHERE game_id = ?`, manifestHash, gameID)
}
