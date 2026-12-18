package bot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/services"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/voice"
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

func newMockTelegramBot(t *testing.T) (*gotgbot.Bot, *[]string) {
	t.Helper()
	var sentPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentPaths = append(sentPaths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/getChatMember") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"status": "member",
					"user": map[string]any{
						"id":         4001,
						"is_bot":     false,
						"first_name": "Test",
					},
				},
			})
			return
		}
		resp := map[string]any{
			"ok": true,
			"result": map[string]any{
				"message_id": 101,
				"date":       1700000000,
				"chat": map[string]any{
					"id":   3001,
					"type": "private",
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)

	bot := &gotgbot.Bot{
		User: gotgbot.User{Id: 9999, IsBot: true, FirstName: "TestBot"},
		BotClient: &gotgbot.BaseBotClient{
			Client: *srv.Client(),
			DefaultRequestOpts: &gotgbot.RequestOpts{
				APIURL: srv.URL,
			},
		},
	}
	return bot, &sentPaths
}

func TestExtractVoiceMedia(t *testing.T) {
	if _, ok := extractVoiceMedia(&gotgbot.Message{Text: "hello"}); ok {
		t.Fatal("expected text message not to extract voice media")
	}
	if m, ok := extractVoiceMedia(&gotgbot.Message{Voice: &gotgbot.Voice{FileId: "v1", Duration: 5, FileSize: 100}}); !ok || m.fileID != "v1" || m.inputExt != ".ogg" {
		t.Fatalf("unexpected voice extraction: %+v ok=%v", m, ok)
	}
	if m, ok := extractVoiceMedia(&gotgbot.Message{Video: &gotgbot.Video{FileId: "vid1", Duration: 10, FileSize: 200}}); !ok || m.fileID != "vid1" || m.inputExt != ".mp4" {
		t.Fatalf("unexpected video extraction: %+v ok=%v", m, ok)
	}
	if m, ok := extractVoiceMedia(&gotgbot.Message{Document: &gotgbot.Document{FileId: "doc1", MimeType: "audio/mpeg", FileName: "song.mp3"}}); !ok || m.fileID != "doc1" || m.inputExt != ".mp3" {
		t.Fatalf("unexpected audio document extraction: %+v ok=%v", m, ok)
	}
	if _, ok := extractVoiceMedia(&gotgbot.Message{Document: &gotgbot.Document{FileId: "doc2", MimeType: "application/pdf"}}); ok {
		t.Fatal("expected pdf document not to extract voice media")
	}
}

func TestVoiceCommandFlows(t *testing.T) {
	h, _, _ := newTestHandler(t)
	bot, sentTexts := newMockTelegramBot(t)
	h.voice = voice.NewWorker(bot, h.cfg, nil)

	const uid int64 = 3001
	const chatID int64 = 3001

	// 1. /voice without reply -> asks user and waits in StepVoiceMedia
	ctxNoReply := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 1,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/voice",
			},
		},
	}
	if err := h.ConvertToVoice(bot, ctxNoReply); err != nil {
		t.Fatalf("ConvertToVoice without reply failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepVoiceMedia {
		t.Fatalf("expected StepVoiceMedia, got %v", h.sessions.GetStep(uid))
	}

	// 2. Invalid non-media message keeps waiting in StepVoiceMedia
	ctxInvalid := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 2,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "not media",
			},
		},
	}
	if err := h.HandleMessage(bot, ctxInvalid); err != nil {
		t.Fatalf("HandleMessage invalid media failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepVoiceMedia {
		t.Fatalf("expected to remain in StepVoiceMedia after invalid input, got %v", h.sessions.GetStep(uid))
	}

	// 3. /cancel clears StepVoiceMedia
	ctxCancel := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 3,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/cancel",
			},
		},
	}
	if err := h.Cancel(bot, ctxCancel); err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepNone {
		t.Fatalf("expected StepNone after /cancel, got %v", h.sessions.GetStep(uid))
	}

	// 4. /voice without reply followed by valid video clears session and enqueues
	if err := h.ConvertToVoice(bot, ctxNoReply); err != nil {
		t.Fatalf("ConvertToVoice without reply (2) failed: %v", err)
	}
	ctxVideo := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 4,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Video:     &gotgbot.Video{FileId: "vid-123", Duration: 5, FileSize: 1024},
			},
		},
	}
	if err := h.HandleMessage(bot, ctxVideo); err != nil {
		t.Fatalf("HandleMessage video failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepNone {
		t.Fatalf("expected StepNone after valid video, got %v", h.sessions.GetStep(uid))
	}

	// 5. /voice replying directly to a voice message enqueues immediately
	ctxReply := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 5,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/voice",
				ReplyToMessage: &gotgbot.Message{
					MessageId: 50,
					Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
					Voice:     &gotgbot.Voice{FileId: "voice-123", Duration: 3, FileSize: 512},
				},
			},
		},
	}
	if err := h.ConvertToVoice(bot, ctxReply); err != nil {
		t.Fatalf("ConvertToVoice with reply failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepNone {
		t.Fatalf("expected StepNone after reply /voice, got %v", h.sessions.GetStep(uid))
	}
	if len(*sentTexts) == 0 {
		t.Fatal("expected bot to send messages during voice command flows")
	}
}

