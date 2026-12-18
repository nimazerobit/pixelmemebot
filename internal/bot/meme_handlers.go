package bot

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/google/uuid"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/util"
)

func (h *Handler) InlineMemeSearch(b *gotgbot.Bot, ctx *ext.Context) error {
	iq := ctx.InlineQuery
	if iq == nil {
		return nil
	}
	rawQuery := strings.TrimSpace(iq.Query)
	userID := iq.From.Id

	isAdminMode := strings.HasPrefix(rawQuery, "admin:")
	if isAdminMode {
		rawQuery = strings.TrimSpace(strings.TrimPrefix(rawQuery, "admin:"))
	}

	mediaTypeFilter := ""
	switch {
	case strings.HasPrefix(rawQuery, "v:"):
		mediaTypeFilter = "video"
		rawQuery = strings.TrimSpace(strings.TrimPrefix(rawQuery, "v:"))
	case strings.HasPrefix(rawQuery, "video:"):
		mediaTypeFilter = "video"
		rawQuery = strings.TrimSpace(strings.TrimPrefix(rawQuery, "video:"))
	case strings.HasPrefix(rawQuery, "s:"):
		mediaTypeFilter = "voice"
		rawQuery = strings.TrimSpace(strings.TrimPrefix(rawQuery, "s:"))
	case strings.HasPrefix(rawQuery, "voice:"):
		mediaTypeFilter = "voice"
		rawQuery = strings.TrimSpace(strings.TrimPrefix(rawQuery, "voice:"))
	}

	var searchQuery, caption string
	if idx := strings.Index(rawQuery, "@"); idx >= 0 {
		searchQuery = strings.TrimSpace(rawQuery[:idx])
		caption = strings.TrimSpace(rawQuery[idx+1:])
	} else {
		searchQuery = rawQuery
	}

	if runes := []rune(caption); len(runes) > 1024 {
		caption = string(runes[:1024])
	}

	offset := 0
	if iq.Offset != "" {
		if parsed, err := strconv.Atoi(iq.Offset); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	if !util.HasActivePrivateChat(b, userID) {
		cacheTime := int64(5)
		_, err := b.AnswerInlineQuery(iq.Id, []gotgbot.InlineQueryResult{}, &gotgbot.AnswerInlineQueryOpts{
			CacheTime:  &cacheTime,
			IsPersonal: true,
			Button: &gotgbot.InlineQueryResultsButton{
				Text:           "🤖 برای استفاده از ربات کلیک کنید",
				StartParameter: "inline",
			},
		})
		return err
	}

	bgCtx := context.Background()
	cfg := h.cfg.Config()
	pageSize := h.cfg.Limits().InlinePageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	isAdminUser := util.IsAdmin(bgCtx, cfg, h.users, userID)

	if u, uErr := h.users.GetUser(bgCtx, userID); uErr == nil && u != nil && u.Banned {
		cacheTime := int64(5)
		_, err := b.AnswerInlineQuery(iq.Id, []gotgbot.InlineQueryResult{}, &gotgbot.AnswerInlineQueryOpts{
			CacheTime:  &cacheTime,
			IsPersonal: true,
		})
		return err
	}

	if !isAdminUser {
		limits := h.cfg.Limits()
		window := time.Duration(limits.FloodWindowSeconds) * time.Second
		if window <= 0 {
			window = 15 * time.Second
		}
		maxQueries := limits.FloodMaxQueries
		if maxQueries <= 0 {
			maxQueries = 25
		}
		if flooded, shouldAlert, count := h.flood.Record(userID, time.Now(), window, maxQueries, 5*time.Minute); flooded {
			if shouldAlert {
				h.sendFloodAlert(b, iq.From, count, int(window.Seconds()))
			}
			cacheTime := int64(5)
			_, err := b.AnswerInlineQuery(iq.Id, []gotgbot.InlineQueryResult{}, &gotgbot.AnswerInlineQueryOpts{
				CacheTime:  &cacheTime,
				IsPersonal: true,
			})
			return err
		}

		dailyLimit := dailyLimitForUser(limits, iq.From.IsPremium)
		if dailyLimit > 0 {
			if todayUsage, uErr := h.status.GetUserTodayUsage(bgCtx, userID); uErr == nil && todayUsage >= dailyLimit {
				cacheTime := int64(5)
				_, err := b.AnswerInlineQuery(iq.Id, []gotgbot.InlineQueryResult{}, &gotgbot.AnswerInlineQueryOpts{
					CacheTime:  &cacheTime,
					IsPersonal: true,
					Button: &gotgbot.InlineQueryResultsButton{
						Text:           h.dailyLimitButtonText(dailyLimit, time.Now()),
						StartParameter: "limit",
					},
				})
				return err
			}
		}
	}

	memes, err := h.memes.SearchMemesForInline(bgCtx, userID, searchQuery, mediaTypeFilter, pageSize+1, offset)
	if err != nil {
		return err
	}

	if len(memes) == 0 {
		cacheTime := int64(1)
		_, err := b.AnswerInlineQuery(iq.Id, []gotgbot.InlineQueryResult{}, &gotgbot.AnswerInlineQueryOpts{
			CacheTime:  &cacheTime,
			IsPersonal: true,
			NextOffset: "",
			Button: &gotgbot.InlineQueryResultsButton{
				Text:           "نتیجه ای پیدا نشد",
				StartParameter: "inline",
			},
		})
		return err
	}

	nextOffset := ""
	if len(memes) > pageSize {
		nextOffset = strconv.Itoa(offset + pageSize)
		memes = memes[:pageSize]
	}

	results := make([]gotgbot.InlineQueryResult, 0, len(memes))
	for _, m := range memes {
		description := m.Tags
		if caption != "" {
			description = caption
		}
		inlineCaption := caption
		var replyMarkup *gotgbot.InlineKeyboardMarkup

		if isAdminMode && isAdminUser {
			if full, err := h.memes.GetMemeFullDetails(bgCtx, m.UUID); err == nil && full != nil {
				infoText := h.buildAdminInfoText(full)
				if inlineCaption != "" {
					inlineCaption = inlineCaption + "\n\n" + infoText
				} else {
					inlineCaption = infoText
				}
				kb := h.buildAdminActionKeyboard(full)
				replyMarkup = &kb
			}
		}

		switch m.Type {
		case "video":
			results = append(results, gotgbot.InlineQueryResultCachedVideo{
				Id:          m.UUID,
				VideoFileId: m.FileID,
				Title:       m.Title,
				Description: description,
				Caption:     inlineCaption,
				ReplyMarkup: replyMarkup,
				ParseMode:   gotgbot.ParseModeHTML,
			})
		case "voice":
			results = append(results, gotgbot.InlineQueryResultCachedVoice{
				Id:          m.UUID,
				VoiceFileId: m.FileID,
				Title:       m.Title,
				Caption:     inlineCaption,
				ReplyMarkup: replyMarkup,
				ParseMode:   gotgbot.ParseModeHTML,
			})
		}
	}

	cacheTime := int64(0)
	_, err = b.AnswerInlineQuery(iq.Id, results, &gotgbot.AnswerInlineQueryOpts{
		CacheTime:  &cacheTime,
		IsPersonal: true,
		NextOffset: nextOffset,
	})
	return err
}

func (h *Handler) OnMemeChosen(b *gotgbot.Bot, ctx *ext.Context) error {
	res := ctx.ChosenInlineResult
	if res == nil {
		return nil
	}
	return h.memes.RecordUsage(context.Background(), res.ResultId, res.From.Id, res.Query)
}

func (h *Handler) NewMeme(b *gotgbot.Bot, ctx *ext.Context) error {
	texts := h.cfg.Texts()
	if isGroupOrChannel(ctx.EffectiveChat) {
		_, err := b.SendMessage(ctx.EffectiveChat.Id, texts.Errors.PrivateMessageOnly, nil)
		return err
	}
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	if ctx.Message != nil && ctx.Message.ReplyToMessage != nil {
		return h.processNewMemeMedia(b, ctx, ctx.Message, ctx.Message.ReplyToMessage, true)
	}
	h.sessions.StartNewMeme(ctx.EffectiveUser.Id)
	_, _ = b.SendMessage(ctx.EffectiveChat.Id, texts.CancelNote, nil)
	_, err := b.SendMessage(ctx.EffectiveChat.Id, texts.Meme.AskMedia, nil)
	return err
}

func (h *Handler) RandomMeme(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	texts := h.cfg.Texts()
	m, err := h.memes.GetRandomMeme(context.Background())
	if err != nil {
		return err
	}
	if m == nil {
		_, err = b.SendMessage(ctx.EffectiveChat.Id, texts.Meme.RandomEmpty, nil)
		return err
	}
	caption := fmt.Sprintf("🎲 <b>%s</b>", html.EscapeString(m.Title))
	_, err = h.sendMemeMedia(b, ctx.EffectiveChat.Id, m.Type, m.FileID, caption, gotgbot.InlineKeyboardMarkup{})
	return err
}

func (h *Handler) HandleMessage(b *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser == nil || ctx.Message == nil {
		return nil
	}
	userID := ctx.EffectiveUser.Id
	step := h.sessions.GetStep(userID)

	switch step {
	case session.StepMedia:
		return h.handleNewMemeMedia(b, ctx)
	case session.StepTitle:
		return h.handleNewMemeTitle(b, ctx)
	case session.StepTags:
		return h.handleNewMemeTags(b, ctx)
	case session.StepVoiceMedia:
		return h.handleVoiceMediaInput(b, ctx)
	default:
		return h.handleAdminEditInput(b, ctx)
	}
}

func (h *Handler) handleNewMemeMedia(b *gotgbot.Bot, ctx *ext.Context) error {
	return h.processNewMemeMedia(b, ctx, ctx.Message, ctx.Message, false)
}

func (h *Handler) processNewMemeMedia(b *gotgbot.Bot, ctx *ext.Context, replyTarget, mediaMsg *gotgbot.Message, sendCancelNote bool) error {
	texts := h.cfg.Texts()
	cfg := h.cfg.Config()
	bgCtx := context.Background()
	userID := ctx.EffectiveUser.Id

	var fileID, mediaType string
	switch {
	case mediaMsg.Video != nil:
		fileID = mediaMsg.Video.FileId
		mediaType = "video"
	case mediaMsg.Voice != nil:
		fileID = mediaMsg.Voice.FileId
		mediaType = "voice"
	case mediaMsg.Audio != nil:
		h.sessions.Clear(userID)
		_, err := replyTarget.Reply(b, texts.Meme.Errors.ConvertToVoice, nil)
		return err
	default:
		h.sessions.Clear(userID)
		_, err := replyTarget.Reply(b, texts.Meme.Errors.ErrorInvalidMedia, nil)
		return err
	}

	if !util.IsContentManager(bgCtx, cfg, h.users, userID) {
		exists, err := h.memes.MemeFileExists(bgCtx, fileID)
		if err == nil && exists {
			h.sessions.Clear(userID)
			_, err := replyTarget.Reply(b, texts.Meme.Errors.ErrorDuplicateMedia, nil)
			return err
		}
	}

	if sendCancelNote {
		h.sessions.StartNewMeme(userID)
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, texts.CancelNote, nil)
	}
	h.sessions.SetMedia(userID, fileID, mediaType)
	_, err := b.SendMessage(ctx.EffectiveChat.Id, texts.Meme.AskTitle, nil)
	return err
}

