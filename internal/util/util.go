package util

import (
	"context"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/PaulSonOfLars/gotgbot/v2"
	ptime "github.com/yaa110/go-persian-calendar"

	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/services"
)

var persianDigits = [10]string{"۰", "۱", "۲", "۳", "۴", "۵", "۶", "۷", "۸", "۹"}

var tehranLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return time.FixedZone("Asia/Tehran", 3*3600+30*60)
	}
	return loc
}()

func ToPersianDigits(text string) string {
	hasDigit := false
	for i := 0; i < len(text); i++ {
		if text[i] >= '0' && text[i] <= '9' {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return text
	}
	var sb strings.Builder
	sb.Grow(len(text) * 2)
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= '0' && c <= '9' {
			sb.WriteString(persianDigits[c-'0'])
		} else {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

func HumanAgo(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%d ثانیه", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%d دقیقه", minutes)
	}
	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%d ساعت", hours)
	}
	days := hours / 24
	if days < 30 {
		return fmt.Sprintf("%d روز", days)
	}
	months := days / 30
	if months < 12 {
		return fmt.Sprintf("%d ماه", months)
	}
	years := months / 12
	return fmt.Sprintf("%d سال", years)
}

func FmtTS(ts int64) string {
	t := time.Unix(ts, 0).In(tehranLoc)
	pt := ptime.New(t)
	return ToPersianDigits(fmt.Sprintf(
		"%04d-%02d-%02d %02d:%02d:%02d",
		pt.Year(), int(pt.Month()), pt.Day(),
		pt.Hour(), pt.Minute(), pt.Second(),
	))
}

func GetPersianDatetimeText(ts *int64, prefix string) string {
	var t time.Time
	if ts == nil {
		t = time.Now().In(tehranLoc)
		prefix = "🗓 امروز "
	} else {
		t = time.Unix(*ts, 0).In(tehranLoc)
	}
	pt := ptime.New(t)
	weekday := persianWeekday(pt.Weekday())
	dateStr := fmt.Sprintf("%d/%02d/%02d", pt.Year(), int(pt.Month()), pt.Day())
	timeStr := t.Format("15:04")
	return ToPersianDigits(fmt.Sprintf("%s%s، تاریخ %s، ساعت %s", prefix, weekday, dateStr, timeStr))
}

func persianWeekday(wd ptime.Weekday) string {
	switch int(wd) {
	case 0:
		return "شنبه"
	case 1:
		return "یکشنبه"
	case 2:
		return "دوشنبه"
	case 3:
		return "سه‌شنبه"
	case 4:
		return "چهارشنبه"
	case 5:
		return "پنجشنبه"
	case 6:
		return "جمعه"
	default:
		return wd.String()
	}
}

func ContainsID(ids []int64, target int64) bool {
	for _, id := range ids {
		if id == target {
			return true
		}
	}
	return false
}

func IsOwner(cfg config.Config, userID int64) bool {
	return ContainsID(cfg.Owners, userID)
}

func IsAdmin(ctx context.Context, cfg config.Config, userSvc *services.UserService, userID int64) bool {
	u, err := userSvc.GetUser(ctx, userID)
	if err == nil && u != nil && u.Banned {
		return false
	}
	return ContainsID(cfg.Admins, userID) || ContainsID(cfg.Owners, userID)
}

func IsContentManager(ctx context.Context, cfg config.Config, userSvc *services.UserService, userID int64) bool {
	u, err := userSvc.GetUser(ctx, userID)
	if err == nil && u != nil && u.Banned {
		return false
	}
	return ContainsID(cfg.ContentManager, userID) || ContainsID(cfg.Admins, userID) || ContainsID(cfg.Owners, userID)
}

func HasActivePrivateChat(b *gotgbot.Bot, userID int64) bool {
	ok, err := b.SendChatAction(userID, "typing", nil)
	return err == nil && ok
}

func UserFullName(u *gotgbot.User) string {
	if u == nil {
		return ""
	}
	if u.LastName != "" {
		return u.FirstName + " " + u.LastName
	}
	return u.FirstName
}

func ChatFullName(c *gotgbot.ChatFullInfo) string {
	if c == nil {
		return ""
	}
	if c.LastName != "" {
		return c.FirstName + " " + c.LastName
	}
	if c.FirstName != "" {
		return c.FirstName
	}
	return c.Title
}
