package bot

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/models"
	"github.com/nimazerobit/pixelmemebot/internal/services"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/util"
	"github.com/nimazerobit/pixelmemebot/internal/voice"
)

const devStickerID = "CAACAgQAAxkBAAEYQ2VoyzUvLPliEpY_GyNMY7xdu6zd-gAC_RoAArthMFIYwE-KUPkN9zYE"

type Handler struct {
	cfg      *config.Store
	users    *services.UserService
	memes    *services.MemeService
	status   *services.StatusService
	sessions *session.Store
	voice    *voice.Worker
	flood    *floodTracker

	missingMu            sync.Mutex
	reportedMissingChats map[int64]struct{}
}

func NewHandler(
	cfg *config.Store,
	users *services.UserService,
	memes *services.MemeService,
	status *services.StatusService,
	sessions *session.Store,
	voiceWorker *voice.Worker,
) *Handler {
	return &Handler{
		cfg:                  cfg,
		users:                users,
		memes:                memes,
		status:               status,
		sessions:             sessions,
		voice:                voiceWorker,
		flood:                newFloodTracker(),
		reportedMissingChats: make(map[int64]struct{}),
	}
}

func (h *Handler) Register(d *ext.Dispatcher) {
	// Commands
	d.AddHandler(handlers.NewCommand("start", h.Start))
	d.AddHandler(handlers.NewCommand("help", h.Help))
	d.AddHandler(handlers.NewCommand("dev", h.Developer))
	d.AddHandler(handlers.NewCommand("voice", h.ConvertToVoice))
	d.AddHandler(handlers.NewCommand("leaderboard", h.LeaderboardShow))
	d.AddHandler(handlers.NewCommand("topmemes", h.TopMemesShow))
	d.AddHandler(handlers.NewCommand("random", h.RandomMeme))
	d.AddHandler(handlers.NewCommand("profile", h.Profile))
	d.AddHandler(handlers.NewCommand("new", h.NewMeme))
	d.AddHandler(handlers.NewCommand("cancel", h.Cancel))

	d.AddHandler(handlers.NewCommand("user", h.AdminUserInfo))
	d.AddHandler(handlers.NewCommand("users", h.AdminAllUsers))
	d.AddHandler(handlers.NewCommand("adminpanel", h.AdminPanelShow))
	d.AddHandler(handlers.NewCommand("broadcast", h.AdminBroadcast))

	// Callbacks (specific prefixes before general ones)
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("mainmenu_"), h.MainMenuCallbacks))
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("topmeme:"), h.TopMemeSendCallback))
	d.AddHandler(handlers.NewCallback(callbackquery.Equal("emptycallback"), h.GlobalCallbacks))
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("ma:"), h.MemeAdminCallbacks))
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("admin_vote:"), h.AdminMemeDecision))
	d.AddHandler(handlers.NewCallback(func(cq *gotgbot.CallbackQuery) bool {
		return strings.HasPrefix(cq.Data, "admin_panel") || strings.HasPrefix(cq.Data, "reload_")
	}, h.AdminPanelCallbacks))
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("meme_vote:"), h.MemeVote))
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("meme_"), h.MemeConfirm))
	d.AddHandler(handlers.NewCallback(callbackquery.Equal("check_join_status"), h.CheckJoinStatusCallback))

	// Inline queries
	d.AddHandler(handlers.NewInlineQuery(nil, h.InlineMemeSearch))
	d.AddHandler(handlers.NewChosenInlineResult(nil, h.OnMemeChosen))

	// Non-command messages (handles /new conversation steps first, then pending admin edits)
	d.AddHandler(handlers.NewMessage(func(msg *gotgbot.Message) bool {
		return !message.Command(msg)
	}, h.HandleMessage))
}

func (h *Handler) PublicBotCommands() []gotgbot.BotCommand {
	return []gotgbot.BotCommand{
		{Command: "start", Description: "شروع و نمایش منوی اصلی"},
		{Command: "new", Description: "ارسال میم جدید"},
		{Command: "random", Description: "دریافت میم شانسی"},
		{Command: "leaderboard", Description: "لیدربرد برترین میمرها"},
		{Command: "topmemes", Description: "میم‌های پرکاربرد"},
		{Command: "profile", Description: "پروفایل کاربری"},
		{Command: "voice", Description: "تبدیل فایل صوتی یا ویدیو به ویس"},
		{Command: "help", Description: "راهنمای ربات"},
		{Command: "dev", Description: "اطلاعات سازنده و نسخه ربات"},
		{Command: "cancel", Description: "لغو عملیات فعلی"},
	}
}

