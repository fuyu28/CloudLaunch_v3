// GUI のシナリオ（e2e/）で起動するダミーのゲーム。exe の隣の dummygame.txt に書いた秒数だけ動き続けて終わる。起動の
// しかたで引数を渡さないので、動く時間はファイルで決める。ファイルがなければすぐ終わる。
package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "dummygame.txt"))
	if err != nil {
		return
	}
	sec, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		os.Exit(1)
	}
	time.Sleep(time.Duration(sec) * time.Second)
}