func (h *Handler) handleNewMemeTitle(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.Message
	texts := h.cfg.Texts()
	limits := h.cfg.Limits()
	if msg.Text == "" {
		return nil
	}
	title := strings.TrimSpace(msg.Text)
	titleLen := len([]rune(title))
	if titleLen < limits.MinTitleLen || titleLen > limits.MaxTitleLen {
		_, err := msg.Reply(b, texts.Meme.Errors.ErrorTitleLength, nil)
		return err
	}

	h.sessions.SetTitle(ctx.EffectiveUser.Id, title)
	_, err := b.SendMessage(ctx.EffectiveChat.Id, texts.Meme.AskTags, nil)
	return err
}

func (h *Handler) handleNewMemeTags(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.Message
	texts := h.cfg.Texts()
	limits := h.cfg.Limits()
	if msg.Text == "" {
		return nil
	}
	tags := parseTags(msg.Text)
	if len(tags) < limits.MinTagCount || len(tags) > limits.MaxTagCount {
		_, err := msg.Reply(b, texts.Meme.Errors.ErrorInvalidTagCount, nil)
		return err
	}
	for _, tag := range tags {
		if len([]rune(tag)) > limits.MaxTagLen {
			_, err := msg.Reply(b, config.Format(texts.Meme.Errors.ErrorTagTooLong, map[string]string{
				"tag": tag,
			}), nil)
			return err
		}
	}

	draft := h.sessions.SetTagsAndFinish(ctx.EffectiveUser.Id, uuid.NewString(), tags)
	markup := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: "✅ تایید", CallbackData: "meme_confirm", Style: "success"},
				{Text: "❌ لغو", CallbackData: "meme_cancel", Style: "danger"},
			},
		},
	}

	text := config.Format(texts.Meme.AskConfirm, map[string]string{
		"title": draft.Title,
		"tags":  strings.Join(tags, ", "),
		"type":  draft.MediaType,
	})
	_, err := b.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
		ReplyMarkup: markup,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return err
}

