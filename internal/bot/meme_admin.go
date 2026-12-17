package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/models"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/util"
)

func (h *Handler) buildAdminInfoText(m *models.Meme) string {
	texts := h.cfg.Texts()
	title := m.Title
	if title == "" {
		title = "بدون عنوان"
	}
	tags := strings.Join(m.Tags, ", ")
	if tags == "" {
		tags = "بدون تگ"
	}
	mediaType := m.Type
	if mediaType == "" {
		mediaType = "unknown"
	}
	banStatus := "✅ فعال"
	if m.IsBanned {
		banStatus = "🚫 بن شده"
	}
	return config.Format(texts.Meme.MemeAdmin.Info, map[string]string{
		"uuid":         m.UUID,
		"title":        title,
		"tags":         tags,
		"file_id":      m.FileID,
		"type":         mediaType,
		"publisher_id": strconv.FormatInt(m.PublisherUserID, 10),
		"created_at":   util.FmtTS(m.CreatedAt),
		"ban_status":   banStatus,
	})
}

func (h *Handler) buildAdminActionKeyboard(m *models.Meme) gotgbot.InlineKeyboardMarkup {
	btns := h.cfg.Texts().Meme.MemeAdmin.Buttons
	banLabel := btns.Ban
	if m.IsBanned {
		banLabel = btns.Unban
	}
	verifyLabel := btns.Verify
	if m.IsVerified {
		verifyLabel = btns.AlreadyVerified
	}
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: btns.Remove, CallbackData: "ma:delete:" + m.UUID},
				{Text: banLabel, CallbackData: "ma:ban:" + m.UUID},
			},
			{
				{Text: btns.EditTitle, CallbackData: "ma:edit_title:" + m.UUID},
				{Text: btns.EditTags, CallbackData: "ma:edit_tags:" + m.UUID},
			},
			{
				{Text: verifyLabel, CallbackData: "ma:verify:" + m.UUID},
			},
			{
				{Text: btns.Refresh, CallbackData: "ma:refresh:" + m.UUID},
			},
		},
	}
}

func (h *Handler) refreshReviewMessage(b *gotgbot.Bot, m *models.Meme) {
	if m.ReviewChatID == nil || m.ReviewMessageID == nil {
		return
	}
	texts := h.cfg.Texts()
	chatInfo, err := b.GetChat(m.PublisherUserID, nil)
	if err != nil {
		return
	}
	publisherName := util.ChatFullName(chatInfo)
	caption := config.Format(texts.Meme.ContentManagerCaption, map[string]string{
		"title":     m.Title,
		"tags":      strings.Join(m.Tags, ", "),
		"publisher": fmt.Sprintf("%s (%d)", publisherName, m.PublisherUserID),
	})
	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: texts.Meme.Button.ApproveAdmin, CallbackData: "admin_vote:approve:" + m.UUID, Style: "success"},
				{Text: texts.Meme.Button.RejectAdmin, CallbackData: "admin_vote:reject:" + m.UUID, Style: "danger"},
			},
		},
	}
	_, _, _ = b.EditMessageCaption(&gotgbot.EditMessageCaptionOpts{
		ChatId:      *m.ReviewChatID,
		MessageId:   *m.ReviewMessageID,
		Caption:     caption,
		ReplyMarkup: kb,
		ParseMode:   gotgbot.ParseModeHTML,
	})
}

