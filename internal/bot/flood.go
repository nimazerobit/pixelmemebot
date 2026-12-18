package bot

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/util"
)

const floodShards = 64

type userFloodState struct {
	timestamps []time.Time
	lastAlert  time.Time
}

type floodShard struct {
	mu    sync.Mutex
	users map[int64]*userFloodState
}

type floodTracker struct {
	shards [floodShards]floodShard
}

func newFloodTracker() *floodTracker {
	ft := &floodTracker{}
	for i := range ft.shards {
		ft.shards[i].users = make(map[int64]*userFloodState)
	}
	return ft
}

func (f *floodTracker) shardFor(userID int64) *floodShard {
	return &f.shards[uint64(userID)&(floodShards-1)]
}

// Record logs an inline query timestamp for userID and reports whether they exceeded maxQueries within window.
func (f *floodTracker) Record(userID int64, now time.Time, window time.Duration, maxQueries int, alertCooldown time.Duration) (flooded bool, shouldAlert bool, count int) {
	sh := f.shardFor(userID)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	st, ok := sh.users[userID]
	if !ok {
		st = &userFloodState{}
		sh.users[userID] = st
	}

	cutoff := now.Add(-window)
	keep := 0
	for _, ts := range st.timestamps {
		if !ts.Before(cutoff) {
			st.timestamps[keep] = ts
			keep++
		}
	}
	st.timestamps = append(st.timestamps[:keep], now)
	count = len(st.timestamps)

	if maxQueries > 0 && count > maxQueries {
		flooded = true
		if st.lastAlert.IsZero() || now.Sub(st.lastAlert) >= alertCooldown {
			st.lastAlert = now
			shouldAlert = true
		}
	}
	return flooded, shouldAlert, count
}

func (h *Handler) sendFloodAlert(b *gotgbot.Bot, user gotgbot.User, count, windowSeconds int) {
	bgCtx := context.Background()
	cfg := h.cfg.Config()
	texts := h.cfg.Texts()

	_ = h.users.RegisterUser(bgCtx, user.Id, util.UserFullName(&user))

	username := "ندارد"
	if user.Username != "" {
		username = "@" + html.EscapeString(user.Username)
	}

	tmpl := texts.Admin.FloodAlert
	if tmpl == "" {
		tmpl = "🚨 <b>هشدار فلود / کرال اینلاین</b>\n\n• <b>شناسه:</b> <code>{user_id}</code>\n• <b>نام:</b> <code>{full_name}</code>\n• <b>نام کاربری:</b> {username}\n• <b>تعداد درخواست:</b> {count} در {window} ثانیه"
	}
	msgText := config.Format(tmpl, map[string]string{
		"user_id":   strconv.FormatInt(user.Id, 10),
		"full_name": html.EscapeString(util.UserFullName(&user)),
		"username":  username,
		"count":     util.ToPersianDigits(strconv.Itoa(count)),
		"window":    util.ToPersianDigits(strconv.Itoa(windowSeconds)),
	})

	banBtnText := texts.Admin.FloodBanButton
	if banBtnText == "" {
		banBtnText = "🚫 بن کردن کاربر"
	}
	kb := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         banBtnText,
					CallbackData: fmt.Sprintf("admin_panel_banuser:%d", user.Id),
					Style:        "danger",
				},
			},
		},
	}

	seen := make(map[int64]struct{}, len(cfg.Admins)+len(cfg.Owners))
	for _, id := range cfg.Admins {
		seen[id] = struct{}{}
	}
	for _, id := range cfg.Owners {
		seen[id] = struct{}{}
	}
	for adminID := range seen {
		_, _ = b.SendMessage(adminID, msgText, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: kb,
		})
	}
}

func dailyLimitForUser(limits config.Limits, isPremium bool) int {
	if isPremium && limits.PremiumDailyUsageLimit > 0 {
		return limits.PremiumDailyUsageLimit
	}
	return limits.DailyUsageLimit
}

func formatResetTimerUTC(now time.Time) string {
	utcNow := now.UTC()
	nextReset := time.Date(utcNow.Year(), utcNow.Month(), utcNow.Day()+1, 0, 0, 0, 0, time.UTC)
	remaining := max(nextReset.Sub(utcNow), 0)
	totalSec := int(remaining.Seconds())
	hours := totalSec / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	return util.ToPersianDigits(fmt.Sprintf("%02d:%02d:%02d", hours, mins, secs))
}

func (h *Handler) dailyLimitButtonText(limit int, now time.Time) string {
	texts := h.cfg.Texts()
	tmpl := texts.Meme.DailyLimitReached
	if tmpl == "" {
		tmpl = "⏳ محدودیت روزانه ({limit}) پر شد • ریست: {reset}"
	}
	return config.Format(tmpl, map[string]string{
		"limit": util.ToPersianDigits(strconv.Itoa(limit)),
		"reset": formatResetTimerUTC(now),
	})
}