func (h *Handler) MemeConfirm(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	_, _ = b.AnswerCallbackQuery(q.Id, nil)
	texts := h.cfg.Texts()
	cfg := h.cfg.Config()
	bgCtx := context.Background()
	userID := q.From.Id

	if q.Data == "meme_cancel" {
		h.sessions.Clear(userID)
		if q.Message != nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      texts.Meme.MemeCanceled,
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
			})
		}
		return nil
	}

	draft := h.sessions.GetDraft(userID)
	if draft == nil {
		return nil
	}

	if util.IsAdmin(bgCtx, cfg, h.users, userID) {
		if err := h.memes.AddMeme(bgCtx, draft.UUID, draft.Title, draft.FileID, draft.MediaType, userID, draft.Tags); err != nil {
			return err
		}
		if err := h.memes.VerifyMeme(bgCtx, draft.UUID, true); err != nil {
			return err
		}
		if q.Message != nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      texts.Meme.MemeAddedToBot,
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
			})
		}
		h.sessions.Clear(userID)
		return nil
	}

	if util.IsContentManager(bgCtx, cfg, h.users, userID) {
		return h.sendToVoteChannel(b, ctx, draft)
	}
	return h.sendToAdminVoteGroup(b, ctx, draft)
}

func (h *Handler) AdminMemeDecision(b *gotgbot.Bot, ctx *ext.Context) error {
	q := ctx.CallbackQuery
	userID := q.From.Id
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	if !util.IsContentManager(bgCtx, cfg, h.users, userID) {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.AccessDenied,
			ShowAlert: true,
		})
		return nil
	}

	parts := strings.SplitN(q.Data, ":", 3)
	if len(parts) < 3 {
		return nil
	}
	action, memeUUID := parts[1], parts[2]

	m, err := h.memes.GetMemeFullDetails(bgCtx, memeUUID)
	if err != nil || m == nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.NotFound,
			ShowAlert: true,
		})
		return nil
	}

	switch action {
	case "reject":
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		_, _ = h.memes.DeleteMeme(bgCtx, memeUUID)
		if q.Message != nil {
			_, _, _ = b.EditMessageCaption(&gotgbot.EditMessageCaptionOpts{
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
				Caption: config.Format(texts.Meme.ContentManagerRejected, map[string]string{
					"meme_title": m.Title,
					"admin_name": util.UserFullName(&q.From),
				}),
				ParseMode: gotgbot.ParseModeHTML,
			})
		}
		_, _ = b.SendMessage(m.PublisherUserID, texts.Meme.MemeVoteRejected, nil)

	case "approve":
		_, _ = b.AnswerCallbackQuery(q.Id, nil)
		draft := &session.MemeDraft{
			UUID:            memeUUID,
			Title:           m.Title,
			FileID:          m.FileID,
			MediaType:       m.Type,
			PublisherUserID: m.PublisherUserID,
			Tags:            m.Tags,
		}
		if err := h.sendToVoteChannel(b, ctx, draft); err != nil {
			return err
		}
		if q.Message != nil {
			_, _, _ = b.EditMessageCaption(&gotgbot.EditMessageCaptionOpts{
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
				Caption: config.Format(texts.Meme.ContentManagerApproved, map[string]string{
					"meme_title": m.Title,
					"admin_name": util.UserFullName(&q.From),
				}),
				ParseMode: gotgbot.ParseModeHTML,
			})
		}
	}
	return nil
}

