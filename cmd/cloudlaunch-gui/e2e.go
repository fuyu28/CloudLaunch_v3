// シナリオ（e2e/）から GUI を操作するための、WebView2 のデバッグポートの設定と、プレイ時間の計測の間隔の短縮。e2e のタグを
// 付けたビルドでだけ効く。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fuyu28/CloudLaunch_v3/internal/launch"
)

// windowsOptions は、e2e のビルドで環境変数 CLOUDLAUNCH_E2E_CDP_PORT があるときだけ、そのポートで WebView2 のデバッグポートを開く。
// Wails は起動時に WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS を空にするので、環境変数ではなく AdditionalBrowserArgs で渡す。
// ユーザーデータのフォルダも置き場所の中に移す。既定の %APPDATA% のフォルダを 2 つの GUI で共有すると、2 つ目の GUI は
// 1 つ目のブラウザのプロセスにつながり、渡したデバッグポートが効かないため。
//
// 処理をタグのファイルに置かないのは、golangci-lint がタグなしで解析するためである。e2eBuild が偽なら、コンパイラが分岐ごと消す。
func windowsOptions(dir string) (application.WindowsOptions, error) {
	if !e2eBuild {
		return application.WindowsOptions{}, nil
	}
	port := os.Getenv("CLOUDLAUNCH_E2E_CDP_PORT")
	if port == "" {
		return application.WindowsOptions{}, nil
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return application.WindowsOptions{}, fmt.Errorf("CLOUDLAUNCH_E2E_CDP_PORT must be a port number: %q", port)
	}
	return application.WindowsOptions{
		AdditionalBrowserArgs: []string{"--remote-debugging-port=" + port},
		WebviewUserDataPath:   filepath.Join(dir, "webview"),
	}, nil
}

// launchConfig は、e2e のビルドでだけ、調べる間隔を 1 秒、記録する最短の時間を 3 秒にする。本物の値のままでは、記録を
// 確かめるシナリオが 1 本で 70 秒ほどかかるため。製品のビルドでは 0 のまま渡し、仕様書の値（5 秒・60 秒）を使わせる
// （docs/adr/2026-12-09_15-43_gui-play-time.md）。
func launchConfig(cfg launch.Config) launch.Config {
	if e2eBuild {
		cfg.CheckInterval = time.Second
		cfg.MinDuration = 3 * time.Second
	}
	return cfg
}
