package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/util"
)

func (h *Handler) adminPanelKeyboard(userID int64) gotgbot.InlineKeyboardMarkup {
	cfg := h.cfg.Config()
	pk := h.cfg.Texts().Admin.PanelKeyboard

	rows := [][]gotgbot.InlineKeyboardButton{
		{{Text: pk.PingBot, CallbackData: "admin_panel_ping", Style: "success"}},
	}
	if util.IsOwner(cfg, userID) {
		rows = append(rows,
			[]gotgbot.InlineKeyboardButton{{Text: pk.RemoveAllUnverified, CallbackData: "admin_panel_remove_unverified", Style: "danger"}},
			[]gotgbot.InlineKeyboardButton{{Text: pk.UnbanAll, CallbackData: "admin_panel_unban_all", Style: "danger"}},
			[]gotgbot.InlineKeyboardButton{{Text: pk.ReloadConfig, CallbackData: "reload_config", Style: "primary"}},
			[]gotgbot.InlineKeyboardButton{{Text: pk.ReloadTexts, CallbackData: "reload_texts", Style: "primary"}},
		)
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (h *Handler) adminPanelText() (string, error) {
	st, err := h.status.GetDashboardStats(context.Background())
	if err != nil {
		return "", err
	}
	texts := h.cfg.Texts()
	return config.Format(texts.Admin.PanelText, map[string]string{
		"jdatetime":             util.GetPersianDatetimeText(nil, ""),
		"today_user_count":      util.ToPersianDigits(strconv.Itoa(st.TodayUsers)),
		"today_usage_count":     util.ToPersianDigits(strconv.Itoa(st.TodayUsage)),
		"new_meme_count":        util.ToPersianDigits(strconv.Itoa(st.TodayMemes)),
		"total_user_count":      util.ToPersianDigits(strconv.Itoa(st.TotalUsers)),
		"total_usage_count":     util.ToPersianDigits(strconv.Itoa(st.TotalUsage)),
		"banned_user_count":     util.ToPersianDigits(strconv.Itoa(st.BannedUsers)),
		"total_meme_count":      util.ToPersianDigits(strconv.Itoa(st.TotalMemes)),
		"unverified_meme_count": util.ToPersianDigits(strconv.Itoa(st.UnverifiedMemes)),
	}), nil
}

func (h *Handler) AdminPanelShow(b *gotgbot.Bot, ctx *ext.Context) error {
	if isGroupOrChannel(ctx.EffectiveChat) {
		return nil
	}
	if !h.checkUser(b, ctx, false, true, true) {
		return nil
	}
	cfg := h.cfg.Config()
	if !util.IsAdmin(context.Background(), cfg, h.users, ctx.EffectiveUser.Id) {
		return nil
	}
	text, err := h.adminPanelText()
	if err != nil {
		return err
	}
	_, err = b.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
		ReplyMarkup: h.adminPanelKeyboard(ctx.EffectiveUser.Id),
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return err
}

func (h *Handler) AdminUserInfo(b *gotgbot.Bot, ctx *ext.Context) error {
	return h.showUserInfo(b, ctx, 0)
}

func (h *Handler) showUserInfo(b *gotgbot.Bot, ctx *ext.Context, overrideUserID int64) error {
	if !h.checkUser(b, ctx, false, true, true) {
		return nil
	}
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	if !util.IsAdmin(bgCtx, cfg, h.users, ctx.EffectiveUser.Id) {
		return nil
	}

	isEdit := ctx.CallbackQuery != nil
	var targetUserID int64
	args := commandArgs(ctx)

	if len(args) > 0 && overrideUserID == 0 {
		parsed, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.InvalidCommand, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
			return err
		}
		targetUserID = parsed
		u, err := h.users.GetUser(bgCtx, targetUserID)
		if err != nil || u == nil {
			_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.UserNotFound, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
			return err
		}
	} else if isEdit && overrideUserID != 0 {
		targetUserID = overrideUserID
		u, err := h.users.GetUser(bgCtx, targetUserID)
		if err != nil || u == nil {
			_, _ = b.AnswerCallbackQuery(ctx.CallbackQuery.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text: texts.Errors.UserNotFound,
			})
			return nil
		}
	} else {
		_, err := b.SendMessage(ctx.EffectiveChat.Id, "<b>"+texts.Errors.InvalidCommand+"</b>", &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	u, err := h.users.GetUser(bgCtx, targetUserID)
	if err != nil || u == nil {
		return err
	}
	text, err := h.generateUserInfoText(targetUserID)
	if err != nil {
		return err
	}

	banLabel := "🚫 بن"
	if u.Banned {
		banLabel = "✅ رفع بن"
	}
	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: banLabel, CallbackData: fmt.Sprintf("admin_panel_banuser:%d", targetUserID)}},
		},
	}

	var fullInfo any = "-"
	if chat, err := b.GetChat(targetUserID, nil); err == nil && chat != nil {
		_ = h.users.RegisterUser(bgCtx, targetUserID, util.ChatFullName(chat))
		fullInfo = chat
	}

	if isEdit && ctx.CallbackQuery.Message != nil {
		_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:        text,
			ChatId:      ctx.CallbackQuery.Message.GetChat().Id,
			MessageId:   ctx.CallbackQuery.Message.GetMessageId(),
			ReplyMarkup: kb,
			ParseMode:   gotgbot.ParseModeHTML,
		})
		return err
	}

	if _, err := b.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
		ReplyMarkup: kb,
		ParseMode:   gotgbot.ParseModeHTML,
	}); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(fullInfo, "", "    ")
	if err != nil {
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.FailedToFetchUser, nil)
		return nil
	}
	fileName := fmt.Sprintf("user_%d.json", targetUserID)
	if _, err := b.SendDocument(ctx.EffectiveChat.Id, gotgbot.InputFileByReader(fileName, bytes.NewReader(raw)), nil); err != nil {
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.FailedToFetchUser, nil)
	}
	return nil
}

