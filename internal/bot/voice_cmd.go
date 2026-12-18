package bot

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/voice"
)

type voiceMediaInfo struct {
	fileID   string
	inputExt string
	duration int64
	fileSize int64
}

func extractVoiceMedia(m *gotgbot.Message) (voiceMediaInfo, bool) {
	if m == nil {
		return voiceMediaInfo{}, false
	}
	switch {
	case m.Audio != nil:
		return voiceMediaInfo{
			fileID:   m.Audio.FileId,
			inputExt: ".mp3",
			duration: m.Audio.Duration,
			fileSize: m.Audio.FileSize,
		}, true
	case m.Voice != nil:
		return voiceMediaInfo{
			fileID:   m.Voice.FileId,
			inputExt: ".ogg",
			duration: m.Voice.Duration,
			fileSize: m.Voice.FileSize,
		}, true
	case m.Video != nil:
		return voiceMediaInfo{
			fileID:   m.Video.FileId,
			inputExt: ".mp4",
			duration: m.Video.Duration,
			fileSize: m.Video.FileSize,
		}, true
	case m.VideoNote != nil:
		return voiceMediaInfo{
			fileID:   m.VideoNote.FileId,
			inputExt: ".mp4",
			duration: m.VideoNote.Duration,
			fileSize: m.VideoNote.FileSize,
		}, true
	case m.Document != nil:
		mime := m.Document.MimeType
		if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") {
			ext := filepath.Ext(m.Document.FileName)
			if ext == "" {
				ext = ".bin"
			}
			return voiceMediaInfo{
				fileID:   m.Document.FileId,
				inputExt: ext,
				fileSize: m.Document.FileSize,
			}, true
		}
	}
	return voiceMediaInfo{}, false
}

func (h *Handler) voiceAskMediaText(texts config.Texts) string {
	if texts.ConvertToVoice.AskMedia != "" {
		return texts.ConvertToVoice.AskMedia
	}
	if texts.CancelNote != "" {
		return texts.ConvertToVoice.Help + "\n\n" + texts.CancelNote
	}
	return texts.ConvertToVoice.Help
}

func (h *Handler) voiceInvalidMediaText(texts config.Texts) string {
	if texts.ConvertToVoice.ErrorNotValidMedia != "" {
		return texts.ConvertToVoice.ErrorNotValidMedia
	}
	return texts.ConvertToVoice.ErrorNotValid
}

func (h *Handler) ConvertToVoice(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.Message
	if msg == nil {
		return nil
	}
	texts := h.cfg.Texts()

	if msg.ReplyToMessage == nil {
		if ctx.EffectiveUser != nil {
			h.sessions.StartVoiceConvert(ctx.EffectiveUser.Id, msg.Chat.Id)
		}
		_, err := msg.Reply(b, h.voiceAskMediaText(texts), &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	if ctx.EffectiveUser != nil && h.sessions.GetStep(ctx.EffectiveUser.Id) == session.StepVoiceMedia {
		h.sessions.Clear(ctx.EffectiveUser.Id)
	}
	_, err := h.enqueueVoiceMedia(b, msg, msg.ReplyToMessage, texts.ConvertToVoice.ErrorNotValid)
	return err
}

func (h *Handler) handleVoiceMediaInput(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.Message
	user := ctx.EffectiveUser
	if msg == nil || user == nil {
		return nil
	}
	if expectedChatID := h.sessions.GetVoiceChatID(user.Id); expectedChatID != 0 && msg.Chat.Id != expectedChatID {
		return h.handleAdminEditInput(b, ctx)
	}

	texts := h.cfg.Texts()
	queued, err := h.enqueueVoiceMedia(b, msg, msg, h.voiceInvalidMediaText(texts))
	if queued {
		h.sessions.Clear(user.Id)
	}
	return err
}

func (h *Handler) enqueueVoiceMedia(b *gotgbot.Bot, commandOrInputMsg, mediaMsg *gotgbot.Message, invalidText string) (bool, error) {
	texts := h.cfg.Texts()
	media, ok := extractVoiceMedia(mediaMsg)
	if !ok {
		_, err := commandOrInputMsg.Reply(b, invalidText, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return false, err
	}

	limits := h.cfg.Limits()
	if media.duration > limits.VoiceMaxDuration {
		_, err := commandOrInputMsg.Reply(b, texts.ConvertToVoice.ErrorDuration, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return false, err
	}
	if media.fileSize > limits.VoiceMaxFileSize {
		_, err := commandOrInputMsg.Reply(b, texts.ConvertToVoice.ErrorSize, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return false, err
	}

	statusMsg, err := commandOrInputMsg.Reply(b, config.Format(texts.ConvertToVoice.AddedToQueue, map[string]string{
		"position": "...",
	}), nil)
	if err != nil {
		return false, err
	}

	pos := h.voice.Enqueue(voice.Job{
		ChatID:           commandOrInputMsg.Chat.Id,
		ReplyToMessageID: mediaMsg.MessageId,
		FileID:           media.fileID,
		InputExt:         media.inputExt,
		StatusChatID:     statusMsg.Chat.Id,
		StatusMessageID:  statusMsg.MessageId,
	})

	_, _, _ = b.EditMessageText(&gotgbot.EditMessageTextOpts{
		Text: config.Format(texts.ConvertToVoice.AddedToQueue, map[string]string{
			"position": strconv.Itoa(pos),
		}),
		ChatId:    statusMsg.Chat.Id,
		MessageId: statusMsg.MessageId,
	})
	return true, nil
}