func (h *Handler) SetCommands(b *gotgbot.Bot) error {
	cmds := h.PublicBotCommands()
	if _, err := b.SetMyCommands(cmds, &gotgbot.SetMyCommandsOpts{
		Scope: gotgbot.BotCommandScopeDefault{},
	}); err != nil {
		return err
	}
	if _, err := b.SetMyCommands(cmds, &gotgbot.SetMyCommandsOpts{
		Scope: gotgbot.BotCommandScopeAllPrivateChats{},
	}); err != nil {
		return err
	}
	return nil
}

func (h *Handler) Start(b *gotgbot.Bot, ctx *ext.Context) error {
	if isGroupOrChannel(ctx.EffectiveChat) {
		return nil
	}
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	return h.showMainMenu(b, ctx)
}

func (h *Handler) Help(b *gotgbot.Bot, ctx *ext.Context) error {
	return h.showHelp(b, ctx)
}

func (h *Handler) Developer(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	msgID := ctx.EffectiveMessage.MessageId
	chatID := ctx.EffectiveChat.Id
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	_, _ = b.SendSticker(chatID, gotgbot.InputFileByID(devStickerID), &gotgbot.SendStickerOpts{
		ReplyParameters: &gotgbot.ReplyParameters{MessageId: msgID},
	})
	_, err := b.SendMessage(chatID, config.Format(texts.Dev, map[string]string{
		"version": cfg.Version,
	}), &gotgbot.SendMessageOpts{
		ReplyParameters: &gotgbot.ReplyParameters{MessageId: msgID},
		ParseMode:       gotgbot.ParseModeHTML,
	})
	return err
}

func (h *Handler) Cancel(b *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser != nil {
		h.sessions.Clear(ctx.EffectiveUser.Id)
	}
	texts := h.cfg.Texts()
	if ctx.Message != nil {
		_, err := ctx.Message.Reply(b, texts.Cancel, &gotgbot.SendMessageOpts{
			ReplyMarkup: gotgbot.ReplyKeyboardRemove{RemoveKeyboard: true},
		})
		return err
	}
	return nil
}

func (h *Handler) GlobalCallbacks(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	if q.Data == "emptycallback" {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text: `¯\_(ツ)_/¯`,
		})
	}
	return nil
}

func (h *Handler) mainMenuKeyboard() gotgbot.InlineKeyboardMarkup {
	texts := h.cfg.Texts()
	empty := ""
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:                         texts.MainMenu.Buttons.Search,
					SwitchInlineQueryCurrentChat: &empty,
				},
			},
			{
				{
					Text:              texts.MainMenu.Buttons.Share,
					SwitchInlineQuery: &empty,
				},
			},
			{
				{
					Text:         texts.MainMenu.Buttons.NewMeme,
					CallbackData: "mainmenu_new",
				},
				{
					Text:         texts.MainMenu.Buttons.Leaderboard,
					CallbackData: "mainmenu_leaderboard",
				},
			},
			{
				{
					Text:         texts.MainMenu.Buttons.ConvertToVoice,
					CallbackData: "mainmenu_voice",
				},
				{
					Text:         texts.MainMenu.Buttons.Profile,
					CallbackData: "mainmenu_profile",
				},
			},
			{
				{
					Text:         texts.MainMenu.Buttons.Help,
					CallbackData: "mainmenu_help",
					Style:        "primary",
				},
			},
		},
	}
}

func (h *Handler) sendOrEditMenu(b *gotgbot.Bot, ctx *ext.Context, text string, kb gotgbot.InlineKeyboardMarkup) error {
	if ctx.CallbackQuery != nil && ctx.CallbackQuery.Message != nil {
		_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:        text,
			ChatId:      ctx.CallbackQuery.Message.GetChat().Id,
			MessageId:   ctx.CallbackQuery.Message.GetMessageId(),
			ReplyMarkup: kb,
			ParseMode:   gotgbot.ParseModeHTML,
		})
		return err
	}
	_, err := b.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
		ReplyMarkup: kb,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return err
}

