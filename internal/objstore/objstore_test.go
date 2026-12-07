package objstore_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/fuyu28/CloudLaunch_v3/internal/objstore"
	"github.com/fuyu28/CloudLaunch_v3/internal/objstore/objstoretest"
)

func testConfig(t *testing.T) objstore.Config {
	t.Helper()
	cfg := objstore.Config{
		Endpoint:        os.Getenv("CLOUDLAUNCH_TEST_S3_ENDPOINT"),
		Bucket:          os.Getenv("CLOUDLAUNCH_TEST_S3_BUCKET"),
		AccessKeyID:     os.Getenv("CLOUDLAUNCH_TEST_S3_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("CLOUDLAUNCH_TEST_S3_SECRET_ACCESS_KEY"),
	}
	if cfg.Endpoint == "" {
		t.Skip("CLOUDLAUNCH_TEST_S3_ENDPOINT is not set")
	}
	return cfg
}

func TestContract(t *testing.T) {
	s, err := objstore.New(testConfig(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	objstoretest.Run(t, s)
}

func TestCheck(t *testing.T) {
	valid := testConfig(t)
	wrongSecret := valid
	wrongSecret.SecretAccessKey += "x"
	noBucket := valid
	noBucket.Bucket = "cloudlaunch-no-such-bucket"
	closedPort := valid
	// ポート 1 は待ち受けるサービスがないので、接続を拒まれ、HTTP の応答が返らない
	closedPort.Endpoint = "http://127.0.0.1:1"
	shortKeyID := valid
	shortKeyID.AccessKeyID = valid.AccessKeyID[:len(valid.AccessKeyID)-1]

	tests := []struct {
		name string
		cfg  objstore.Config
		// want のどれかに当たれば通す。空なら nil を求める
		want []error
	}{
		{name: "正しい接続情報なら nil を返す", cfg: valid},
		{name: "シークレットが違えば ErrAccessDenied を返す", cfg: wrongSecret, want: []error{objstore.ErrAccessDenied}},
		// 使えるバケットを限ったキーでは、R2 はないバケットにも 403 を返し、権限がないのと見分けられない
		{name: "バケットがなければ ErrBucketNotFound か ErrAccessDenied を返す", cfg: noBucket,
			want: []error{objstore.ErrBucketNotFound, objstore.ErrAccessDenied}},
		{name: "閉じたポートなら ErrUnreachable を返す", cfg: closedPort, want: []error{objstore.ErrUnreachable}},
		// R2 はアクセスキー ID の長さを確かめて 400 を返す。長さを確かめないサーバーは、知らないキーとして 403 を返す
		{name: "アクセスキー ID が 1 文字欠けていれば ErrBadRequest か ErrAccessDenied を返す", cfg: shortKeyID,
			want: []error{objstore.ErrBadRequest, objstore.ErrAccessDenied}},
	}
	for _, tt := range tests {
		t.Run("objstore/Check は"+tt.name, func(t *testing.T) {
			s, err := objstore.New(tt.cfg)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			err = s.Check(ctx)
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("Check: %v", err)
				}
				return
			}
			for _, want := range tt.want {
				if errors.Is(err, want) {
					return
				}
			}
			t.Fatalf("Check error = %v, want one of %v", err, tt.want)
		})
	}
}
