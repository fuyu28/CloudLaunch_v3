package gamesync_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fuyu28/CloudLaunch_v3/internal/gamesync"
	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
	"github.com/fuyu28/CloudLaunch_v3/internal/objstore/memstore"
)

func TestTombstoneReader(t *testing.T) {
	tests := []struct {
		name string
		// arrange は、リモートに deleted.json を置くか、読み込みの失敗を仕込む
		arrange     func(t *testing.T, e *env)
		wantDeleted bool
		// wantInvalid は、metasync.ErrInvalidTombstone で包んだエラーを返すこと
		wantInvalid bool
		wantErr     error
	}{
		{
			name:    "8-N7 deleted.json がなければ false を返す",
			arrange: func(*testing.T, *env) {},
		},
		{
			name: "8-N7 deleted.json があれば true を返す",
			arrange: func(t *testing.T, e *env) {
				putRemote(t, e, tombstoneKey, tombstoneJSON)
			},
			wantDeleted: true,
		},
		{
			name: "8-N8 不正な tombstone は metasync.ErrInvalidTombstone で包んで返す",
			arrange: func(t *testing.T, e *env) {
				putRemote(t, e, tombstoneKey, "{")
			},
			wantInvalid: true,
		},
		{
			name: "8-N11 読めなければ ErrInvalidTombstone で包まずにエラーを返す",
			arrange: func(_ *testing.T, e *env) {
				e.failOn(memstore.OpGet, is(tombstoneKey))
			},
			wantErr: errInjected,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			tt.arrange(t, e)

			deleted, err := gamesync.TombstoneReader{Save: e.save}.RemoteTombstoneExists(context.Background(), testGameID)

			if deleted != tt.wantDeleted {
				t.Errorf("deleted = %v, want %v", deleted, tt.wantDeleted)
			}
			if got := errors.Is(err, metasync.ErrInvalidTombstone); got != tt.wantInvalid {
				t.Errorf("errors.Is(err, metasync.ErrInvalidTombstone) = %v, want %v (err = %v)", got, tt.wantInvalid, err)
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

func putRemote(t *testing.T, e *env, key, body string) {
	t.Helper()
	if err := e.remote.Put(context.Background(), key, strings.NewReader(body), int64(len(body))); err != nil {
		t.Fatalf("Put %s: %v", key, err)
	}
}