func (h *Handler) showMainMenu(b *gotgbot.Bot, ctx *ext.Context) error {
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	text := config.Format(texts.MainMenu.Title, map[string]string{"version": cfg.Version})
	return h.sendOrEditMenu(b, ctx, text, h.mainMenuKeyboard())
}

func (h *Handler) showHelp(b *gotgbot.Bot, ctx *ext.Context) error {
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	text := config.Format(texts.Help, map[string]string{"version": cfg.Version})
	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: texts.BackToMain, CallbackData: "mainmenu_show", Style: "primary"}},
		},
	}
	return h.sendOrEditMenu(b, ctx, text, kb)
}

func (h *Handler) showVoiceHelp(b *gotgbot.Bot, ctx *ext.Context) error {
	texts := h.cfg.Texts()
	if ctx.EffectiveUser != nil && ctx.EffectiveChat != nil {
		h.sessions.StartVoiceConvert(ctx.EffectiveUser.Id, ctx.EffectiveChat.Id)
	}
	_, err := b.SendMessage(ctx.EffectiveChat.Id, h.voiceAskMediaText(texts), &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeHTML,
	})
	return err
}

func (h *Handler) MainMenuCallbacks(b *gotgbot.Bot, ctx *ext.Context) error {
	_, _ = b.AnswerCallbackQuery(ctx.CallbackQuery.Id, nil)
	switch ctx.CallbackQuery.Data {
	case "mainmenu_show":
		return h.showMainMenu(b, ctx)
	case "mainmenu_help":
		return h.showHelp(b, ctx)
	case "mainmenu_new":
		return h.NewMeme(b, ctx)
	case "mainmenu_leaderboard":
		return h.LeaderboardShow(b, ctx)
	case "mainmenu_topmemes":
		return h.TopMemesShow(b, ctx)
	case "mainmenu_voice":
		return h.showVoiceHelp(b, ctx)
	case "mainmenu_profile":
		return h.Profile(b, ctx)
	}
	return nil
}

func (h *Handler) ensureUser(b *gotgbot.Bot, ctx *ext.Context) bool {
	u := ctx.EffectiveUser
	if u == nil {
		return false
	}
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	existing, err := h.users.GetUser(bgCtx, u.Id)
	if err != nil {
		return false
	}
	if existing == nil && cfg.NotifyNewUser {
		username := "N/A"
		if u.Username != "" {
			username = "@" + u.Username
		}
		msg := config.Format(texts.Admin.NotifyNewUser, map[string]string{
			"user_id":   strconv.FormatInt(u.Id, 10),
			"full_name": util.UserFullName(u),
			"username":  username,
		})
		for _, ownerID := range cfg.Owners {
			_, _ = b.SendMessage(ownerID, msg, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
		}
	}
	if err := h.users.RegisterUser(bgCtx, u.Id, util.UserFullName(u)); err != nil {
		return false
	}
	return true
}

func (h *Handler) banGuard(b *gotgbot.Bot, ctx *ext.Context) bool {
	u := ctx.EffectiveUser
	if u == nil {
		return true
	}
	texts := h.cfg.Texts()
	userDB, err := h.users.GetUser(context.Background(), u.Id)
	if err == nil && userDB != nil && userDB.Banned {
		if ctx.CallbackQuery != nil {
			_, _ = b.AnswerCallbackQuery(ctx.CallbackQuery.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text: texts.Errors.Banned,
			})
		} else if ctx.EffectiveChat != nil {
			_, _ = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.Banned, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
		}
		return true
	}
	return false
}

func (h *Handler) checkUser(b *gotgbot.Bot, ctx *ext.Context, checkForceJoin, checkBan, checkUserDB bool) bool {
	if checkUserDB {
		h.ensureUser(b, ctx)
	}
	if checkBan && h.banGuard(b, ctx) {
		return false
	}
	if checkForceJoin && ctx.EffectiveUser != nil {
		cfg := h.cfg.Config()
		if !util.IsAdmin(context.Background(), cfg, h.users, ctx.EffectiveUser.Id) {
			if !h.checkRequiredChats(b, ctx, true) {
				return false
			}
		}
	}
	return true
}

