package bot

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/voice"
)

func (h *Handler) ConvertToVoice(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.Message
	if msg == nil {
		return nil
	}
	texts := h.cfg.Texts()

	if msg.ReplyToMessage == nil {
		_, err := msg.Reply(b, texts.ConvertToVoice.Help, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	replied := msg.ReplyToMessage
	var fileID string
	var inputExt string
	var duration int64
	var fileSize int64

	switch {
	case replied.Audio != nil:
		fileID = replied.Audio.FileId
		duration = replied.Audio.Duration
		fileSize = replied.Audio.FileSize
		inputExt = ".mp3"
	case replied.Voice != nil:
		fileID = replied.Voice.FileId
		duration = replied.Voice.Duration
		fileSize = replied.Voice.FileSize
		inputExt = ".ogg"
	case replied.Video != nil:
		fileID = replied.Video.FileId
		duration = replied.Video.Duration
		fileSize = replied.Video.FileSize
		inputExt = ".mp4"
	case replied.VideoNote != nil:
		fileID = replied.VideoNote.FileId
		duration = replied.VideoNote.Duration
		fileSize = replied.VideoNote.FileSize
		inputExt = ".mp4"
	case replied.Document != nil:
		mime := replied.Document.MimeType
		if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") {
			fileID = replied.Document.FileId
			fileSize = replied.Document.FileSize
			ext := filepath.Ext(replied.Document.FileName)
			if ext == "" {
				ext = ".bin"
			}
			inputExt = ext
		} else {
			_, err := msg.Reply(b, texts.ConvertToVoice.ErrorNotValid, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
			})
			return err
		}
	default:
		_, err := msg.Reply(b, texts.ConvertToVoice.ErrorNotValid, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	limits := h.cfg.Limits()
	if duration > limits.VoiceMaxDuration {
		_, err := msg.Reply(b, texts.ConvertToVoice.ErrorDuration, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}
	if fileSize > limits.VoiceMaxFileSize {
		_, err := msg.Reply(b, texts.ConvertToVoice.ErrorSize, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		})
		return err
	}

	statusMsg, err := msg.Reply(b, config.Format(texts.ConvertToVoice.AddedToQueue, map[string]string{
		"position": "...",
	}), nil)
	if err != nil {
		return err
	}

	pos := h.voice.Enqueue(voice.Job{
		ChatID:           msg.Chat.Id,
		ReplyToMessageID: replied.MessageId,
		FileID:           fileID,
		InputExt:         inputExt,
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
	return nil
}
