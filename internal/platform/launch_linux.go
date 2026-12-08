// Linux のゲームの起動。開発用の最小限の実装。
package platform

import (
	"fmt"
	"os/exec"
	"path/filepath"
)

// StartGame は、作業ディレクトリを exe のフォルダにして、引数なしで起動する。終わった子プロセスをゾンビとして残さないよう、
// Wait だけを別の goroutine で呼ぶ。
func StartGame(exePath string) error {
	cmd := exec.Command(exePath)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start game: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