func (h *Handler) isUserJoined(b *gotgbot.Bot, chatID, userID int64) bool {
	member, err := b.GetChatMember(chatID, userID, nil)
	if err != nil {
		return false
	}
	switch member.GetStatus() {
	case "member", "administrator", "creator":
		return true
	default:
		return false
	}
}

func (h *Handler) checkRequiredChats(b *gotgbot.Bot, ctx *ext.Context, sendMessage bool) bool {
	if ctx.EffectiveUser == nil {
		return false
	}
	userID := ctx.EffectiveUser.Id
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	var notJoined []config.RequiredChat

	for _, item := range cfg.RequiredChats {
		botMember, err := b.GetChatMember(item.ChatID, b.Id, nil)
		if err != nil {
			h.reportMissingChat(b, cfg, texts.RequiredChat.BotNoAccess, item)
			continue
		}
		status := botMember.GetStatus()
		if status == "left" || status == "kicked" {
			h.reportMissingChat(b, cfg, texts.RequiredChat.BotNotJoined, item)
			continue
		}
		if !h.isUserJoined(b, item.ChatID, userID) {
			notJoined = append(notJoined, item)
		}
	}

	if len(notJoined) > 0 {
		if sendMessage {
			rows := make([][]gotgbot.InlineKeyboardButton, 0, len(notJoined)+1)
			for _, item := range notJoined {
				rows = append(rows, []gotgbot.InlineKeyboardButton{
					{Text: item.Title, Url: item.JoinLink},
				})
			}
			rows = append(rows, []gotgbot.InlineKeyboardButton{
				{Text: texts.RequiredChat.CheckJoinButton, CallbackData: "check_join_status", Style: "primary"},
			})
			markup := gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}

			if ctx.CallbackQuery != nil && ctx.CallbackQuery.Message != nil {
				_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
					Text:        texts.RequiredChat.Message,
					ChatId:      ctx.CallbackQuery.Message.GetChat().Id,
					MessageId:   ctx.CallbackQuery.Message.GetMessageId(),
					ReplyMarkup: markup,
				})
			} else if ctx.EffectiveMessage != nil {
				_, _ = ctx.EffectiveMessage.Reply(b, texts.RequiredChat.Message, &gotgbot.SendMessageOpts{
					ReplyMarkup: markup,
				})
			}
		}
		return false
	}
	return true
}

func (h *Handler) reportMissingChat(b *gotgbot.Bot, cfg config.Config, tmpl string, item config.RequiredChat) {
	h.missingMu.Lock()
	_, already := h.reportedMissingChats[item.ChatID]
	if !already {
		h.reportedMissingChats[item.ChatID] = struct{}{}
	}
	h.missingMu.Unlock()

	if already {
		return
	}
	msg := config.Format(tmpl, map[string]string{
		"chat_id": strconv.FormatInt(item.ChatID, 10),
		"title":   item.Title,
	})
	for _, ownerID := range cfg.Owners {
		_, _ = b.SendMessage(ownerID, msg, nil)
	}
}

func (h *Handler) CheckJoinStatusCallback(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	texts := h.cfg.Texts()
	if h.checkRequiredChats(b, ctx, false) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.RequiredChat.JoinVerified,
			ShowAlert: true,
		})
		return h.showMainMenu(b, ctx)
	}
	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text:      texts.RequiredChat.JoinNotVerified,
		ShowAlert: true,
	})
	return nil
}

func commandArgs(ctx *ext.Context) []string {
	args := ctx.Args()
	if len(args) <= 1 {
		return nil
	}
	return args[1:]
}

func (h *Handler) Profile(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	if ctx.EffectiveUser == nil {
		return nil
	}
	text, err := h.buildProfileText(ctx.EffectiveUser.Id)
	if err != nil {
		return err
	}
	var kb gotgbot.InlineKeyboardMarkup
	if ctx.CallbackQuery != nil {
		kb.InlineKeyboard = [][]gotgbot.InlineKeyboardButton{
			{{Text: h.cfg.Texts().BackToMain, CallbackData: "mainmenu_show", Style: "primary"}},
		}
	}
	return h.sendOrEditMenu(b, ctx, text, kb)
}

