// Package store はローカルの SQLite を開き、migration を適用し、同期コアが使う状態を読み書きする（仕様書 3 章）。
// テーブルの定義は migrations/ の SQL を正とする。
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// PRAGMA は実行した接続にしか効かず、database/sql は接続を作り直すので、Open 後に一度 Exec するのではなく DSN で全接続に適用する。
// synchronous は既定も FULL だが明示する。同期コアは、ファイルとリネームを書き出した後の DB の書き込みがディスクへ
// 届くことを前提にしている（仕様書 3 章「ディスクへの書き出し」）。WAL の NORMAL では、コミットが届く前に戻りうる。
// _txlock=immediate で、トランザクションを始めるときに書き込みのロックを取る。遅延トランザクションでは、読んだ後に別の接続が
// コミットすると、書き込みへの格上げが busy_timeout を待たずに失敗する。BeginTx で始めるトランザクションは、どれも書き込む
const dsnParams = "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_txlock=immediate"

const timeLayout = "2006-01-02T15:04:05.000Z"

type Store struct {
	db *sql.DB
}

// Open は path の DB を開き、未適用の migration を最後まで適用する。DB のファイルがなければ作る。
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+dsnParams)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("migrations dir: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, dir)
	if err != nil {
		return fmt.Errorf("migration provider: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// formatTime は、UTC の年が 4 桁に収まらない日時を拒む。4 桁を超える年は固定長の形で読み戻せず、その行を読むたびに
// 失敗するため。日時を DB に書くときは、必ずここを通す。
func formatTime(t time.Time) (string, error) {
	u := t.UTC()
	if y := u.Year(); y < 0 || y > 9999 {
		return "", fmt.Errorf("time out of range: %s", t)
	}
	return u.Format(timeLayout), nil
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(timeLayout, s)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// execAffected は、1 行も変わらなければ sql.ErrNoRows を返す。op はエラーの先頭に付ける操作の名前、target は対象の行を
// 表す文言（例: "game {id}"）。
func execAffected(ctx context.Context, ex execer, op, target, query string, args ...any) error {
	res, err := ex.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if n == 0 {
		return fmt.Errorf("%s: %s: %w", op, target, sql.ErrNoRows)
	}
	return nil
}

// scanAll は rows を閉じる。scan のエラーはそのまま、rows.Err は包まずに返すので、呼び出し側で文脈を付ける。
func scanAll[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
