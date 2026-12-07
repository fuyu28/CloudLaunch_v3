// 確認の結果から、判定の表示と確認ダイアログ（仕様書 7 章「確認ダイアログに出す情報」「上書き」）を組み立てる。
package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/fuyu28/CloudLaunch_v3/internal/syncore"
)

// checkView の title は、ダイアログの見出しに使うゲームのタイトルを返す。DB を読むので、ダイアログを作るときにだけ呼ぶ。
func checkView(plan syncore.Plan, err error, title func() string) CheckView {
	if t := plan.RemoteDeleted; t != nil {
		v := CheckView{
			Status: fmt.Sprintf("リモートで削除されました（%s、%s）", t.DeviceName, formatTime(t.DeletedAt)),
			Badge:  Badge{Kind: BadgeDeleted, Label: "削除済み"},
		}
		if err != nil {
			// 記録はしたので、次の確認で消し残りを削除し直す（仕様書 8-X10）
			v.Error = "リモートのデータの削除に失敗しました。もう一度確認すると削除し直します: " + err.Error()
		}
		return v
	}
	if err != nil {
		return CheckView{Error: explainSyncError(err), Badge: errorBadge}
	}
	// どちらの上書きも選べない（7-O3・7-O4）ので、開いても何もできないダイアログを出さない
	if plan.Local.Hash == "" && plan.Remote.Hash == "" {
		return CheckView{Status: "変更なし（セーブはまだありません）", Badge: syncedBadge}
	}
	d := &DialogView{
		Title:     title() + " のセーブ",
		Situation: situation(plan),
		Sides:     []SideView{localSide(plan), remoteSide(plan)},
	}
	v := CheckView{Dialog: d}
	switch plan.Decision {
	case syncore.DecisionPush:
		v.Status, v.Badge = "アップロードが必要です", Badge{Kind: BadgeUpload, Label: "アップロード"}
	case syncore.DecisionPull:
		v.Status, v.Badge = "ダウンロードが必要です", Badge{Kind: BadgeDownload, Label: "ダウンロード"}
	case syncore.DecisionConflict:
		v.Status, v.Badge = "競合しています", Badge{Kind: BadgeConflict, Label: "競合"}
		if plan.LocalMissing {
			v.Status += "（ローカルにセーブが見つかりません）"
			d.Warning = "ローカルにセーブが見つかりません。セーブフォルダの設定を確かめてください"
		}
	default:
		v.Status, v.Badge = "変更なし", syncedBadge
	}
	return v
}

var (
	syncedBadge = Badge{Kind: BadgeSynced, Label: "最新"}
	errorBadge  = Badge{Kind: BadgeError, Label: "エラー"}
	// canceledBadge は、利用者が止めた転送。セーブは元のままなので、エラーとは分ける
	canceledBadge = Badge{Kind: BadgeCanceled, Label: "中断"}
)

func situation(plan syncore.Plan) string {
	switch plan.Decision {
	case syncore.DecisionPush:
		if plan.Remote.Hash == "" {
			return "リモートにまだセーブがありません"
		}
		return "この PC のほうが新しい"
	case syncore.DecisionPull:
		if plan.Local.Hash == "" {
			return "この PC にまだセーブがありません"
		}
		return "リモートのほうが新しい"
	case syncore.DecisionConflict:
		return "この PC とリモートの両方が変わっています"
	}
	if plan.SameContent() {
		return "この PC とリモートは同じ内容です"
	}
	return "同期の必要はありません"
}

// localSide は、local が「なし」なら選べなくする（7-O3）。保存した PC の行を持たないのは、ダウンロードしたセーブは
// ほかの PC が保存したもので、この PC の名前を出すと誤りになるため。
func localSide(plan syncore.Plan) SideView {
	s := SideView{Direction: TransferUpload, Name: "この PC", Action: "アップロード"}
	if plan.Local.Hash == "" {
		s.Rows = []FieldRow{{Label: "セーブ", Value: "なし"}}
		s.Disabled, s.Detail = true, "ローカルにセーブがないので選べません"
		return s
	}
	s.Rows = []FieldRow{
		{Label: "最終更新", Value: formatModTime(plan.Local)},
		{Label: "ファイル", Value: filesSummary(plan.Local.Entries)},
	}
	s.setChoice(plan, plan.Decision == syncore.DecisionPush, syncore.DirectionUpload)
	return s
}

func remoteSide(plan syncore.Plan) SideView {
	s := SideView{Direction: TransferDownload, Name: "リモート", Action: "ダウンロード"}
	if plan.Remote.Hash == "" {
		s.Rows = []FieldRow{{Label: "セーブ", Value: "なし"}}
		s.Disabled, s.Detail = true, "リモートにセーブがないので選べません"
		return s
	}
	m := plan.Remote.Manifest
	s.Rows = []FieldRow{
		{Label: "保存した PC", Value: m.DeviceName},
		{Label: "最終更新", Value: formatCreatedAt(m.CreatedAt)},
		{Label: "ファイル", Value: filesSummary(m.Entries)},
	}
	s.setChoice(plan, plan.Decision == syncore.DecisionPull, syncore.DirectionDownload)
	return s
}