func (h *Handler) getMeme(b *gotgbot.Bot, ctx *ext.Context, uuid string) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	if !util.IsContentManager(bgCtx, cfg, h.users, ctx.EffectiveUser.Id) {
		return nil
	}

	msg := ctx.EffectiveMessage
	if uuid == "" {
		if msg == nil || msg.ReplyToMessage == nil {
			if msg != nil {
				_, _ = msg.Reply(b, texts.Errors.ReplyOnly, nil)
			}
			return nil
		}
		replied := msg.ReplyToMessage
		var fileID string
		if replied.Video != nil {
			fileID = replied.Video.FileId
		} else if replied.Voice != nil {
			fileID = replied.Voice.FileId
		}
		if fileID == "" {
			_, _ = msg.Reply(b, texts.Meme.MemeAdmin.Errors.FileID, nil)
			return nil
		}
		m, err := h.memes.GetMemeByFileID(bgCtx, fileID)
		if err != nil || m == nil {
			_, _ = msg.Reply(b, texts.Meme.MemeAdmin.Errors.MemeNotFound, nil)
			return nil
		}
		uuid = m.UUID
	}

	m, err := h.memes.GetMemeFullDetails(bgCtx, uuid)
	if err != nil || m == nil {
		if msg != nil {
			_, _ = msg.Reply(b, texts.Meme.MemeAdmin.Errors.MemeNotFound, nil)
		}
		return nil
	}

	kb := h.buildAdminActionKeyboard(m)
	infoText := h.buildAdminInfoText(m)

	if ctx.CallbackQuery != nil {
		if ctx.CallbackQuery.InlineMessageId != "" {
			_, _, err := b.EditMessageCaption(&gotgbot.EditMessageCaptionOpts{
				InlineMessageId: ctx.CallbackQuery.InlineMessageId,
				Caption:         infoText,
				ParseMode:       gotgbot.ParseModeHTML,
				ReplyMarkup:     kb,
			})
			return err
		}
		if ctx.CallbackQuery.Message != nil {
			chatID := ctx.CallbackQuery.Message.GetChat().Id
			messageID := ctx.CallbackQuery.Message.GetMessageId()
			if cbMsg, ok := ctx.CallbackQuery.Message.(*gotgbot.Message); ok && cbMsg.Text == "" {
				_, _, err := b.EditMessageCaption(&gotgbot.EditMessageCaptionOpts{
					ChatId:      chatID,
					MessageId:   messageID,
					Caption:     infoText,
					ParseMode:   gotgbot.ParseModeHTML,
					ReplyMarkup: kb,
				})
				return err
			}
			_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:        infoText,
				ChatId:      chatID,
				MessageId:   messageID,
				ParseMode:   gotgbot.ParseModeHTML,
				ReplyMarkup: kb,
			})
			return err
		}
	}
	if msg != nil {
		_, err := msg.Reply(b, infoText, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: kb,
		})
		return err
	}
	return nil
}

func (h *Handler) MemeAdminCallbacks(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, false, true, true) {
		return nil
	}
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

	parts := strings.SplitN(q.Data, ":", 3)
	if len(parts) < 3 {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.NotFound,
			ShowAlert: true,
		})
		return nil
	}
	action, uuid := parts[1], parts[2]

	m, err := h.memes.GetMemeFullDetails(bgCtx, uuid)
	if err != nil || m == nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.NotFound,
			ShowAlert: true,
		})
		return nil
	}

	switch action {
	case "delete":
		if m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		deleted, err := h.memes.DeleteMeme(bgCtx, uuid)
		if err == nil && deleted {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text:      texts.Meme.MemeAdmin.Alert.RemoveSuccess,
				ShowAlert: true,
			})
		} else {
			_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
				Text:      texts.Meme.MemeAdmin.Alert.RemoveFailed,
				ShowAlert: true,
			})
		}
		if q.Message != nil {
			_, _ = b.DeleteMessage(q.Message.GetChat().Id, q.Message.GetMessageId(), nil)
		}

	case "ban":
		_ = h.memes.SetBan(bgCtx, uuid, !m.IsBanned)
		if !m.IsBanned && m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.MemeAdmin.Alert.BanSuccess,
			ShowAlert: true,
		})
		_ = h.getMeme(b, ctx, uuid)

	case "verify":
		_ = h.memes.VerifyMeme(bgCtx, uuid, true)
		alertText := texts.Meme.MemeAdmin.Alert.VerifySuccess
		if m.IsVerified {
			alertText = texts.Meme.MemeAdmin.Alert.AlreadyVerified
		}
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      alertText,
			ShowAlert: true,
		})
		_ = h.getMeme(b, ctx, uuid)

	case "edit_title":
		targetChatID := userID
		var replyMsgID int64
		if q.Message != nil {
			targetChatID = q.Message.GetChat().Id
			replyMsgID = q.Message.GetMessageId()
		}
		h.sessions.SetPendingAdminEdit(userID, &session.AdminEditPending{
			UUID:     uuid,
			Mode:     "title",
			SenderID: userID,
		})
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		var opts *gotgbot.SendMessageOpts
		if replyMsgID != 0 {
			opts = &gotgbot.SendMessageOpts{
				ReplyParameters: &gotgbot.ReplyParameters{MessageId: replyMsgID},
			}
		}
		_, _ = b.SendMessage(targetChatID, texts.Meme.AskTitle, opts)

	case "edit_tags":
		targetChatID := userID
		var replyMsgID int64
		if q.Message != nil {
			targetChatID = q.Message.GetChat().Id
			replyMsgID = q.Message.GetMessageId()
		}
		h.sessions.SetPendingAdminEdit(userID, &session.AdminEditPending{
			UUID:     uuid,
			Mode:     "tags",
			SenderID: userID,
		})
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		var opts *gotgbot.SendMessageOpts
		if replyMsgID != 0 {
			opts = &gotgbot.SendMessageOpts{
				ReplyParameters: &gotgbot.ReplyParameters{MessageId: replyMsgID},
			}
		}
		_, _ = b.SendMessage(targetChatID, texts.Meme.AskTags, opts)

	case "refresh":
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		_ = h.getMeme(b, ctx, uuid)
	}
	return nil
}

