package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExampleEnvAndTexts(t *testing.T) {
	envPath := filepath.Join("..", "..", ".env.example")
	textsPath := filepath.Join("..", "..", "config", "texts.json")

	store, err := NewStore(envPath, textsPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	cfg := store.Config()
	if cfg.BotToken != "BOT-TOKEN" {
		t.Fatalf("unexpected BotToken: %q", cfg.BotToken)
	}
	if cfg.MemeApproveUpvotes != 10 {
		t.Fatalf("unexpected MemeApproveUpvotes: %d", cfg.MemeApproveUpvotes)
	}
	if cfg.MemeRejectGap != 5 {
		t.Fatalf("unexpected MemeRejectGap: %d", cfg.MemeRejectGap)
	}
	if len(cfg.RequiredChats) != 1 {
		t.Fatalf("expected 1 required chat, got %d", len(cfg.RequiredChats))
	}
	if len(cfg.Owners) != 1 || cfg.Owners[0] != 123456789 {
		t.Fatalf("unexpected Owners: %+v", cfg.Owners)
	}

	limits := store.Limits()
	if limits.MinTagCount != 1 {
		t.Fatalf("expected MinTagCount=1, got %d", limits.MinTagCount)
	}

	texts := store.Texts()
	if texts.MainMenu.Title == "" || texts.Admin.PanelText == "" || texts.ConvertToVoice.Help == "" {
		t.Fatal("expected non-empty localized texts")
	}
}

func TestReloadConfigAndTexts(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	textsPath := filepath.Join(dir, "texts.json")

	if err := os.WriteFile(envPath, []byte("BOT_TOKEN=t1\nVERSION=v1\nMIN_TAG_COUNT=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(textsPath, []byte(`{"help":"old"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(envPath, textsPath)
	if err != nil {
		t.Fatal(err)
	}
	if store.Config().Version != "v1" || store.Texts().Help != "old" {
		t.Fatal("initial values mismatch")
	}

	if err := os.WriteFile(envPath, []byte("BOT_TOKEN=t1\nVERSION=v2\nMIN_TAG_COUNT=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(textsPath, []byte(`{"help":"new"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := store.ReloadConfig(); err != nil {
		t.Fatal(err)
	}
	if err := store.ReloadTexts(); err != nil {
		t.Fatal(err)
	}

	if store.Config().Version != "v2" {
		t.Fatalf("expected reloaded version v2, got %q", store.Config().Version)
	}
	if store.Limits().MinTagCount != 2 {
		t.Fatalf("expected reloaded MinTagCount 2, got %d", store.Limits().MinTagCount)
	}
	if store.Texts().Help != "new" {
		t.Fatalf("expected reloaded help 'new', got %q", store.Texts().Help)
	}
}

func TestFormat(t *testing.T) {
	got := Format("Hello {name}, count={count}", map[string]string{
		"name":  "Nima",
		"count": "42",
	})
	if got != "Hello Nima, count=42" {
		t.Fatalf("unexpected Format result: %q", got)
	}
}

func BenchmarkConfigFormat(b *testing.B) {
	tmpl := "<b>ℹ️ اطلاعات کاربر</b>\n\n<b>• شناسه:</b> <code>{user_id}</code>\n<b>• میم های ثبت شده:</b> {total_memes}"
	vars := map[string]string{"user_id": "123456789", "total_memes": "۴۲"}
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = Format(tmpl, vars)
		}
	})
}
