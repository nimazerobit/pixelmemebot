package util

import (
	"testing"

	"github.com/nimazerobit/pixelmemebot/internal/config"
)

func TestToPersianDigits(t *testing.T) {
	if got := ToPersianDigits("2026-01-09 15:30"); got != "۲۰۲۶-۰۱-۰۹ ۱۵:۳۰" {
		t.Fatalf("unexpected ToPersianDigits: %q", got)
	}
}

func TestHumanAgo(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{30, "30 ثانیه"},
		{120, "2 دقیقه"},
		{7200, "2 ساعت"},
		{172800, "2 روز"},
	}
	for _, tc := range cases {
		if got := HumanAgo(tc.sec); got != tc.want {
			t.Errorf("HumanAgo(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}

func TestFmtTSAndPersianDatetime(t *testing.T) {
	ts := int64(1700000000)
	formatted := FmtTS(ts)
	if formatted == "" {
		t.Fatal("expected non-empty FmtTS")
	}
	dtText := GetPersianDatetimeText(&ts, "🗓 از ")
	if dtText == "" {
		t.Fatal("expected non-empty GetPersianDatetimeText")
	}
}

func TestIsOwner(t *testing.T) {
	cfg := config.Config{Owners: []int64{111, 222}}
	if !IsOwner(cfg, 111) || IsOwner(cfg, 333) {
		t.Fatal("IsOwner mismatch")
	}
}