func (h *Handler) generateUserInfoText(userID int64) (string, error) {
	bgCtx := context.Background()
	u, err := h.users.GetUser(bgCtx, userID)
	if err != nil || u == nil {
		return "", err
	}
	st, err := h.status.GetUserStats(bgCtx, userID)
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	diff := now - u.CreatedAt
	if diff < 0 {
		diff = 0
	}
	statusStr := "✅ عادی"
	if u.Banned {
		statusStr = "🚫 بن شده"
	}

	texts := h.cfg.Texts()
	return config.Format(texts.Admin.UserInfo, map[string]string{
		"user_id":           strconv.FormatInt(userID, 10),
		"total_memes":       util.ToPersianDigits(strconv.Itoa(st.TotalMemes)),
		"unverified_memes":  util.ToPersianDigits(strconv.Itoa(st.UnverifiedMemes)),
		"today_memes":       util.ToPersianDigits(strconv.Itoa(st.TodayMemes)),
		"total_usage":       util.ToPersianDigits(strconv.Itoa(st.TotalUsage)),
		"today_usage":       util.ToPersianDigits(strconv.Itoa(st.TodayUsage)),
		"created_at":        util.FmtTS(u.CreatedAt),
		"created_ago":       util.ToPersianDigits(util.HumanAgo(diff)),
		"status":            statusStr,
	}), nil
}

func (h *Handler) AdminAllUsers(b *gotgbot.Bot, ctx *ext.Context) error {
	return h.showAllUsersPage(b, ctx, 1)
}

func (h *Handler) showAllUsersPage(b *gotgbot.Bot, ctx *ext.Context, page int) error {
	cfg := h.cfg.Config()
	if ctx.EffectiveUser == nil || !util.IsOwner(cfg, ctx.EffectiveUser.Id) {
		return nil
	}
	bgCtx := context.Background()
	texts := h.cfg.Texts()
	const pageSize = 20

	total, err := h.users.GetUserCount(bgCtx)
	if err != nil {
		return err
	}
	if total == 0 {
		if ctx.CallbackQuery != nil && ctx.CallbackQuery.Message != nil {
			_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      texts.Errors.UserNotFound,
				ChatId:    ctx.CallbackQuery.Message.GetChat().Id,
				MessageId: ctx.CallbackQuery.Message.GetMessageId(),
			})
			return err
		}
		_, err := ctx.Message.Reply(b, texts.Errors.UserNotFound, nil)
		return err
	}

	maxPage := (total + pageSize - 1) / pageSize
	if maxPage < 1 {
		maxPage = 1
	}
	if page < 1 {
		page = 1
	}
	if page > maxPage {
		page = maxPage
	}
	offset := (page - 1) * pageSize

	users, err := h.users.GetUsersPage(bgCtx, pageSize, offset)
	if err != nil {
		return err
	}

	var sb strings.Builder
	sb.WriteString(config.Format(texts.Admin.UsersList.Header, map[string]string{
		"total":    util.ToPersianDigits(strconv.Itoa(total)),
		"page":     util.ToPersianDigits(strconv.Itoa(page)),
		"max_page": util.ToPersianDigits(strconv.Itoa(maxPage)),
	}))

	for i, u := range users {
		if i > 0 {
			sb.WriteByte('\n')
		}
		name := u.FullName
		if name == "" {
			name = "بدون نام"
		}
		sb.WriteString(fmt.Sprintf("\u200e🔹<code>%d</code> - %s", u.UserID, name))
	}

	msgText := sb.String()
	if runes := []rune(msgText); len(runes) > 4096 {
		msgText = string(runes[:4096])
	}

	var nav []gotgbot.InlineKeyboardButton
	if page > 1 {
		nav = append(nav, gotgbot.InlineKeyboardButton{
			Text:         "⬅️ قبلی",
			CallbackData: fmt.Sprintf("admin_panel_show_users:%d", page-1),
		})
	}
	if page < maxPage {
		nav = append(nav, gotgbot.InlineKeyboardButton{
			Text:         "➡️ بعدی",
			CallbackData: fmt.Sprintf("admin_panel_show_users:%d", page+1),
		})
	}

	if ctx.CallbackQuery != nil && ctx.CallbackQuery.Message != nil {
		opts := &gotgbot.EditMessageTextOpts{
			Text:      msgText,
			ChatId:    ctx.CallbackQuery.Message.GetChat().Id,
			MessageId: ctx.CallbackQuery.Message.GetMessageId(),
			ParseMode: gotgbot.ParseModeHTML,
		}
		if len(nav) > 0 {
			opts.ReplyMarkup = gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{nav}}
		}
		_, _, err := b.EditMessageText(opts)
		return err
	}

	opts := &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeHTML,
	}
	if len(nav) > 0 {
		opts.ReplyMarkup = gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{nav}}
	}
	_, err = ctx.Message.Reply(b, msgText, opts)
	return err
}

