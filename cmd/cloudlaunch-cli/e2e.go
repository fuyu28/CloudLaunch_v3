// e2e のビルドだけに入る e2e purge（docs/adr/2026-12-08_02-02_e2e-bucket-purge.md）。シナリオのバケットから、ゲームの
// tombstone も含めてキーを消す。tombstone を消すとほかの PC が削除を知れなくなるので、製品のビルドでは run から呼ばない。
// 処理はリントが解析するタグなしのこのファイルに置き、ビルドタグは e2e_on.go・e2e_off.go の e2eBuild だけで分ける。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/fuyu28/CloudLaunch_v3/internal/uuidv7"
)

const e2ePurgeUsage = "usage: cloudlaunch-cli e2e purge (--game <gameId> | --all) --confirm-bucket <バケット名> [--data-dir <dir>]"

func e2ePurge(ctx context.Context, args []string, stdout io.Writer) error {
	var game, confirmBucket string
	var all bool
	set, s, err := openSettings(ctx, "e2e purge", args, func(fs *flag.FlagSet) {
		fs.StringVar(&game, "game", "", "games/{gameId}/ の配下を消すゲーム ID")
		fs.BoolVar(&all, "all", false, "games/ の配下をすべて消す")
		fs.StringVar(&confirmBucket, "confirm-bucket", "", "保存した接続情報のバケット名")
	})
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()

	// 空や途中で切れた ID で games/ 全体や別のゲームを消さないよう、消す前に形を確かめる
	var prefix string
	switch {
	case all == (game != ""):
		return errors.New(e2ePurgeUsage)
	case game != "":
		if !uuidv7.Valid(game) {
			return fmt.Errorf("--game が UUIDv7 の形ではありません: %q", game)
		}
		prefix = "games/" + game + "/"
	default:
		prefix = "games/"
	}
	// --data-dir を付け忘れると、ふだんの置き場所の本番のバケットにつながるので、--game でもバケット名を打たせる
	r, err := set.Remote(ctx)
	if err != nil {
		return err
	}
	if confirmBucket != r.Bucket {
		return fmt.Errorf("--confirm-bucket に、保存した接続情報のバケット名（%s）を渡してください。何も消していません", r.Bucket)
	}

	remote, err := openRemote(ctx, set)
	if err != nil {
		return err
	}
	keys, err := remote.List(ctx, prefix)
	if err != nil {
		return err
	}
	if err := remote.DeleteMany(ctx, keys); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s の配下のキーを %d 件消しました\n", prefix, len(keys))
	return err
}
