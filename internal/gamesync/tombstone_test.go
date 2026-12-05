package gamesync_test

import (
	"context"
	"errors"
	"testing"

	"github.com/fuyu28/CloudLaunch_v3/internal/gamesync"
	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/objstore/memstore"
	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

func TestTombstoneReader(t *testing.T) {
	tests := []struct {
		name string
		// arrange は、リモートに deleted.json を置くか、読み込みの失敗を仕込む
		arrange     func(e *env)
		wantDeleted bool
		// wantInvalid は、metasync.ErrInvalidTombstone で包み、syncore.ErrInvalidTombstone も残したエラーを返すこと
		wantInvalid bool
		wantErr     error
	}{
		{
			name:    "8-N7 deleted.json がなければ false を返す",
			arrange: func(*env) {},
		},
		{
			name: "8-N7 deleted.json があれば true を返す",
			arrange: func(e *env) {
				e.remote.Set(tombstoneKey, []byte(tombstoneJSON))
			},
			wantDeleted: true,
		},
		{
			name: "8-N8 不正な tombstone は metasync.ErrInvalidTombstone で包んで返す",
			arrange: func(e *env) {
				e.remote.Set(tombstoneKey, []byte("{"))
			},
			wantInvalid: true,
		},
		{
			name: "8-N11 読めなければ ErrInvalidTombstone で包まずにエラーを返す",
			arrange: func(e *env) {
				e.failOn(memstore.OpGet, is(tombstoneKey))
			},
			wantErr: errInjected,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			tt.arrange(e)

			deleted, err := gamesync.TombstoneReader{Save: e.save}.RemoteTombstoneExists(context.Background(), testGameID)

			if deleted != tt.wantDeleted {
				t.Errorf("deleted = %v, want %v", deleted, tt.wantDeleted)
			}
			for _, target := range []error{metasync.ErrInvalidTombstone, syncore.ErrInvalidTombstone} {
				if got := errors.Is(err, target); got != tt.wantInvalid {
					t.Errorf("errors.Is(err, %v) = %v, want %v (err = %v)", target, got, tt.wantInvalid, err)
				}
			}
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("err = %v, want %v", err, tt.wantErr)
				}
			case !tt.wantInvalid && err != nil:
				t.Errorf("err = %v, want nil", err)
			}
		})
	}
}