func (h *Handler) AdminBroadcast(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, false, true, true) {
		return nil
	}
	cfg := h.cfg.Config()
	if !util.IsOwner(cfg, ctx.EffectiveUser.Id) {
		return nil
	}
	texts := h.cfg.Texts()
	if ctx.Message == nil || ctx.Message.ReplyToMessage == nil {
		_, err := b.SendMessage(ctx.EffectiveChat.Id, texts.Admin.Broadcast.Message, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	bgCtx := context.Background()
	var chatIDs []int64
	args := commandArgs(ctx)
	if len(args) > 0 {
		targetID, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.InvalidCommand, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
			return err
		}
		u, err := h.users.GetUser(bgCtx, targetID)
		if err != nil || u == nil {
			_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.UserNotFound, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
			return err
		}
		chatIDs = []int64{targetID}
	} else {
		ids, err := h.users.GetAllUserIDs(bgCtx)
		if err != nil {
			return err
		}
		seen := make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				chatIDs = append(chatIDs, id)
			}
		}
	}

	replied := ctx.Message.ReplyToMessage
	var success, failed int
	for _, id := range chatIDs {
		if _, err := b.CopyMessage(id, replied.Chat.Id, replied.MessageId, nil); err == nil {
			success++
		} else {
			failed++
		}
	}

	_, err := b.SendMessage(ctx.EffectiveChat.Id, config.Format(texts.Admin.Broadcast.Result, map[string]string{
		"success": strconv.Itoa(success),
		"failed":  strconv.Itoa(failed),
	}), &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	return err
}

func (h *Handler) AdminPanelCallbacks(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	userID := ctx.EffectiveUser.Id
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	if !util.IsAdmin(bgCtx, cfg, h.users, userID) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.AccessDenied,
			ShowAlert: true,
		})
		return nil
	}

	data := q.Data
	switch {
	case strings.HasPrefix(data, "admin_panel_show_users:"):
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		page, err := strconv.Atoi(strings.TrimPrefix(data, "admin_panel_show_users:"))
		if err != nil {
			return nil
		}
		return h.showAllUsersPage(b, ctx, page)

	case strings.HasPrefix(data, "admin_panel_banuser:"):
		targetID, err := strconv.ParseInt(strings.TrimPrefix(data, "admin_panel_banuser:"), 10, 64)
		if err != nil {
			return nil
		}
		return h.banUserCallback(b, ctx, targetID)

	case data == "reload_config":
		if !util.IsOwner(cfg, userID) {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text:      texts.Errors.AccessDenied,
				ShowAlert: true,
			})
			return nil
		}
		if err := h.cfg.ReloadConfig(); err != nil {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: texts.Admin.ReloadConfig.Error})
		} else {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: texts.Admin.ReloadConfig.Success})
		}

	case data == "reload_texts":
		if !util.IsOwner(cfg, userID) {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text:      texts.Errors.AccessDenied,
				ShowAlert: true,
			})
			return nil
		}
		if err := h.cfg.ReloadTexts(); err != nil {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: texts.Admin.ReloadTexts.Error})
		} else {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: texts.Admin.ReloadTexts.Success})
		}

	case data == "admin_panel_remove_unverified":
		return h.removeUnverifiedCallback(b, ctx, userID)

	case data == "admin_panel_ping":
		return h.checkPingCallback(b, ctx, "149.154.166.110:443")

	case data == "admin_panel_unban_all":
		return h.unbanAllCallback(b, ctx, userID)

	case data == "admin_panel":
		if q.Message != nil {
			text, err := h.adminPanelText()
			if err != nil {
				return err
			}
			_, _, err = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:        text,
				ChatId:      q.Message.GetChat().Id,
				MessageId:   q.Message.GetMessageId(),
				ReplyMarkup: h.adminPanelKeyboard(userID),
				ParseMode:   gotgbot.ParseModeHTML,
			})
			return err
		}
	}
	return nil
}

