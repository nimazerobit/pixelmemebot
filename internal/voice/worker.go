package voice

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/nimazerobit/pixelmemebot/internal/config"
)

const (
	DownloadDir = "cache"
	MaxDuration = 300               // 5 minutes
	MaxFileSize = 10 * 1024 * 1024  // 10 MB
	QueueCap    = 100
)

type Job struct {
	ChatID           int64
	ReplyToMessageID int64
	FileID           string
	InputExt         string
	StatusChatID     int64
	StatusMessageID  int64
}

type WaitingMsg struct {
	ChatID    int64
	MessageID int64
}

type Worker struct {
	bot     *gotgbot.Bot
	cfg     *config.Store
	queue   chan Job
	mu      sync.Mutex
	waiting []WaitingMsg
	httpCli *http.Client
}

func NewWorker(bot *gotgbot.Bot, cfg *config.Store, httpCli *http.Client) *Worker {
	_ = os.MkdirAll(DownloadDir, 0o755)
	if httpCli == nil {
		httpCli = &http.Client{Timeout: 60 * time.Second}
	}
	return &Worker{
		bot:     bot,
		cfg:     cfg,
		queue:   make(chan Job, QueueCap),
		httpCli: httpCli,
	}
}

func (w *Worker) Enqueue(job Job) int {
	w.mu.Lock()
	w.waiting = append(w.waiting, WaitingMsg{
		ChatID:    job.StatusChatID,
		MessageID: job.StatusMessageID,
	})
	pos := len(w.waiting)
	w.mu.Unlock()

	w.queue <- job
	return pos
}

func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-w.queue:
			w.handleJob(ctx, job)
		}
	}
}

func (w *Worker) handleJob(ctx context.Context, job Job) {
	w.mu.Lock()
	if len(w.waiting) > 0 {
		w.waiting = w.waiting[1:]
	}
	remaining := append([]WaitingMsg(nil), w.waiting...)
	w.mu.Unlock()

	texts := w.cfg.Texts()
	w.safeEdit(job.StatusChatID, job.StatusMessageID, texts.ConvertToVoice.Processing)

	for i, item := range remaining {
		msg := config.Format(texts.ConvertToVoice.AddedToQueue, map[string]string{
			"position": strconv.Itoa(i + 1),
		})
		w.safeEdit(item.ChatID, item.MessageID, msg)
	}

	if err := w.processConversion(ctx, job); err != nil {
		w.safeEdit(job.StatusChatID, job.StatusMessageID, texts.ConvertToVoice.Failed)
	}
}

func (w *Worker) safeEdit(chatID, messageID int64, text string) {
	_, _, _ = w.bot.EditMessageText(&gotgbot.EditMessageTextOpts{
		Text:      text,
		ChatId:    chatID,
		MessageId: messageID,
	})
}

func (w *Worker) processConversion(ctx context.Context, job Job) error {
	texts := w.cfg.Texts()
	inputPath := filepath.Join(DownloadDir, job.FileID+job.InputExt)
	outputPath := filepath.Join(DownloadDir, job.FileID+".ogg")
	defer func() {
		_ = os.Remove(inputPath)
		_ = os.Remove(outputPath)
	}()

	tgFile, err := w.bot.GetFile(job.FileID, nil)
	if err != nil {
		return err
	}
	if err := w.downloadFile(ctx, tgFile.FilePath, inputPath); err != nil {
		return err
	}

	ffCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		ffCtx,
		"ffmpeg",
		"-y",
		"-i", inputPath,
		"-vn",
		"-ac", "1",
		"-ar", "48000",
		"-b:a", "32k",
		"-c:a", "libopus",
		outputPath,
	)
	if err := cmd.Run(); err != nil {
		if ffCtx.Err() == context.DeadlineExceeded {
			w.safeEdit(job.StatusChatID, job.StatusMessageID, texts.ConvertToVoice.Timeout)
			return nil
		}
		return err
	}

	f, err := os.Open(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = w.bot.SendVoice(job.ChatID, gotgbot.InputFileByReader("voice.ogg", f), &gotgbot.SendVoiceOpts{
		ReplyParameters: &gotgbot.ReplyParameters{
			MessageId: job.ReplyToMessageID,
		},
	})
	if err != nil {
		return err
	}

	_, _ = w.bot.DeleteMessage(job.StatusChatID, job.StatusMessageID, nil)
	return nil
}

func (w *Worker) downloadFile(ctx context.Context, filePath, destPath string) error {
	url := fmt.Sprintf("%s/file/bot%s/%s", w.bot.GetAPIURL(nil), w.bot.Token, filePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := w.httpCli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected download status: %d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}
