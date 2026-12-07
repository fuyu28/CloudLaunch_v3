// Windows のゲームの起動（ShellExecuteEx）。
package platform

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// seeMaskNoAsync は、ShellExecuteEx が戻る前に起動を終えさせる。呼んだ goroutine のスレッドはメッセージを回さないため
	seeMaskNoAsync = 0x00000100
	// seeMaskFlagNoUI は、起動できなかったときに Windows のエラーのダイアログを出さず、エラーを返させる
	seeMaskFlagNoUI = 0x00000400
	swShowNormal    = 1
)

var procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// shellExecuteInfo は SHELLEXECUTEINFOW。hIcon と hMonitor の共用体は hIconOrMonitor の 1 つで表す。
type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.Handle
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       windows.Handle
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      windows.Handle
	dwHotKey       uint32
	hIconOrMonitor windows.Handle
	hProcess       windows.Handle
}

// StartGame は、作業ディレクトリを exe のフォルダにして、引数なしで起動する。CreateProcess（os/exec）ではなく
// ShellExecuteEx を使うのは、manifest で管理者を要求する exe も UAC の確認を経て起動できるため。CreateProcess は
// ERROR_ELEVATION_REQUIRED で失敗する。プロセスのハンドルは受け取らない（終了は実行ファイルで調べる）。
func StartGame(exePath string) error {
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}

	// ShellExecuteEx はシェルの拡張に処理を任せることがあり、COM の初期化を求める。初期化はスレッドごとなので、
	// 呼び終えるまで goroutine をスレッドに固定する
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		defer windows.CoUninitialize()
	}

	info := shellExecuteInfo{
		fMask:       seeMaskNoAsync | seeMaskFlagNoUI,
		lpVerb:      verb,
		lpFile:      file,
		lpDirectory: dir,
		nShow:       swShowNormal,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return fmt.Errorf("ShellExecuteEx: %w", e)
	}
	return nil
}
