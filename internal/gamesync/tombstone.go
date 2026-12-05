// metasync の取り込み（仕様書 8-N7・8-N8・8-N12）に、syncore のゲームの tombstone の確認を渡す。
package gamesync

import (
	"context"
	"errors"
	"fmt"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

// TombstoneReader は metasync.TombstoneReader を満たす。metasync は syncore を import できないので、不正な tombstone の
// エラーをここで metasync のものに包み直す。
type TombstoneReader struct {
	Save *syncore.Core
}

func (r TombstoneReader) RemoteTombstoneExists(ctx context.Context, gameID string) (bool, error) {
	_, ok, err := r.Save.ReadRemoteTombstone(ctx, gameID)
	if errors.Is(err, syncore.ErrInvalidTombstone) {
		return false, fmt.Errorf("%w: %w", metasync.ErrInvalidTombstone, err)
	}
	return ok, err
}
