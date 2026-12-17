package bot

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/services"
	"github.com/nimazerobit/pixelmemebot/internal/session"
)

func newTestHandler(t *testing.T) (*Handler, *services.UserService, *services.MemeService) {
	t.Helper()
	cfgStore, err := config.NewStore(
		filepath.Join("..", "..", ".env.example"),
		filepath.Join("..", "..", "config", "texts.json"),
	)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	db, err := database.Open(filepath.Join(t.TempDir(), "bot_test.db"))
	if err != nil {
		t.Fatalf("database.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	userSvc := services.NewUserService(database.NewUserRepository(db))
	memeSvc := services.NewMemeService(database.NewMemeRepository(db))
	statusSvc := services.NewStatusService(database.NewStatusRepository(db))
	sessions := session.NewStore()

	h := NewHandler(cfgStore, userSvc, memeSvc, statusSvc, sessions, nil)
	return h, userSvc, memeSvc
}

func TestCommandArgs(t *testing.T) {
	ctx1 := &ext.Context{
		EffectiveMessage: &gotgbot.Message{Text: "/leaderboard"},
	}
	if args := commandArgs(ctx1); len(args) != 0 {
		t.Fatalf("expected 0 args for /leaderboard, got %v", args)
	}

	ctx2 := &ext.Context{
		EffectiveMessage: &gotgbot.Message{Text: "/broadcast 448517422"},
	}
	args2 := commandArgs(ctx2)
	if len(args2) != 1 || args2[0] != "448517422" {
		t.Fatalf("expected [448517422], got %v", args2)
	}

	ctx3 := &ext.Context{
		EffectiveMessage: &gotgbot.Message{Text: "/leaderboard 1700000000"},
	}
	args3 := commandArgs(ctx3)
	if len(args3) != 1 || args3[0] != "1700000000" {
		t.Fatalf("expected [1700000000], got %v", args3)
	}
}

func TestLeaderboardAndMemeLifecycle(t *testing.T) {
	h, userSvc, memeSvc := newTestHandler(t)
	ctx := context.Background()

	if err := userSvc.RegisterUser(ctx, 1001, "Nima"); err != nil {
		t.Fatal(err)
	}

	// Empty leaderboard
	emptyText, err := h.buildLeaderboardText(1001, nil)
	if err != nil || emptyText == "" {
		t.Fatalf("unexpected empty leaderboard: %q err=%v", emptyText, err)
	}

	// Add meme with 1 tag, verify, edit title & tags, search
	if err := memeSvc.AddMeme(ctx, "m-1", "تست میم", "file-1", "video", 1001, []string{"تگ"}); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.VerifyMeme(ctx, "m-1", true); err != nil {
		t.Fatal(err)
	}

	res, err := memeSvc.SearchMemesForInline(ctx, 1001, "تست", "", 10, 0)
	if err != nil || len(res) != 1 || res[0].UUID != "m-1" {
		t.Fatalf("expected meme m-1 in search, got %+v (err=%v)", res, err)
	}

	if err := memeSvc.UpdateTitle(ctx, "m-1", "عنوان جدید"); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.UpdateTags(ctx, "m-1", []string{"جدید"}); err != nil {
		t.Fatal(err)
	}

	res2, err := memeSvc.SearchMemesForInline(ctx, 1001, "جدید", "", 10, 0)
	if err != nil || len(res2) != 1 || res2[0].Title != "عنوان جدید" {
		t.Fatalf("expected updated meme in search, got %+v (err=%v)", res2, err)
	}

	lbText, err := h.buildLeaderboardText(1001, nil)
	if err != nil || !strings.Contains(lbText, "Nima") {
		t.Fatalf("expected leaderboard to contain Nima, got %q (err=%v)", lbText, err)
	}

	// Admin info text & keyboard
	full, err := memeSvc.GetMemeFullDetails(ctx, "m-1")
	if err != nil || full == nil {
		t.Fatalf("GetMemeFullDetails failed: %v", err)
	}
	info := h.buildAdminInfoText(full)
	if !strings.Contains(info, "عنوان جدید") || !strings.Contains(info, "✅ فعال") {
		t.Fatalf("expected admin info to contain updated title and active status, got %q", info)
	}
	kb := h.buildAdminActionKeyboard(full)
	if len(kb.InlineKeyboard) != 4 {
		t.Fatalf("expected 4 keyboard rows, got %d", len(kb.InlineKeyboard))
	}
	if kb.InlineKeyboard[0][1].Text != h.cfg.Texts().Meme.MemeAdmin.Buttons.Ban {
		t.Fatalf("expected ban button when not banned, got %q", kb.InlineKeyboard[0][1].Text)
	}
	full.IsBanned = true
	infoBanned := h.buildAdminInfoText(full)
	if !strings.Contains(infoBanned, "🚫 بن شده") {
		t.Fatalf("expected admin info to contain banned status, got %q", infoBanned)
	}
	kbBanned := h.buildAdminActionKeyboard(full)
	if kbBanned.InlineKeyboard[0][1].Text != h.cfg.Texts().Meme.MemeAdmin.Buttons.Unban {
		t.Fatalf("expected unban button when banned, got %q", kbBanned.InlineKeyboard[0][1].Text)
	}
}

func TestMainMenuRandomProfileAndTopMemes(t *testing.T) {
	h, userSvc, memeSvc := newTestHandler(t)
	ctx := context.Background()

	if err := userSvc.RegisterUser(ctx, 2001, "Ali"); err != nil {
		t.Fatal(err)
	}

	// Main menu keyboard buttons
	menuKb := h.mainMenuKeyboard()
	var callbacks []string
	var hasSearch, hasShare bool
	for _, row := range menuKb.InlineKeyboard {
		for _, btn := range row {
			if btn.SwitchInlineQueryCurrentChat != nil {
				hasSearch = true
			}
			if btn.SwitchInlineQuery != nil {
				hasShare = true
			}
			if btn.CallbackData != "" {
				callbacks = append(callbacks, btn.CallbackData)
			}
		}
	}
	if !hasSearch || !hasShare {
		t.Fatalf("expected both search and share inline buttons, got hasSearch=%v hasShare=%v", hasSearch, hasShare)
	}
	expectedCbs := []string{"mainmenu_new", "mainmenu_leaderboard", "mainmenu_voice", "mainmenu_profile", "mainmenu_help"}
	joinedCbs := strings.Join(callbacks, ",")
	for _, want := range expectedCbs {
		if !strings.Contains(joinedCbs, want) {
			t.Fatalf("expected callback %q in main menu, got %v", want, callbacks)
		}
	}

	// Random meme when empty
	rndEmpty, err := memeSvc.GetRandomMeme(ctx)
	if err != nil || rndEmpty != nil {
		t.Fatalf("expected nil random meme when empty, got %+v (err=%v)", rndEmpty, err)
	}

	// Top memes when unused
	topEmpty, err := h.buildTopMemesText()
	if err != nil || topEmpty == "" {
		t.Fatalf("unexpected empty top memes text: %q (err=%v)", topEmpty, err)
	}

	// Add verified meme and record usage
	if err := memeSvc.AddMeme(ctx, "m-rnd", "میم رندوم", "file-rnd", "voice", 2001, []string{"تگ"}); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.VerifyMeme(ctx, "m-rnd", true); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.RecordUsage(ctx, "m-rnd", 2001, ""); err != nil {
		t.Fatal(err)
	}

	rnd, err := memeSvc.GetRandomMeme(ctx)
	if err != nil || rnd == nil || rnd.UUID != "m-rnd" {
		t.Fatalf("expected random meme m-rnd, got %+v (err=%v)", rnd, err)
	}

	topText, err := h.buildTopMemesText()
	if err != nil || !strings.Contains(topText, "میم رندوم") {
		t.Fatalf("expected top memes text to contain میم رندوم, got %q (err=%v)", topText, err)
	}

	profileText, err := h.buildProfileText(2001)
	if err != nil || !strings.Contains(profileText, "2001") {
		t.Fatalf("expected profile text to contain 2001, got %q (err=%v)", profileText, err)
	}

	lbKb := h.leaderboardKeyboard(true, "publishers")
	if len(lbKb.InlineKeyboard) != 2 || lbKb.InlineKeyboard[0][0].CallbackData != "mainmenu_topmemes" {
		t.Fatalf("unexpected leaderboard keyboard: %+v", lbKb.InlineKeyboard)
	}
	tmKb := h.leaderboardKeyboard(false, "topmemes")
	if len(tmKb.InlineKeyboard) != 1 || tmKb.InlineKeyboard[0][0].CallbackData != "mainmenu_leaderboard" {
		t.Fatalf("unexpected topmemes keyboard: %+v", tmKb.InlineKeyboard)
	}

	_, topItems, err := h.buildTopMemesData()
	if err != nil || len(topItems) != 1 {
		t.Fatalf("expected 1 top meme item, got %+v (err=%v)", topItems, err)
	}
	numberedKb := h.topMemesKeyboard(true, topItems)
	if len(numberedKb.InlineKeyboard) != 3 || numberedKb.InlineKeyboard[0][0].CallbackData != "topmeme:m-rnd" {
		t.Fatalf("expected numbered topmeme button, got %+v", numberedKb.InlineKeyboard)
	}

	cmds := h.PublicBotCommands()
	for _, c := range cmds {
		switch c.Command {
		case "user", "users", "adminpanel", "broadcast":
			t.Fatalf("admin/owner command %q must not be in PublicBotCommands", c.Command)
		}
	}
	if len(cmds) != 10 {
		t.Fatalf("expected 10 public commands, got %d", len(cmds))
	}
}
