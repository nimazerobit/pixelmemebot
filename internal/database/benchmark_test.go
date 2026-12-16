package database

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

func seedBenchmarkDB(b *testing.B, memeCount int) (*UserRepository, *MemeRepository) {
	b.Helper()
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	db, err := Open(dbPath)
	if err != nil {
		b.Fatalf("Open failed: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	users := NewUserRepository(db)
	memes := NewMemeRepository(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	for i := 1; i <= 100; i++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users(user_id, full_name) VALUES (?, ?)`, int64(i), fmt.Sprintf("User %d", i)); err != nil {
			b.Fatal(err)
		}
	}
	for i := 1; i <= memeCount; i++ {
		uid := fmt.Sprintf("uuid-%d", i)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO memes (uuid, title, file_id, type, publisher_user_id, is_verified, is_banned) VALUES (?, ?, ?, ?, ?, 1, 0)`,
			uid, fmt.Sprintf("Funny Meme Number %d", i), fmt.Sprintf("file-%d", i), "video", int64((i%100)+1),
		); err != nil {
			b.Fatal(err)
		}
		for t := 0; t < 3; t++ {
			if _, err := tx.ExecContext(ctx, `INSERT INTO meme_tags (meme_uuid, tag) VALUES (?, ?)`, uid, fmt.Sprintf("tag%d", (i+t)%50)); err != nil {
				b.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	return users, memes
}

func BenchmarkSearchInline_10kMemes_Browse(b *testing.B) {
	_, memes := seedBenchmarkDB(b, 10000)
	ctx := context.Background()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var uid int64 = 1
		for pb.Next() {
			uid = (uid % 100) + 1
			res, err := memes.SearchInline(ctx, uid, "", 50, 0)
			if err != nil || len(res) == 0 {
				b.Fatalf("SearchInline failed: len=%d err=%v", len(res), err)
			}
		}
	})
}

func BenchmarkSearchInline_10kMemes_Keyword(b *testing.B) {
	_, memes := seedBenchmarkDB(b, 10000)
	ctx := context.Background()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var uid int64 = 1
		for pb.Next() {
			uid = (uid % 100) + 1
			_, err := memes.SearchInline(ctx, uid, "tag12", 50, 0)
			if err != nil {
				b.Fatalf("SearchInline keyword failed: %v", err)
			}
		}
	})
}

func BenchmarkUserUpsertAndGet(b *testing.B) {
	users, _ := seedBenchmarkDB(b, 100)
	ctx := context.Background()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var uid int64 = 1
		for pb.Next() {
			uid = (uid % 1000) + 1
			if err := users.Upsert(ctx, uid, "Load User"); err != nil {
				b.Fatal(err)
			}
			if _, err := users.Get(ctx, uid); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkMemeVoteAndStats(b *testing.B) {
	_, memes := seedBenchmarkDB(b, 100)
	ctx := context.Background()
	_ = memes.Create(ctx, models.Meme{
		UUID: "bench-vote", Title: "Vote Target", FileID: "f-vote", Type: "voice", PublisherUserID: 1,
	})
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var uid int64 = 1
		for pb.Next() {
			uid = (uid % 500) + 1
			if err := memes.UpsertVote(ctx, "bench-vote", uid, 1); err != nil {
				b.Fatal(err)
			}
			if _, err := memes.GetVoteStats(ctx, "bench-vote"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