func TestNewCommandReplyFlows(t *testing.T) {
	h, _, _ := newTestHandler(t)
	bot, _ := newMockTelegramBot(t)

	const uid int64 = 4001
	const chatID int64 = 4001

	// 1. /new without reply -> StepMedia
	ctxNoReply := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 1,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/new",
			},
		},
	}
	if err := h.NewMeme(bot, ctxNoReply); err != nil {
		t.Fatalf("NewMeme without reply failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepMedia {
		t.Fatalf("expected StepMedia, got %v", h.sessions.GetStep(uid))
	}

	// 2. /new replying to voice -> selects media directly and enters StepTitle
	ctxReplyVoice := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 2,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/new",
				ReplyToMessage: &gotgbot.Message{
					MessageId: 20,
					Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
					Voice:     &gotgbot.Voice{FileId: "voice-new-1", Duration: 4, FileSize: 400},
				},
			},
		},
	}
	if err := h.NewMeme(bot, ctxReplyVoice); err != nil {
		t.Fatalf("NewMeme replying to voice failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepTitle {
		t.Fatalf("expected StepTitle, got %v", h.sessions.GetStep(uid))
	}
	draft := h.sessions.GetDraft(uid)
	if draft == nil || draft.FileID != "voice-new-1" || draft.MediaType != "voice" {
		t.Fatalf("unexpected draft after /new reply: %+v", draft)
	}

	// 3. /new replying to video -> selects video directly and enters StepTitle
	ctxReplyVideo := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 3,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/new",
				ReplyToMessage: &gotgbot.Message{
					MessageId: 30,
					Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
					Video:     &gotgbot.Video{FileId: "video-new-1", Duration: 6, FileSize: 800},
				},
			},
		},
	}
	if err := h.NewMeme(bot, ctxReplyVideo); err != nil {
		t.Fatalf("NewMeme replying to video failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepTitle {
		t.Fatalf("expected StepTitle, got %v", h.sessions.GetStep(uid))
	}
	draft = h.sessions.GetDraft(uid)
	if draft == nil || draft.FileID != "video-new-1" || draft.MediaType != "video" {
		t.Fatalf("unexpected draft after /new video reply: %+v", draft)
	}

	// 4. /new replying to invalid text -> clears session
	ctxReplyInvalid := &ext.Context{
		EffectiveUser: &gotgbot.User{Id: uid, FirstName: "Test"},
		EffectiveChat: &gotgbot.Chat{Id: chatID, Type: "private"},
		Update: &gotgbot.Update{
			Message: &gotgbot.Message{
				MessageId: 4,
				Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
				From:      &gotgbot.User{Id: uid, FirstName: "Test"},
				Text:      "/new",
				ReplyToMessage: &gotgbot.Message{
					MessageId: 40,
					Chat:      gotgbot.Chat{Id: chatID, Type: "private"},
					Text:      "plain text",
				},
			},
		},
	}
	if err := h.NewMeme(bot, ctxReplyInvalid); err != nil {
		t.Fatalf("NewMeme replying to invalid text failed: %v", err)
	}
	if h.sessions.GetStep(uid) != session.StepNone {
		t.Fatalf("expected StepNone after invalid reply, got %v", h.sessions.GetStep(uid))
	}
}

