// metasync の取り込み（仕様書 8-N7・8-N8・8-N12）に、syncore のゲームの tombstone の確認を渡す。
package gamesync

import (
	"context"
	"errors"

	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

type TombstoneReader struct {
	Save *syncore.Core
}

func (r TombstoneReader) RemoteTombstoneExists(ctx context.Context, gameID string) (bool, error) {
	return false, errors.New("not implemented")
}
