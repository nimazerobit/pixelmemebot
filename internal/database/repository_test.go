package database

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

func setupTestDB(t *testing.T) (*UserRepository, *MemeRepository, *StatusRepository) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return NewUserRepository(db), NewMemeRepository(db), NewStatusRepository(db)
}

func TestUserRepositoryLifecycle(t *testing.T) {
	ctx := context.Background()
	users, _, _ := setupTestDB(t)

	if err := users.Upsert(ctx, 100, "Alice"); err != nil {
		t.Fatal(err)
	}
	if err := users.Upsert(ctx, 100, "Alice Updated"); err != nil {
		t.Fatal(err)
	}
	if err := users.Upsert(ctx, 200, "Bob"); err != nil {
		t.Fatal(err)
	}

	u, err := users.Get(ctx, 100)
	if err != nil || u == nil {
		t.Fatalf("Get failed: %v", err)
	}
	if u.FullName != "Alice Updated" || u.Banned {
		t.Fatalf("unexpected user: %+v", u)
	}

	cnt, err := users.GetUserCount(ctx)
	if err != nil || cnt != 2 {
		t.Fatalf("expected 2 users, got %d (err=%v)", cnt, err)
	}

	if err := users.SetBanStatus(ctx, 100, true); err != nil {
		t.Fatal(err)
	}
	u, _ = users.Get(ctx, 100)
	if !u.Banned {
		t.Fatal("expected user 100 to be banned")
	}

	unbanned, err := users.UnbanAll(ctx)
	if err != nil || unbanned != 1 {
		t.Fatalf("expected 1 unbanned, got %d (err=%v)", unbanned, err)
	}
}

func TestMemeRepositorySearchVotesAndDelete(t *testing.T) {
	ctx := context.Background()
	users, memes, status := setupTestDB(t)

	_ = users.Upsert(ctx, 1, "Publisher One")
	_ = users.Upsert(ctx, 2, "Voter Two")

	m1 := models.Meme{
		UUID:            "uuid-1",
		Title:           "Funny Cat",
		FileID:          "file-cat",
		Type:            "video",
		PublisherUserID: 1,
	}
	m2 := models.Meme{
		UUID:            "uuid-2",
		Title:           "Sad Violin",
		FileID:          "file-violin",
		Type:            "voice",
		PublisherUserID: 1,
	}

	if err := memes.Create(ctx, m1); err != nil {
		t.Fatal(err)
	}
	if err := memes.AddTags(ctx, m1.UUID, []string{"cat", "lol", "animal"}); err != nil {
		t.Fatal(err)
	}
	if err := memes.Create(ctx, m2); err != nil {
		t.Fatal(err)
	}
	if err := memes.AddTags(ctx, m2.UUID, []string{"music", "sad", "violin"}); err != nil {
		t.Fatal(err)
	}

	// Only verified & unbanned memes should appear in inline search.
	if err := memes.UpdateVerification(ctx, m1.UUID, true); err != nil {
		t.Fatal(err)
	}
	if err := memes.UpdateVerification(ctx, m2.UUID, true); err != nil {
		t.Fatal(err)
	}

	// Log usage of m2 by user 2 so m2 ranks first for user 2.
	if err := memes.LogUsage(ctx, m2.UUID, 2, ""); err != nil {
		t.Fatal(err)
	}

	res, err := memes.SearchInline(ctx, 2, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].UUID != m2.UUID {
		t.Fatalf("expected m2 first due to recent usage, got %+v", res)
	}

	// Keyword search by tag
	tagRes, err := memes.SearchInline(ctx, 2, "animal", 10, 0)
	if err != nil || len(tagRes) != 1 || tagRes[0].UUID != m1.UUID {
		t.Fatalf("expected m1 for tag 'animal', got %+v (err=%v)", tagRes, err)
	}

	// Voting
	if err := memes.UpsertVote(ctx, m1.UUID, 2, 1); err != nil {
		t.Fatal(err)
	}
	stats, err := memes.GetVoteStats(ctx, m1.UUID)
	if err != nil || stats.Likes != 1 || stats.Dislikes != 0 {
		t.Fatalf("unexpected vote stats: %+v (err=%v)", stats, err)
	}

	// Leaderboard & BotStats
	botStats, err := status.GetBotStats(ctx)
	if err != nil || botStats.TotalMemes != 2 || botStats.TotalUsers != 2 {
		t.Fatalf("unexpected bot stats: %+v (err=%v)", botStats, err)
	}
	top, err := status.GetTopPublishers(ctx, 10, nil)
	if err != nil || len(top) != 1 || top[0].MemeCount != 2 {
		t.Fatalf("unexpected leaderboard: %+v (err=%v)", top, err)
	}

	// Delete cascade
	ok, err := memes.Delete(ctx, m1.UUID)
	if err != nil || !ok {
		t.Fatalf("Delete failed: ok=%v err=%v", ok, err)
	}
	got, err := memes.GetByUUID(ctx, m1.UUID)
	if err != nil || got != nil {
		t.Fatalf("expected nil after delete, got %+v (err=%v)", got, err)
	}
}