type capturedReq struct {
	path string
	body string
}

func newCapturingMockBot(t *testing.T) (*gotgbot.Bot, *[]capturedReq) {
	t.Helper()
	var reqs []capturedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		reqs = append(reqs, capturedReq{path: r.URL.Path, body: string(raw)})
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/getChat") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"id":         5001,
					"type":       "private",
					"first_name": "Attacker",
				},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/answerInlineQuery") || strings.HasSuffix(r.URL.Path, "/sendChatAction") {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"result": map[string]any{
				"message_id": 101,
				"date":       1700000000,
				"chat": map[string]any{
					"id":   5001,
					"type": "private",
				},
			},
		})
	}))
	t.Cleanup(srv.Close)

	bot := &gotgbot.Bot{
		User: gotgbot.User{Id: 9999, IsBot: true, FirstName: "TestBot"},
		BotClient: &gotgbot.BaseBotClient{
			Client: *srv.Client(),
			DefaultRequestOpts: &gotgbot.RequestOpts{
				APIURL: srv.URL,
			},
		},
	}
	return bot, &reqs
}

func newTestHandlerWithEnv(t *testing.T, extraEnv string) (*Handler, *services.UserService, *services.MemeService) {
	t.Helper()
	baseEnv, err := os.ReadFile(filepath.Join("..", "..", ".env.example"))
	if err != nil {
		t.Fatalf("ReadFile .env.example failed: %v", err)
	}
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, append(baseEnv, []byte("\n"+extraEnv)...), 0o600); err != nil {
		t.Fatalf("WriteFile temp .env failed: %v", err)
	}
	cfgStore, err := config.NewStore(
		envPath,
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

func TestDailyUsageLimitAndResetTimer(t *testing.T) {
	hDefault, _, _ := newTestHandler(t)
	limits := hDefault.cfg.Limits()
	if limits.DailyUsageLimit != 500 || limits.PremiumDailyUsageLimit != 1000 {
		t.Fatalf("unexpected default limits: %+v", limits)
	}
	if got := dailyLimitForUser(limits, false); got != 500 {
		t.Fatalf("expected 500 for non-premium, got %d", got)
	}
	if got := dailyLimitForUser(limits, true); got != 1000 {
		t.Fatalf("expected 1000 for premium, got %d", got)
	}

	// Verify reset timer formatting at 22:30:15 UTC -> 01:29:45 remaining (in Persian digits)
	sampleTime := time.Date(2026, 12, 18, 22, 30, 15, 0, time.UTC)
	if got := formatResetTimerUTC(sampleTime); got != "۰۱:۲۹:۴۵" {
		t.Fatalf("unexpected reset timer: %q", got)
	}

	h, userSvc, memeSvc := newTestHandlerWithEnv(t, "DAILY_USAGE_LIMIT=2\nPREMIUM_DAILY_USAGE_LIMIT=4\n")
	bot, reqs := newCapturingMockBot(t)
	ctx := context.Background()

	const uid int64 = 5001
	if err := userSvc.RegisterUser(ctx, uid, "NormalUser"); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.AddMeme(ctx, "m-lim", "تست", "f1", "voice", uid, []string{"تگ"}); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.VerifyMeme(ctx, "m-lim", true); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := memeSvc.RecordUsage(ctx, "m-lim", uid, ""); err != nil {
			t.Fatal(err)
		}
	}

	// Non-premium user has 2 usages -> hits limit of 2 -> sees reset timer button
	iqNormal := &ext.Context{
		Update: &gotgbot.Update{
			InlineQuery: &gotgbot.InlineQuery{
				Id:   "iq-1",
				From: gotgbot.User{Id: uid, FirstName: "NormalUser", IsPremium: false},
			},
		},
	}
	if err := h.InlineMemeSearch(bot, iqNormal); err != nil {
		t.Fatalf("InlineMemeSearch normal failed: %v", err)
	}
	var foundLimitBtn bool
	for _, rq := range *reqs {
		if strings.HasSuffix(rq.path, "/answerInlineQuery") && strings.Contains(rq.body, `"start_parameter":"limit"`) {
			foundLimitBtn = true
		}
	}
	if !foundLimitBtn {
		t.Fatalf("expected inline answer with limit start_parameter, got %+v", *reqs)
	}

	// Same user with IsPremium=true has limit 4 -> 2 usages is still allowed
	*reqs = nil
	iqPremium := &ext.Context{
		Update: &gotgbot.Update{
			InlineQuery: &gotgbot.InlineQuery{
				Id:   "iq-2",
				From: gotgbot.User{Id: uid, FirstName: "PremiumUser", IsPremium: true},
			},
		},
	}
	if err := h.InlineMemeSearch(bot, iqPremium); err != nil {
		t.Fatalf("InlineMemeSearch premium failed: %v", err)
	}
	for _, rq := range *reqs {
		if strings.HasSuffix(rq.path, "/answerInlineQuery") && strings.Contains(rq.body, `"start_parameter":"limit"`) {
			t.Fatalf("did not expect premium user at 2/4 usages to hit limit")
		}
	}
}

