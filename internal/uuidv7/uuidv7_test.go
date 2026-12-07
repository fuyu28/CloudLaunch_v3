package uuidv7_test

import (
	"testing"

	"github.com/fuyu28/CloudLaunch_v3/internal/uuidv7"
)

func TestValid(t *testing.T) {
	const valid = "0192d4e8-0000-7000-8000-0000000000aa"
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "小文字の UUIDv7 は当たる", s: valid, want: true},
		{name: "variant が 9 でも当たる", s: "0192d4e8-0000-7000-9000-0000000000aa", want: true},
		{name: "variant が a でも当たる", s: "0192d4e8-0000-7000-a000-0000000000aa", want: true},
		{name: "variant が b でも当たる", s: "0192d4e8-0000-7000-b000-0000000000aa", want: true},
		{name: "大文字を含むと当たらない", s: "0192D4E8-0000-7000-8000-0000000000AA", want: false},
		{name: "版が 4 だと当たらない", s: "0192d4e8-0000-4000-8000-0000000000aa", want: false},
		{name: "variant が 8〜b でないと当たらない", s: "0192d4e8-0000-7000-c000-0000000000aa", want: false},
		{name: "波かっこで囲むと当たらない", s: "{" + valid + "}", want: false},
		{name: "urn:uuid: が付くと当たらない", s: "urn:uuid:" + valid, want: false},
		{name: "ハイフンがないと当たらない", s: "0192d4e80000700080000000000000aa", want: false},
		{name: "1 文字短いと当たらない", s: valid[:35], want: false},
		{name: "1 文字長いと当たらない", s: valid + "a", want: false},
		{name: "前に空白があると当たらない", s: " " + valid, want: false},
		{name: "末尾に改行があると当たらない", s: valid + "\n", want: false},
		{name: "空は当たらない", s: "", want: false},
	}
	for _, tt := range tests {
		t.Run("2章/UUIDv7 の形/"+tt.name, func(t *testing.T) {
			if got := uuidv7.Valid(tt.s); got != tt.want {
				t.Errorf("Valid(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}
