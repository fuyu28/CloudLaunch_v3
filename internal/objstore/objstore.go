// Package objstore は、S3 互換のオブジェクトストアにキーを指定して読み書きする。キーの形はコアが決め、ここでは扱わない。
package objstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// S3 は複数の goroutine から同時に呼んでよい。
// どの操作も、ctx が終わっていればリクエストを送らずに ctx のエラーを返す。SDK も ctx を見るが、
// その内部の振る舞いに契約を預けないよう、入口で確かめる。
type S3 struct {
	client *s3.Client
	bucket string
}

func New(cfg Config) (*S3, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" {
		return nil, errors.New("objstore: endpoint and bucket are required")
	}
	region := cfg.Region
	if region == "" {
		region = "auto"
	}
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(cfg.Endpoint),
		Region:       region,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		// R2 もテスト用のサーバーもパス形式に対応しているので、仮想ホスト形式の DNS に頼らない
		UsePathStyle: true,
		// SDK の既定の CRC32 チェックサムは S3 互換サーバーで拒否されることがあり、内容の検証はコアが sha256 で行うので付けない
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &S3{client: client, bucket: cfg.Bucket}, nil
}

// Check が返すエラーを包むセンチネル。設定画面で、つながらない理由ごとに案内を変えるために使う。
var (
	// ErrAccessDenied は、キーが違うか、キーにバケットを読む権限がないこと（HTTP 401・403）を表す。
	ErrAccessDenied = errors.New("objstore: access denied")
	// ErrBucketNotFound は、キーは通ったがバケットがないことを表す。
	ErrBucketNotFound = errors.New("objstore: bucket not found")
	// ErrUnreachable は、エンドポイントから HTTP の応答が返らなかったことを表す。
	ErrUnreachable = errors.New("objstore: endpoint unreachable")
	// ErrBadRequest は、サーバーが要求の形を受け付けなかったこと（HTTP 400）を表す。R2 は、アクセスキー ID の長さや
	// Region の誤りをこれで返す。
	ErrBadRequest = errors.New("objstore: bad request")
)

// Check は、バケットのキーを 1 件だけ一覧する要求を 1 回送り、つながるかを確かめる。リモートには何も書かない。キーの形は
// コアが持つので、接頭辞を付けずに一覧する。ctx が終わったときは、センチネルで包まず ctx のエラーを包んで返す。
func (s *S3) Check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &s.bucket, MaxKeys: aws.Int32(1)})
	if err == nil {
		return nil
	}
	// SDK のエラーの連鎖が ctx のエラーを辿れるとは限らないので、呼び出し側が時間切れを見分けられるよう、明示して包む
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("check: %w: %w", ctxErr, err)
	}
	return fmt.Errorf("check: %w", classify(err))
}

// classify は、SDK のエラーを、つながらない理由のセンチネルで包む。どれにも当たらなければ、err をそのまま返す。
func classify(err error) error {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchBucket" {
		return fmt.Errorf("%w: %w", ErrBucketNotFound, err)
	}
	// 応答がないときも SDK は ResponseError で包み、状態コードを 0 にする
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) {
		switch respErr.HTTPStatusCode() {
		case 400:
			return fmt.Errorf("%w: %w", ErrBadRequest, err)
		case 401, 403:
			return fmt.Errorf("%w: %w", ErrAccessDenied, err)
		case 0:
			return fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
	}
	return err
}

// Get はキーがなければ fs.ErrNotExist で包んだエラーを返す。
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			return nil, fmt.Errorf("get %q: %w: %w", key, fs.ErrNotExist, err)
		}
		return nil, fmt.Errorf("get %q: %w", key, err)
	}
	return out.Body, nil
}

func (s *S3) Put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        &s.bucket,
		Key:           &key,
		Body:          body,
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return fmt.Errorf("put %q: %w", key, err)
	}
	return nil
}

// List は prefix で始まるキーを、すべて辞書順で返す。
func (s *S3) List(ctx context.Context, prefix string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix}
	keys, err := s.listPages(ctx, in, func(keys []string, page *s3.ListObjectsV2Output) []string {
		for _, o := range page.Contents {
			keys = append(keys, aws.ToString(o.Key))
		}
		return keys
	})
	if err != nil {
		return nil, fmt.Errorf("list %q: %w", prefix, err)
	}
	return keys, nil
}

// ListPrefixes は、prefix の直下にある共通の接頭辞（区切り文字 `/` までを含む）を、すべて辞書順で返す。直下のキーは返さない。
func (s *S3) ListPrefixes(ctx context.Context, prefix string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix, Delimiter: aws.String("/")}
	prefixes, err := s.listPages(ctx, in, func(prefixes []string, page *s3.ListObjectsV2Output) []string {
		for _, p := range page.CommonPrefixes {
			prefixes = append(prefixes, aws.ToString(p.Prefix))
		}
		return prefixes
	})
	if err != nil {
		return nil, fmt.Errorf("list prefixes %q: %w", prefix, err)
	}
	return prefixes, nil
}

// listPages は、ページごとに pick で values に値を足し、全ページの値を辞書順に並べて返す。該当がなければ nil ではなく空を
// 返す。
func (s *S3) listPages(ctx context.Context, in *s3.ListObjectsV2Input, pick func(values []string, page *s3.ListObjectsV2Output) []string) ([]string, error) {
	values := []string{}
	pages := s3.NewListObjectsV2Paginator(s.client, in)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		values = pick(values, page)
	}
	// S3 は辞書順で返すと定めているが、S3 互換サーバーの実装に順序を委ねず、契約としてここで揃える
	slices.Sort(values)
	return values, nil
}

// Delete はキーがなくてもエラーにしない。
func (s *S3) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key}); err != nil {
		return fmt.Errorf("delete %q: %w", key, err)
	}
	return nil
}

// deleteBatch は、S3 の DeleteObjects が 1 回に受け付けるキーの上限。
const deleteBatch = 1000

// DeleteMany は、キーがなくてもエラーにしない。途中で失敗したときは、それまでに消したキーは消えたままになる。
// DeleteObjects は、一部のキーを消せなくても HTTP では成功を返し、消せなかったキーをレスポンスの Errors に入れるので、
// それもエラーにする。
func (s *S3) DeleteMany(ctx context.Context, keys []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for chunk := range slices.Chunk(keys, deleteBatch) {
		objects := make([]types.ObjectIdentifier, len(chunk))
		for i, key := range chunk {
			objects[i] = types.ObjectIdentifier{Key: aws.String(key)}
		}
		out, err := s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: &s.bucket,
			Delete: &types.Delete{Objects: objects, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return fmt.Errorf("delete %d keys: %w", len(chunk), err)
		}
		if len(out.Errors) > 0 {
			e := out.Errors[0]
			return fmt.Errorf("delete %q: %s: %s (%d of %d keys failed)",
				aws.ToString(e.Key), aws.ToString(e.Code), aws.ToString(e.Message), len(out.Errors), len(chunk))
		}
	}
	return nil
}