func (h *Handler) MemeVote(b *gotgbot.Bot, ctx *ext.Context) error {
	if !h.checkUser(b, ctx, true, true, true) {
		return nil
	}
	q := ctx.CallbackQuery
	texts := h.cfg.Texts()
	cfg := h.cfg.Config()
	bgCtx := context.Background()

	parts := strings.SplitN(q.Data, ":", 3)
	if len(parts) < 3 {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.Alert.Vote.Failed,
			ShowAlert: true,
		})
		return nil
	}
	memeUUID := parts[1]
	vote, err := strconv.Atoi(parts[2])
	if err != nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.Alert.Vote.Failed,
			ShowAlert: true,
		})
		return nil
	}

	userID := q.From.Id
	_, prevVote, err := h.memes.GetVoteInfo(bgCtx, memeUUID, userID)
	if err != nil {
		return err
	}
	m, err := h.memes.GetMemeFullDetails(bgCtx, memeUUID)
	if err != nil || m == nil {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Errors.NotFound,
			ShowAlert: true,
		})
		return nil
	}

	if prevVote != nil && *prevVote == vote {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.Alert.Vote.Already,
			ShowAlert: true,
		})
		return nil
	}
	if m.PublisherUserID == userID {
		_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
			Text:      texts.Meme.Alert.Vote.Self,
			ShowAlert: true,
		})
		return nil
	}

	if err := h.memes.VoteForMeme(bgCtx, memeUUID, userID, vote); err != nil {
		return err
	}
	_, _ = b.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{
		Text:      texts.Meme.Alert.Vote.Saved,
		ShowAlert: true,
	})

	stats, _, err := h.memes.GetVoteInfo(bgCtx, memeUUID, userID)
	if err != nil {
		return err
	}

	if util.IsAdmin(bgCtx, cfg, h.users, userID) {
		var notifyText string
		if vote == 1 {
			_ = h.memes.VerifyMeme(bgCtx, memeUUID, true)
			notifyText = texts.Meme.MemeVoteApproved
		} else {
			_ = h.memes.SetBan(bgCtx, memeUUID, true)
			notifyText = texts.Meme.MemeVoteRejected
		}
		if m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		if m.PublisherUserID != 0 {
			_, _ = b.SendMessage(m.PublisherUserID, notifyText, nil)
		}
		return nil
	}

	if stats.Likes >= cfg.MemeApproveUpvotes {
		_ = h.memes.VerifyMeme(bgCtx, memeUUID, true)
		if m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		if m.PublisherUserID != 0 {
			_, _ = b.SendMessage(m.PublisherUserID, texts.Meme.MemeVoteApproved, nil)
		}
		return nil
	}

	if stats.Dislikes >= stats.Likes+cfg.MemeRejectGap {
		if m.ReviewChatID != nil && m.ReviewMessageID != nil {
			_, _ = b.DeleteMessage(*m.ReviewChatID, *m.ReviewMessageID, nil)
		}
		if m.PublisherUserID != 0 {
			_, _ = b.SendMessage(m.PublisherUserID, texts.Meme.MemeVoteRejected, nil)
		}
		_, _ = h.memes.DeleteMeme(bgCtx, memeUUID)
		return nil
	}

	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         config.Format(texts.Meme.Button.Upvote, map[string]string{"count": strconv.Itoa(stats.Likes)}),
					CallbackData: fmt.Sprintf("meme_vote:%s:1", memeUUID),
					Style:        "success",
				},
				{
					Text:         config.Format(texts.Meme.Button.Downvote, map[string]string{"count": strconv.Itoa(stats.Dislikes)}),
					CallbackData: fmt.Sprintf("meme_vote:%s:-1", memeUUID),
					Style:        "danger",
				},
			},
		},
	}
	if q.Message != nil {
		_, _, _ = b.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
			ChatId:      q.Message.GetChat().Id,
			MessageId:   q.Message.GetMessageId(),
			ReplyMarkup: kb,
		})
	}
	return nil
}

