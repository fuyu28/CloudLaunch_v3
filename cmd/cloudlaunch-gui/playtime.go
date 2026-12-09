// プレイ時間の表示の文言。詳細の総プレイ時間と最終プレイ、プレイ中の帯の経過時間を、プレイ履歴から組み立てる。
package main

import (
	"fmt"
	"time"

	"github.com/fuyu28/CloudLaunch_v3/internal/metasync"
)

// playSummary は、集計値を持たず、DB にあるそのゲームの全部のプレイ履歴から計算する（仕様書 8 章「ゲーム情報」）。
func playSummary(sessions []metasync.Session) string {
	if len(sessions) == 0 {
		return "まだ遊んでいません"
	}
	var total int64
	var last time.Time
	for _, s := range sessions {
		total += s.DurationSec
		if s.PlayedAt.After(last) {
			last = s.PlayedAt
		}
	}
	text := formatHoursMinutes(total)
	// 8-P6 で 60 秒未満は記録しないが、旧版から取り込んだ履歴には 1 分未満のものがありうる
	if total < 60 {
		text = fmt.Sprintf("%d秒", total)
	}
	return "総プレイ時間 " + text + "　最終プレイ " + last.Local().Format("2006-01-02 15:04")
}

// formatElapsed は、5 秒ごとにしか変わらない値の秒が飛んで見えないよう、分の単位にする。
func formatElapsed(d time.Duration) string {
	if d < time.Minute {
		return "1分未満"
	}
	return formatHoursMinutes(int64(d / time.Second))
}

// formatHoursMinutes は、0 の単位を省く（「12時間」「34分」）。1 分未満は呼び出す側で扱う。time.Duration にしないのは、
// DB の durationSec（int64 の秒）の合計をナノ秒に直すと桁あふれしうるためである。
func formatHoursMinutes(sec int64) string {
	h, m := sec/3600, sec%3600/60
	switch {
	case h == 0:
		return fmt.Sprintf("%d分", m)
	case m == 0:
		return fmt.Sprintf("%d時間", h)
	}
	return fmt.Sprintf("%d時間%d分", h, m)
}
