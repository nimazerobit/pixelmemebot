package bot

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/models"
	"github.com/nimazerobit/pixelmemebot/internal/search"
	"github.com/nimazerobit/pixelmemebot/internal/services"
	"github.com/nimazerobit/pixelmemebot/internal/session"
)

func measureHeap(fn func()) (heapAllocKB, heapInuseKB, sysKB float64) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.GC()
	runtime.ReadMemStats(&after)

	var allocDelta uint64
	if after.HeapAlloc > before.HeapAlloc {
		allocDelta = after.HeapAlloc - before.HeapAlloc
	}
	return float64(allocDelta) / 1024.0, float64(after.HeapInuse) / 1024.0, float64(after.Sys) / 1024.0
}

func BenchmarkRAMUsage_BotProfile(b *testing.B) {
	// 1. Measure baseline config + texts + session store
	cfgStore, err := config.NewStore(
		filepath.Join("..", "..", ".env.example"),
		filepath.Join("..", "..", "config", "texts.json"),
	)
	if err != nil {
		b.Fatal(err)
	}

	// 2. Measure real bot.db if present, or 320-meme equivalent
	dbPath := filepath.Join("..", "..", "bot.db")
	db, err := database.Open(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	runtime.GC()
	var mBefore runtime.MemStats
	runtime.ReadMemStats(&mBefore)

	memeSvc := services.NewMemeService(database.NewMemeRepository(db))
	userSvc := services.NewUserService(database.NewUserRepository(db))
	statusSvc := services.NewStatusService(database.NewStatusRepository(db))
	sessions := session.NewStore()
	_ = NewHandler(cfgStore, userSvc, memeSvc, statusSvc, sessions, nil)

	runtime.GC()
	var mAfterDB runtime.MemStats
	runtime.ReadMemStats(&mAfterDB)

	// Keep references alive
	ctx := context.Background()
	res, err := memeSvc.SearchMemesForInline(ctx, 1, "تست", "", 50, 0)
	if err != nil {
		b.Fatal(err)
	}

	// 3. Measure 10,000-meme in-memory fuzzy index + 10,000 active sessions
	idx10k := search.NewIndex()
	items10k := make([]models.InlineMeme, 10000)
	for i := 0; i < 10000; i++ {
		items10k[i] = models.InlineMeme{
			UUID:       fmt.Sprintf("uuid-%d", i),
			FileID:     fmt.Sprintf("BAACAgQAAxkBAAI-%d", i),
			Title:      fmt.Sprintf("میم شماره %d تست", i),
			Tags:       "tag1, tag2, برین رات",
			Type:       "video",
			UsageCount: i % 100,
			CreatedAt:  int64(1700000000 + i),
		}
	}
	idx10k.Rebuild(items10k)
	for i := int64(1); i <= 10000; i++ {
		sessions.StartNewMeme(i)
		sessions.SetMedia(i, "file-id", "video")
		sessions.SetTitle(i, "Draft Title")
	}

	runtime.GC()
	var mAfter10k runtime.MemStats
	runtime.ReadMemStats(&mAfter10k)

	_ = res
	_ = idx10k.Search("تست", "", nil, 50, 0)

	b.ReportMetric(float64(mAfterDB.HeapAlloc)/1024.0/1024.0, "realDB_heap_MB")
	b.ReportMetric(float64(mAfterDB.Sys)/1024.0/1024.0, "realDB_sys_MB")
	b.ReportMetric(float64(mAfter10k.HeapAlloc)/1024.0/1024.0, "10kScale_heap_MB")
	b.ReportMetric(float64(mAfter10k.Sys)/1024.0/1024.0, "10kScale_sys_MB")
}