func TestFloodDetectionAndAdminBanAlert(t *testing.T) {
	h, _, memeSvc := newTestHandlerWithEnv(t, "FLOOD_WINDOW_SECONDS=60\nFLOOD_MAX_QUERIES=3\nADMINS=9001\n")
	bot, reqs := newCapturingMockBot(t)
	ctx := context.Background()

	if err := memeSvc.AddMeme(ctx, "m-fl", "فلود", "f2", "voice", 9001, []string{"تگ"}); err != nil {
		t.Fatal(err)
	}
	if err := memeSvc.VerifyMeme(ctx, "m-fl", true); err != nil {
		t.Fatal(err)
	}

	attacker := gotgbot.User{
		Id:        6001,
		FirstName: "Scraper",
		Username:  "scraper_bot",
	}

	// First 3 queries are within limit; 4th triggers flood + admin alert
	for i := range 4 {
		iq := &ext.Context{
			Update: &gotgbot.Update{
				InlineQuery: &gotgbot.InlineQuery{
					Id:    "iq-flood-" + string(rune('a'+i)),
					From:  attacker,
					Query: "test",
				},
			},
		}
		if err := h.InlineMemeSearch(bot, iq); err != nil {
			t.Fatalf("InlineMemeSearch %d failed: %v", i, err)
		}
	}

	var alertBody string
	for _, rq := range *reqs {
		if strings.HasSuffix(rq.path, "/sendMessage") && strings.Contains(rq.body, "6001") {
			alertBody = rq.body
			break
		}
	}
	if alertBody == "" {
		t.Fatalf("expected flood alert sendMessage to admin, got %+v", *reqs)
	}
	if !strings.Contains(alertBody, "@scraper_bot") {
		t.Fatalf("expected flood alert to mention @scraper_bot, got %s", alertBody)
	}
	if !strings.Contains(alertBody, "admin_panel_banuser:6001") {
		t.Fatalf("expected flood alert to include inline ban button callback, got %s", alertBody)
	}
}
