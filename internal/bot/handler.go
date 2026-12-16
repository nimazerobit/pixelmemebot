package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"

	"github.com/nimazerobit/pixelmemebot/internal/config"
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
	d.AddHandler(handlers.NewCommand("new", h.NewMeme))
	d.AddHandler(handlers.NewCommand("cancel", h.Cancel))

	d.AddHandler(handlers.NewCommand("user", h.AdminUserInfo))
	d.AddHandler(handlers.NewCommand("users", h.AdminAllUsers))
	d.AddHandler(handlers.NewCommand("adminpanel", h.AdminPanelShow))
	d.AddHandler(handlers.NewCommand("broadcast", h.AdminBroadcast))

	// Callbacks (specific prefixes before general ones)
	d.AddHandler(handlers.NewCallback(callbackquery.Prefix("mainmenu_"), h.MainMenuCallbacks))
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
					Text:         texts.MainMenu.Buttons.Help,
					CallbackData: "mainmenu_help",
					Style:        "primary",
				},
			},
		},
	}
}

func (h *Handler) showMainMenu(b *gotgbot.Bot, ctx *ext.Context) error {
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	text := config.Format(texts.MainMenu.Title, map[string]string{"version": cfg.Version})
	kb := h.mainMenuKeyboard()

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

func (h *Handler) showHelp(b *gotgbot.Bot, ctx *ext.Context) error {
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	text := config.Format(texts.Help, map[string]string{"version": cfg.Version})
	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: texts.BackToMain, CallbackData: "mainmenu_show"}},
		},
	}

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

func (h *Handler) MainMenuCallbacks(b *gotgbot.Bot, ctx *ext.Context) error {
	_, _ = b.AnswerCallbackQuery(ctx.CallbackQuery.Id, nil)
	switch ctx.CallbackQuery.Data {
	case "mainmenu_show":
		return h.showMainMenu(b, ctx)
	case "mainmenu_help":
		return h.showHelp(b, ctx)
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
				{Text: texts.RequiredChat.CheckJoinButton, CallbackData: "check_join_status"},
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

func (h *Handler) LeaderboardShow(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	texts := h.cfg.Texts()
	args := commandArgs(ctx)
	var ts *int64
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

	text, err := h.buildLeaderboardText(ctx.EffectiveUser.Id, ts)
	if err != nil {
		return err
	}
	_, err = b.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeHTML,
	})
	return err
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