func (h *Handler) sendToVoteChannel(b *gotgbot.Bot, ctx *ext.Context, draft *session.MemeDraft) error {
	q := ctx.CallbackQuery
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	voteKB := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         config.Format(texts.Meme.Button.Upvote, map[string]string{"count": "بدون رای"}),
					CallbackData: fmt.Sprintf("meme_vote:%s:1", draft.UUID),
					Style:        "success",
				},
				{
					Text:         config.Format(texts.Meme.Button.Downvote, map[string]string{"count": "بدون رای"}),
					CallbackData: fmt.Sprintf("meme_vote:%s:-1", draft.UUID),
					Style:        "danger",
				},
			},
		},
	}

	tags := draft.Tags
	if len(tags) == 0 {
		if m, err := h.memes.GetMemeFullDetails(bgCtx, draft.UUID); err == nil && m != nil {
			tags = m.Tags
		}
	}

	caption := config.Format(texts.Meme.VoteCaption, map[string]string{
		"title": draft.Title,
		"tags":  strings.Join(tags, ", "),
	})

	existing, _ := h.memes.GetMemeFullDetails(bgCtx, draft.UUID)
	if existing == nil {
		if err := h.memes.AddMeme(bgCtx, draft.UUID, draft.Title, draft.FileID, draft.MediaType, draft.PublisherUserID, tags); err != nil {
			return err
		}
	}

	sentMsg, err := h.sendMemeMedia(b, cfg.MemeReviewChatID, draft.MediaType, draft.FileID, caption, voteKB)
	if err != nil {
		if q != nil && q.Message != nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      texts.Meme.Errors.ReviewSendFailed,
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
			})
		}
		return nil
	}

	_ = h.memes.SetReviewMessage(bgCtx, draft.UUID, sentMsg.Chat.Id, sentMsg.MessageId)
	if q != nil {
		h.sessions.Clear(q.From.Id)
	}
	return nil
}

