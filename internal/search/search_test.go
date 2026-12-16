package search

import (
	"fmt"
	"testing"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

func TestNormalizeText(t *testing.T) {
	got := NormalizeText("آدرویت\u200cكريمي Venom!")
	want := "ادرویت کریمی venom"
	if got != want {
		t.Fatalf("NormalizeText = %q, want %q", got, want)
	}
}

func TestIndexFuzzyAndMediaFilter(t *testing.T) {
	idx := NewIndex()
	idx.Rebuild([]models.InlineMeme{
		{UUID: "1", Title: "آه له له له", Tags: "brainrot, استاد", Type: "video", UsageCount: 5, CreatedAt: 100},
		{UUID: "2", Title: "خندیدن عمو سالار", Tags: "خنده, ریدم", Type: "voice", UsageCount: 20, CreatedAt: 200},
		{UUID: "3", Title: "از گهواره تا گور", Tags: "venom, ونوم", Type: "video", UsageCount: 2, CreatedAt: 300},
	})

	// Persian Alef Madda normalization: "اه له" matches "آه له له له"
	res := idx.Search("اه له", "", nil, 10, 0)
	if len(res) != 1 || res[0].UUID != "1" {
		t.Fatalf("expected UUID 1 for normalized query, got %+v", res)
	}

	// Typo fuzzy match: "وونم" -> "ونوم"
	res = idx.Search("وونم", "", nil, 10, 0)
	if len(res) == 0 || res[0].UUID != "3" {
		t.Fatalf("expected UUID 3 for fuzzy query 'وونم', got %+v", res)
	}

	// Media type filter: voice only
	res = idx.Search("", "voice", nil, 10, 0)
	if len(res) != 1 || res[0].UUID != "2" {
		t.Fatalf("expected only voice UUID 2, got %+v", res)
	}

	// User recency boost on browse
	res = idx.Search("", "", map[string]int64{"1": 999999}, 10, 0)
	if len(res) != 3 || res[0].UUID != "1" {
		t.Fatalf("expected UUID 1 first due to user recency, got %+v", res)
	}
}

func BenchmarkInMemorySearch_10kMemes_Browse(b *testing.B) {
	idx := seedIndex(10000)
	recent := map[string]int64{"uuid-42": 1700000000, "uuid-99": 1699999000}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			res := idx.Search("", "", recent, 50, 0)
			if len(res) != 50 {
				b.Fatalf("expected 50 results, got %d", len(res))
			}
		}
	})
}

func BenchmarkInMemorySearch_10kMemes_FuzzyKeyword(b *testing.B) {
	idx := seedIndex(10000)
	recent := map[string]int64{"uuid-42": 1700000000}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = idx.Search("venm", "", recent, 50, 0)
		}
	})
}

func seedIndex(n int) *Index {
	items := make([]models.InlineMeme, n)
	for i := 0; i < n; i++ {
		typ := "video"
		if i%3 == 0 {
			typ = "voice"
		}
		items[i] = models.InlineMeme{
			UUID:       fmt.Sprintf("uuid-%d", i),
			Title:      fmt.Sprintf("Meme Title %d استاد", i),
			Tags:       fmt.Sprintf("tag%d, venom, برین رات", i%50),
			Type:       typ,
			UsageCount: i % 100,
			CreatedAt:  int64(1700000000 + i),
		}
	}
	idx := NewIndex()
	idx.Rebuild(items)
	return idx
}