// setChoice は、判定どおりの側を「おすすめ」に、ほかを上書き（7-O1・7-O2）にする。判定が競合か変更なしなら、どちらも上書き。
// 上書きでも操作の名前は変えず、上書きになることは Tag で、何が置き換わるかは確かめの段階の文で伝える。
func (s *SideView) setChoice(plan syncore.Plan, recommended bool, d syncore.Direction) {
	s.Recommended = recommended
	if recommended {
		s.Tag = "おすすめ"
	} else {
		s.Tag = "上書き"
	}
	s.Detail = changesNote(plan, d)
	s.Confirm = confirmView(plan, s.Action, d)
}

// confirmView の文は、同期がどちらの向きでも相手側を置き換えるので、上書きかどうかによらず「置き換わります」まで書く。
// 転送先にセーブがないときと、local と remote が同じで転送しない（7-O5）ときは、置き換わるものがないので書かない。
func confirmView(plan syncore.Plan, action string, d syncore.Direction) *ConfirmView {
	c := &ConfirmView{Action: action, Files: []FileChange{}}
	if plan.SameContent() {
		c.Message = "この PC とリモートは同じ内容なので、転送しません。何も置き換わりません。よろしいですか？"
		return c
	}
	if d == syncore.DirectionUpload {
		c.Message = "この PC のセーブをリモートへアップロードします。"
		if plan.Remote.Hash != "" {
			c.Message += "リモートのセーブは置き換わります。"
		}
	} else {
		c.Message = "リモートのセーブをダウンロードします。"
		if plan.Local.Hash != "" {
			c.Message += "この PC のセーブは置き換わります。"
		}
	}
	c.Message += "よろしいですか？"
	c.Files = fileChanges(plan, d)
	return c
}

// fileChanges は、syncore の Changes と同じく、転送先の entries と転送元の entries を path で突き合わせる。並びは、失うものほど
// 先に見せるため、削除・変更・追加の順にし、それぞれの中は path の順にする。
func fileChanges(plan syncore.Plan, d syncore.Direction) []FileChange {
	from, to := plan.Local.Entries, plan.Remote.Manifest.Entries
	if d == syncore.DirectionDownload {
		from, to = to, from
	}
	existing := make(map[string]string, len(to))
	for _, e := range to {
		existing[e.Path] = e.SHA256
	}
	var deleted, modified, added []string
	for _, e := range from {
		sum, ok := existing[e.Path]
		delete(existing, e.Path)
		switch {
		case !ok:
			added = append(added, e.Path)
		case sum != e.SHA256:
			modified = append(modified, e.Path)
		}
	}
	for p := range existing {
		deleted = append(deleted, p)
	}
	files := []FileChange{}
	for _, g := range []struct {
		label string
		paths []string
	}{
		{"削除", deleted},
		{"変更", modified},
		{"追加", added},
	} {
		slices.Sort(g.paths)
		for _, p := range g.paths {
			files = append(files, FileChange{Label: g.label, Path: p})
		}
	}
	return files
}

func formatModTime(l syncore.LocalState) string {
	if l.ModTime.IsZero() {
		return "—"
	}
	return formatTime(l.ModTime)
}

func filesSummary(entries []syncore.Entry) string {
	var size int64
	for _, e := range entries {
		size += e.Size
	}
	return fmt.Sprintf("%d 個（%s）", len(entries), formatBytes(size))
}

// changesNote は、local と remote が同じなら、上書きでも転送しない（7-O5）ことを伝える。
func changesNote(plan syncore.Plan, d syncore.Direction) string {
	if plan.SameContent() {
		return "同じ内容なので転送しません"
	}
	c := plan.Changes(d)
	return fmt.Sprintf("追加 %d・変更 %d・削除 %d（転送 %s）", c.Added, c.Modified, c.Deleted, formatBytes(c.Bytes))
}

// transferredLabel は、上書きで local と remote が同じだったときは、コアが転送せずに base だけを記録している（7-O5）ので、
// 転送したとは出さない。
func transferredLabel(plan syncore.Plan, d TransferDirection, overwrite bool) string {
	switch {
	case overwrite && plan.SameContent():
		return "local と remote が同じなので、転送しませんでした"
	case d == TransferUpload && overwrite:
		return "アップロードで上書きしました"
	case d == TransferUpload:
		return "アップロードしました"
	case overwrite:
		return "ダウンロードで上書きしました"
	default:
		return "ダウンロードしました"
	}
}

// formatBytes は、小数第 1 位に丸めた後の値で単位を選ぶ。丸める前の値で選ぶと、1 MB の少し手前が「1024.0 KB」になる。
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value, suffix := float64(n)/unit, "KB"
	for _, s := range []string{"MB", "GB", "TB"} {
		if math.Round(value*10)/10 < unit {
			break
		}
		value, suffix = value/unit, s
	}
	return fmt.Sprintf("%.1f %s", value, suffix)
}
