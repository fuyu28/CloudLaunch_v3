// 画像のキャッシュ（仕様書 8 章「画像」）を、WebView に普通の画像として読ませる口。data: URL で一覧に埋め込むと、
// 画像の数だけ最大 10 MiB を Wails の呼び出しで送るので、AssetServer から返す。
package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
)

const imagePathPrefix = "/images/"

// imageURL は、キャッシュに画像がなければ空を返す。取得する前の画像（8-I3）は、画像なしとして出す。
func imageURL(meta *metasync.Core, sha string) string {
	if sha == "" {
		return ""
	}
	if _, err := meta.CachedImage(sha); err != nil {
		return ""
	}
	return imagePathPrefix + sha
}

// imageMiddleware は、/images/{sha256} の要求にキャッシュの画像を返し、それ以外を next に渡す。
func imageMiddleware(meta *metasync.Core) application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sha, ok := strings.CutPrefix(r.URL.Path, imagePathPrefix)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			serveImage(w, r, meta, sha)
		})
	}
}

// serveImage は、Content-Type を中身から決め、PNG・JPEG・WebP でなければ 404 を返す。キャッシュの中身が sha256 と
// 違うこと（8-I4）があり、画像でないものを WebView に渡さないため。sha256 の表記の検査は CachedImage が行い、キャッシュの
// フォルダの外を読まない。
func serveImage(w http.ResponseWriter, r *http.Request, meta *metasync.Core, sha string) {
	path, err := meta.CachedImage(sha)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ct := http.DetectContentType(head[:n])
	switch ct {
	case "image/png", "image/jpeg", "image/webp":
	default:
		http.NotFound(w, r)
		return
	}
	info, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// ServeContent は、先頭へ戻してから返す
	http.ServeContent(w, r, "", info.ModTime(), f)
}
