// Package uuidv7 は、仕様書が HEAD の世代 ID（2 章）・ゲーム ID・セッション ID（8 章）で参照する UUIDv7 の形を検証する。
// syncore と metasync は互いを import しないので、同じ形の検証をここに置いて共有する。
package uuidv7

import "regexp"

var pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Valid は、s が小文字・ハイフン区切りの 36 文字で、版が 7、variant が 8〜b の UUID かを返す。uuid.Parse と違い、
// 大文字・波かっこ・urn:uuid: の形は通さない。
func Valid(s string) bool {
	return pattern.MatchString(s)
}