func (h *Handler) buildProfileText(userID int64) (string, error) {
	bgCtx := context.Background()
	u, err := h.users.GetUser(bgCtx, userID)
	if err != nil || u == nil {
		return "", err
	}
	st, err := h.status.GetUserStats(bgCtx, userID)
	if err != nil {
		return "", err
	}
	diff := max(time.Now().Unix()-u.CreatedAt, 0)
	texts := h.cfg.Texts()
	return config.Format(texts.Profile, map[string]string{
		"user_id":          strconv.FormatInt(userID, 10),
		"total_memes":      util.ToPersianDigits(strconv.Itoa(st.TotalMemes)),
		"unverified_memes": util.ToPersianDigits(strconv.Itoa(st.UnverifiedMemes)),
		"today_memes":      util.ToPersianDigits(strconv.Itoa(st.TodayMemes)),
		"total_usage":      util.ToPersianDigits(strconv.Itoa(st.TotalUsage)),
		"today_usage":      util.ToPersianDigits(strconv.Itoa(st.TodayUsage)),
		"created_at":       util.FmtTS(u.CreatedAt),
		"created_ago":      util.ToPersianDigits(util.HumanAgo(diff)),
	}), nil
}

func (h *Handler) leaderboardKeyboard(isCallback bool, activeTab string) gotgbot.InlineKeyboardMarkup {
	texts := h.cfg.Texts()
	var tabBtn gotgbot.InlineKeyboardButton
	if activeTab == "topmemes" {
		tabBtn = gotgbot.InlineKeyboardButton{
			Text:         texts.Meme.Leaderboard.TabPublishers,
			CallbackData: "mainmenu_leaderboard",
		}
	} else {
		tabBtn = gotgbot.InlineKeyboardButton{
			Text:         texts.Meme.Leaderboard.TabTopMemes,
			CallbackData: "mainmenu_topmemes",
		}
	}
	rows := [][]gotgbot.InlineKeyboardButton{{tabBtn}}
	if isCallback {
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: texts.BackToMain, CallbackData: "mainmenu_show", Style: "primary"},
		})
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (h *Handler) LeaderboardShow(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	texts := h.cfg.Texts()
	var ts *int64
	if ctx.Message != nil {
		args := commandArgs(ctx)
		if len(args) > 0 {
			v, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.InvalidCommand, &gotgbot.SendMessageOpts{
					ParseMode: gotgbot.ParseModeHTML,
				})
				return err
			}
			ts = &v
		}
	}

	text, err := h.buildLeaderboardText(ctx.EffectiveUser.Id, ts)
	if err != nil {
		return err
	}
	kb := h.leaderboardKeyboard(ctx.CallbackQuery != nil, "publishers")
	return h.sendOrEditMenu(b, ctx, text, kb)
}

func (h *Handler) TopMemesShow(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	text, top, err := h.buildTopMemesData()
	if err != nil {
		return err
	}
	kb := h.topMemesKeyboard(ctx.CallbackQuery != nil, top)
	return h.sendOrEditMenu(b, ctx, text, kb)
}

func (h *Handler) topMemesKeyboard(isCallback bool, top []models.MemeRank) gotgbot.InlineKeyboardMarkup {
	var rows [][]gotgbot.InlineKeyboardButton
	const perRow = 5
	for i := 0; i < len(top); i += perRow {
		end := min(i+perRow, len(top))
		row := make([]gotgbot.InlineKeyboardButton, 0, end-i)
		for _, m := range top[i:end] {
			row = append(row, gotgbot.InlineKeyboardButton{
				Text:         util.ToPersianDigits(strconv.Itoa(m.Rank)),
				CallbackData: "topmeme:" + m.UUID,
			})
		}
		rows = append(rows, row)
	}
	base := h.leaderboardKeyboard(isCallback, "topmemes")
	rows = append(rows, base.InlineKeyboard...)
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (h *Handler) TopMemeSendCallback(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	if q == nil {
		return nil
	}
	if !h.checkUser(b, ctx, true, true, true) {
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		return nil
	}
	uuid := strings.TrimPrefix(q.Data, "topmeme:")
	texts := h.cfg.Texts()
	m, err := h.memes.GetMemeFullDetails(context.Background(), uuid)
	if err != nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.DBError,
			ShowAlert: true,
		})
		return err
	}
	if m == nil || !m.IsVerified || m.IsBanned {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.MemeAdmin.Errors.MemeNotFound,
			ShowAlert: true,
		})
		return nil
	}
	_, _ = b.AnswerCallbackQuery(q.Id, nil)
	caption := fmt.Sprintf("🔥 <b>%s</b>", html.EscapeString(m.Title))
	_, err = h.sendMemeMedia(b, ctx.EffectiveChat.Id, m.Type, m.FileID, caption, gotgbot.InlineKeyboardMarkup{})
	return err
}