func (h *Handler) banUserCallback(b *gotgbot.Bot, ctx *ext.Context, targetUserID int64) error {
	q := ctx.CallbackQuery
	adminID := ctx.EffectiveUser.Id
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	bgCtx := context.Background()

	if targetUserID == adminID {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "میخوای خودتو بن کنی 😔",
			ShowAlert: true,
		})
		return nil
	}
	if util.IsOwner(cfg, targetUserID) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.AccessDenied,
			ShowAlert: true,
		})
		return nil
	}
	u, err := h.users.GetUser(bgCtx, targetUserID)
	if err != nil || u == nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.UserNotFound,
			ShowAlert: true,
		})
		return nil
	}
	if err := h.users.SetBan(bgCtx, targetUserID, !u.Banned); err != nil {
		return err
	}
	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text:      texts.Admin.BanStateChanged,
		ShowAlert: true,
	})
	return h.showUserInfo(b, ctx, targetUserID)
}

func (h *Handler) checkPingCallback(b *gotgbot.Bot, ctx *ext.Context, addr string) error {
	q := ctx.CallbackQuery
	texts := h.cfg.Texts()

	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "FAILED!",
			ShowAlert: true,
		})
		return nil
	}
	_ = conn.Close()

	ms := float64(time.Since(start).Microseconds()) / 1000.0
	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text: config.Format(texts.Admin.PingResult, map[string]string{
			"ping": util.ToPersianDigits(fmt.Sprintf("%.2f", ms)),
		}),
		ShowAlert: true,
	})
	return nil
}

func (h *Handler) removeUnverifiedCallback(b *gotgbot.Bot, ctx *ext.Context, userID int64) error {
	q := ctx.CallbackQuery
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	bgCtx := context.Background()

	if !util.IsOwner(cfg, userID) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.AccessDenied,
			ShowAlert: true,
		})
		return nil
	}

	memes, err := h.memes.GetAllUnverified(bgCtx)
	if err != nil {
		return err
	}

	var removed, failed int
	for _, m := range memes {
		if m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		if ok, err := h.memes.DeleteMeme(bgCtx, m.UUID); err == nil && ok {
			removed++
		} else {
			failed++
		}
	}

	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text: config.Format(texts.Admin.RemoveAllUnverified, map[string]string{
			"removed": strconv.Itoa(removed),
			"failed":  strconv.Itoa(failed),
		}),
		ShowAlert: true,
	})

	if removed > 0 && q.Message != nil {
		if text, err := h.adminPanelText(); err == nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:        text,
				ChatId:      q.Message.GetChat().Id,
				MessageId:   q.Message.GetMessageId(),
				ReplyMarkup: h.adminPanelKeyboard(userID),
				ParseMode:   gotgbot.ParseModeHTML,
			})
		}
	}
	return nil
}

func (h *Handler) unbanAllCallback(b *gotgbot.Bot, ctx *ext.Context, userID int64) error {
	q := ctx.CallbackQuery
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()
	bgCtx := context.Background()

	if !util.IsOwner(cfg, userID) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.AccessDenied,
			ShowAlert: true,
		})
		return nil
	}

	unbanned, err := h.users.UnbanAllUsers(bgCtx)
	if err != nil {
		return err
	}
	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text: config.Format(texts.Admin.UnbanAll, map[string]string{
			"count": util.ToPersianDigits(strconv.FormatInt(unbanned, 10)),
		}),
		ShowAlert: true,
	})

	if unbanned > 0 && q.Message != nil {
		if text, err := h.adminPanelText(); err == nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:        text,
				ChatId:      q.Message.GetChat().Id,
				MessageId:   q.Message.GetMessageId(),
				ReplyMarkup: h.adminPanelKeyboard(userID),
				ParseMode:   gotgbot.ParseModeHTML,
			})
		}
	}
	return nil
}