func (h *Handler) handleAdminEditInput(b *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser == nil || ctx.Message == nil || ctx.Message.Text == "" {
		return nil
	}
	userID := ctx.EffectiveUser.Id
	pending := h.sessions.GetPendingAdminEdit(userID)
	if pending == nil || userID != pending.SenderID {
		return nil
	}
	defer h.sessions.ClearPendingAdminEdit(userID)

	bgCtx := context.Background()
	texts := h.cfg.Texts()
	limits := h.cfg.Limits()
	msg := ctx.Message

	switch pending.Mode {
	case "title":
		title := strings.TrimSpace(msg.Text)
		titleLen := len([]rune(title))
		if titleLen < limits.MinTitleLen || titleLen > limits.MaxTitleLen {
			_, err := msg.Reply(b, texts.Meme.Errors.ErrorTitleLength, nil)
			return err
		}
		m, err := h.memes.GetMemeFullDetails(bgCtx, pending.UUID)
		if err != nil || m == nil {
			_, err := msg.Reply(b, texts.Errors.NotFound, nil)
			return err
		}
		if err := h.memes.UpdateTitle(bgCtx, pending.UUID, title); err != nil {
			return err
		}
		m.Title = title
		h.refreshReviewMessage(b, m)
		_, err = msg.Reply(b, config.Format(texts.Meme.MemeAdmin.EditTitle.Success, map[string]string{
			"new_title": title,
		}), &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
		return err

	case "tags":
		tags := parseTags(msg.Text)
		if len(tags) < limits.MinTagCount || len(tags) > limits.MaxTagCount {
			_, err := msg.Reply(b, texts.Meme.Errors.ErrorInvalidTagCount, nil)
			return err
		}
		for _, t := range tags {
			if len([]rune(t)) > limits.MaxTagLen {
				_, err := msg.Reply(b, config.Format(texts.Meme.Errors.ErrorTagTooLong, map[string]string{
					"tag": t,
				}), nil)
				return err
			}
		}
		m, err := h.memes.GetMemeFullDetails(bgCtx, pending.UUID)
		if err != nil || m == nil {
			_, err := msg.Reply(b, texts.Errors.NotFound, nil)
			return err
		}
		if err := h.memes.UpdateTags(bgCtx, pending.UUID, tags); err != nil {
			return err
		}
		m.Tags = tags
		h.refreshReviewMessage(b, m)
		_, err = msg.Reply(b, config.Format(texts.Meme.MemeAdmin.EditTags.Success, map[string]string{
			"new_tags": strings.Join(tags, ", "),
		}), &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
		return err
	}
	return nil
}

func parseTags(raw string) []string {
	lines := strings.Split(raw, "\n")
	seen := make(map[string]struct{}, len(lines))
	var tags []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		tags = append(tags, t)
	}
	return tags
}