func rankMedal(rank int) string {
	switch rank {
	case 1:
		return "🥇"
	case 2:
		return "🥈"
	case 3:
		return "🥉"
	default:
		return ""
	}
}

func (h *Handler) buildTopMemesText() (string, error) {
	text, _, err := h.buildTopMemesData()
	return text, err
}

func (h *Handler) buildTopMemesData() (string, []models.MemeRank, error) {
	bgCtx := context.Background()
	texts := h.cfg.Texts()
	top, err := h.status.GetTopUsedMemes(bgCtx, 10)
	if err != nil {
		return "", nil, err
	}
	if len(top) == 0 {
		return texts.Meme.TopMemes.Empty, nil, nil
	}

	var sb strings.Builder
	sb.WriteString(texts.Meme.TopMemes.Header)
	for _, m := range top {
		typeIcon := "🎬"
		if m.Type == "voice" {
			typeIcon = "🎙"
		}
		sb.WriteString(fmt.Sprintf(
			"\u200f%s. %s %s - \u200f%s استفاده %s\n",
			util.ToPersianDigits(strconv.Itoa(m.Rank)),
			typeIcon,
			html.EscapeString(m.Title),
			util.ToPersianDigits(strconv.Itoa(m.UsageCount)),
			rankMedal(m.Rank),
		))
	}
	return sb.String(), top, nil
}

func (h *Handler) buildLeaderboardText(commandUserID int64, ts *int64) (string, error) {
	bgCtx := context.Background()
	texts := h.cfg.Texts()
	top, err := h.status.GetTopPublishers(bgCtx, 10, ts)
	if err != nil {
		return "", err
	}
	if len(top) == 0 {
		return texts.Meme.Leaderboard.Empty, nil
	}

	var sb strings.Builder
	sb.WriteString(config.Format(texts.Meme.Leaderboard.Header, map[string]string{
		"date": util.GetPersianDatetimeText(ts, "🗓 از "),
	}))

	inLeaderboard := false
	for _, p := range top {
		isMe := p.UserID == commandUserID
		if isMe {
			inLeaderboard = true
		}
		emoji := ""
		switch p.Rank {
		case 1:
			emoji = "🥇"
		case 2:
			emoji = "🥈"
		case 3:
			emoji = "🥉"
		}
		pointer := ""
		if isMe {
			pointer = "(شما)"
		}
		badge := strings.TrimSpace(emoji + " " + pointer)
		displayName := p.FullName
		if displayName == "" {
			displayName = strconv.FormatInt(p.UserID, 10)
		}
		sb.WriteString(fmt.Sprintf(
			"\u200f%s. <code>%s</code> - \u200f%s میم %s\n",
			util.ToPersianDigits(strconv.Itoa(p.Rank)),
			displayName,
			util.ToPersianDigits(strconv.Itoa(p.MemeCount)),
			badge,
		))
	}

	if !inLeaderboard {
		myRank, err := h.status.GetPublisherRank(bgCtx, commandUserID, ts)
		if err == nil && myRank != nil {
			displayName := strconv.FormatInt(myRank.UserID, 10)
			if u, uErr := h.users.GetUser(bgCtx, commandUserID); uErr == nil && u != nil && u.FullName != "" {
				displayName = u.FullName
			}
			sb.WriteString(fmt.Sprintf(
				"\n➖➖➖➖➖\n\u200f%s. <code>%s</code> - \u200f%s میم(شما)\n",
				util.ToPersianDigits(strconv.Itoa(myRank.Rank)),
				displayName,
				util.ToPersianDigits(strconv.Itoa(myRank.MemeCount)),
			))
		}
	}
	return sb.String(), nil
}

func isGroupOrChannel(chat *gotgbot.Chat) bool {
	if chat == nil {
		return false
	}
	return chat.Type == "group" || chat.Type == "supergroup" || chat.Type == "channel"
}