func (h *Handler) sendToAdminVoteGroup(b *gotgbot.Bot, ctx *ext.Context, draft *session.MemeDraft) error {
	q := ctx.CallbackQuery
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	adminKB := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: texts.Meme.Button.ApproveAdmin, CallbackData: "admin_vote:approve:" + draft.UUID, Style: "success"},
				{Text: texts.Meme.Button.RejectAdmin, CallbackData: "admin_vote:reject:" + draft.UUID, Style: "danger"},
			},
		},
	}

	existing, _ := h.memes.GetMemeFullDetails(bgCtx, draft.UUID)
	if existing == nil {
		if err := h.memes.AddMeme(bgCtx, draft.UUID, draft.Title, draft.FileID, draft.MediaType, q.From.Id, draft.Tags); err != nil {
			return err
		}
	}

	caption := config.Format(texts.Meme.ContentManagerCaption, map[string]string{
		"title":     draft.Title,
		"tags":      strings.Join(draft.Tags, ", "),
		"publisher": fmt.Sprintf("%s (%d)", util.UserFullName(&q.From), q.From.Id),
	})

	sentMsg, err := h.sendMemeMedia(b, cfg.MemeContentManagerChatID, draft.MediaType, draft.FileID, caption, adminKB)
	if err != nil {
		if q.Message != nil {
			_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      texts.Meme.Errors.ReviewSendFailed,
				ChatId:    q.Message.GetChat().Id,
				MessageId: q.Message.GetMessageId(),
			})
		}
		return nil
	}

	_ = h.memes.SetReviewMessage(bgCtx, draft.UUID, sentMsg.Chat.Id, sentMsg.MessageId)
	if q.Message != nil {
		_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:      texts.Meme.SentForReview,
			ChatId:    q.Message.GetChat().Id,
			MessageId: q.Message.GetMessageId(),
		})
	}
	h.sessions.Clear(q.From.Id)
	return nil
}

func (h *Handler) sendMemeMedia(
	b *gotgbot.Bot,
	chatID int64,
	mediaType, fileID, caption string,
	markup gotgbot.InlineKeyboardMarkup,
) (*gotgbot.Message, error) {
	switch mediaType {
	case "video":
		return b.SendVideo(chatID, gotgbot.InputFileByID(fileID), &gotgbot.SendVideoOpts{
			Caption:     caption,
			ReplyMarkup: markup,
			ParseMode:   gotgbot.ParseModeHTML,
		})
	case "voice":
		return b.SendVoice(chatID, gotgbot.InputFileByID(fileID), &gotgbot.SendVoiceOpts{
			Caption:     caption,
			ReplyMarkup: markup,
			ParseMode:   gotgbot.ParseModeHTML,
		})
	case "audio":
		return b.SendAudio(chatID, gotgbot.InputFileByID(fileID), &gotgbot.SendAudioOpts{
			Caption:     caption,
			ReplyMarkup: markup,
			ParseMode:   gotgbot.ParseModeHTML,
		})
	default:
		return nil, fmt.Errorf("unsupported media type: %s", mediaType)
	}
}
