package config

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
)

type Limits struct {
	MinTitleLen            int
	MaxTitleLen            int
	MinTagCount            int
	MaxTagCount            int
	MaxTagLen              int
	VoiceMaxDuration       int64
	VoiceMaxFileSize       int64
	InlinePageSize         int
	DailyUsageLimit        int
	PremiumDailyUsageLimit int
	FloodWindowSeconds     int
	FloodMaxQueries        int
	TelegramProxy          string
}

func DefaultLimits() Limits {
	return Limits{
		MinTitleLen:            3,
		MaxTitleLen:            100,
		MinTagCount:            1,
		MaxTagCount:            8,
		MaxTagLen:              30,
		VoiceMaxDuration:       300,
		VoiceMaxFileSize:       10 * 1024 * 1024,
		InlinePageSize:         50,
		DailyUsageLimit:        500,
		PremiumDailyUsageLimit: 1000,
		FloodWindowSeconds:     15,
		FloodMaxQueries:        25,
	}
}

// LoadDotEnv loads key=value pairs from path if it exists (without overriding existing OS env vars).
func LoadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func LoadLimitsFromEnv() Limits {
	l := DefaultLimits()
	l.MinTitleLen = envInt("MIN_TITLE_LEN", l.MinTitleLen)
	l.MaxTitleLen = envInt("MAX_TITLE_LEN", l.MaxTitleLen)
	l.MinTagCount = envInt("MIN_TAG_COUNT", l.MinTagCount)
	l.MaxTagCount = envInt("MAX_TAG_COUNT", l.MaxTagCount)
	l.MaxTagLen = envInt("MAX_TAG_LEN", l.MaxTagLen)
	l.VoiceMaxDuration = int64(envInt("VOICE_MAX_DURATION", int(l.VoiceMaxDuration)))
	if mb := envInt("VOICE_MAX_FILE_SIZE_MB", 10); mb > 0 {
		l.VoiceMaxFileSize = int64(mb) * 1024 * 1024
	}
	l.InlinePageSize = envInt("INLINE_PAGE_SIZE", l.InlinePageSize)
	l.DailyUsageLimit = envInt("DAILY_USAGE_LIMIT", l.DailyUsageLimit)
	l.PremiumDailyUsageLimit = envInt("PREMIUM_DAILY_USAGE_LIMIT", l.PremiumDailyUsageLimit)
	l.FloodWindowSeconds = envInt("FLOOD_WINDOW_SECONDS", l.FloodWindowSeconds)
	l.FloodMaxQueries = envInt("FLOOD_MAX_QUERIES", l.FloodMaxQueries)
	l.TelegramProxy = strings.TrimSpace(os.Getenv("TELEGRAM_PROXY"))
	return l
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

type RequiredChat struct {
	Title    string `json:"title"`
	JoinLink string `json:"join_link"`
	ChatID   int64  `json:"chat_id"`
}

type Config struct {
	BotToken                 string         `json:"BOT_TOKEN"`
	ContentManager           []int64        `json:"CONTENT_MANAGER"`
	Admins                   []int64        `json:"ADMINS"`
	Owners                   []int64        `json:"OWNERS"`
	DBPath                   string         `json:"DB_PATH"`
	Version                  string         `json:"VERSION"`
	MemeContentManagerChatID int64          `json:"MEME_CONTENT_MANAGER_CHAT_ID"`
	MemeReviewChatID         int64          `json:"MEME_REVIEW_CHAT_ID"`
	MemeApproveUpvotes       int            `json:"MEME_APPROVE_UPVOTES"`
	MemeRejectGap            int            `json:"MEME_REJECT_GAP"`
	NotifyNewUser            bool           `json:"NOTIFY_NEW_USER"`
	RequiredChats            []RequiredChat `json:"REQUIRED_CHATS"`
}

type Texts struct {
	RequiredChat struct {
		Message         string `json:"message"`
		BotNotJoined    string `json:"bot_not_joined"`
		BotNoAccess     string `json:"bot_no_access"`
		CheckJoinButton string `json:"check_join_button"`
		JoinVerified    string `json:"join_verified"`
		JoinNotVerified string `json:"join_not_verified"`
	} `json:"required_chat"`

	MainMenu struct {
		Title   string `json:"title"`
		Buttons struct {
			Search         string `json:"search"`
			Share          string `json:"share"`
			NewMeme        string `json:"new_meme"`
			Leaderboard    string `json:"leaderboard"`
			ConvertToVoice string `json:"convert_to_voice"`
			Profile        string `json:"profile"`
			Help           string `json:"help"`
		} `json:"buttons"`
	} `json:"main_menu"`

	Profile    string `json:"profile"`
	Help       string `json:"help"`
	Dev        string `json:"dev"`
	CancelNote string `json:"cancel_note"`
	BackToMain string `json:"backtomain"`
	CloseMenu  string `json:"close_menu"`
	Cancel     string `json:"cancel"`

	Admin struct {
		PanelText     string `json:"panel_text"`
		PanelKeyboard struct {
			PingBot             string `json:"ping_bot"`
			RemoveAllUnverified string `json:"remove_all_unverified"`
			UnbanAll            string `json:"unban_all"`
			ReloadConfig        string `json:"reload_config"`
			ReloadTexts         string `json:"reload_texts"`
		} `json:"panel_keyboard"`
		PingResult          string `json:"ping_result"`
		UnbanAll            string `json:"unban_all"`
		RemoveAllUnverified string `json:"remove_all_unverified"`
		ReloadConfig        struct {
			Success string `json:"success"`
			Error   string `json:"error"`
		} `json:"reload_config"`
		ReloadTexts struct {
			Success string `json:"success"`
			Error   string `json:"error"`
		} `json:"reload_texts"`
		Broadcast struct {
			Message string `json:"message"`
			Result  string `json:"result"`
		} `json:"broadcast"`
		UsersList struct {
			Header string `json:"header"`
		} `json:"users_list"`
		BanStateChanged string `json:"ban_state_changed"`
		UserInfo        string `json:"user_info"`
		NotifyNewUser   string `json:"notify_new_user"`
		FloodAlert      string `json:"flood_alert"`
		FloodBanButton  string `json:"flood_ban_button"`
	} `json:"admin"`

	Meme struct {
		AskMedia               string `json:"ask_media"`
		AskTitle               string `json:"ask_title"`
		AskTags                string `json:"ask_tags"`
		AskConfirm             string `json:"ask_confirm"`
		MemeCanceled           string `json:"meme_canceled"`
		SentForReview          string `json:"sent_for_review"`
		MemeAddedToBot         string `json:"meme_added_to_bot"`
		MemeVoteApproved       string `json:"meme_vote_approved"`
		MemeVoteRejected       string `json:"meme_vote_rejected"`
		ContentManagerCaption  string `json:"content_manager_caption"`
		ContentManagerApproved string `json:"content_manager_approved"`
		ContentManagerRejected string `json:"content_manager_rejected"`
		VoteCaption            string `json:"vote_caption"`
		Alert                  struct {
			Vote struct {
				Saved   string `json:"saved"`
				Already string `json:"already"`
				Failed  string `json:"failed"`
				Self    string `json:"self"`
			} `json:"vote"`
		} `json:"alert"`
		Button struct {
			Upvote       string `json:"upvote"`
			Downvote     string `json:"downvote"`
			ApproveAdmin string `json:"approve_admin"`
			RejectAdmin  string `json:"reject_admin"`
		} `json:"button"`
		Errors struct {
			ErrorInvalidMedia     string `json:"error_invalid_media"`
			DurationLimitError    string `json:"duration_limit_error"`
			ErrorTitleLength      string `json:"error_title_length"`
			ErrorInvalidTagCount  string `json:"error_invalid_tag_count"`
			ErrorTagTooLong       string `json:"error_tag_too_long"`
			ErrorDuplicateMedia   string `json:"error_duplicate_media"`
			ReviewSendFailed      string `json:"review_send_failed"`
			ConvertToVoice        string `json:"convert_to_voice"`
		} `json:"errors"`
		Leaderboard struct {
			Empty         string `json:"empty"`
			Header        string `json:"header"`
			Row           string `json:"row"`
			TabPublishers string `json:"tab_publishers"`
			TabTopMemes   string `json:"tab_top_memes"`
		} `json:"leaderboard"`
		TopMemes struct {
			Empty  string `json:"empty"`
			Header string `json:"header"`
		} `json:"top_memes"`
		RandomEmpty       string `json:"random_empty"`
		DailyLimitReached string `json:"daily_limit_reached"`
		MemeAdmin struct {
			Info    string `json:"info"`
			Buttons struct {
				Remove          string `json:"remove"`
				Ban             string `json:"ban"`
				Unban           string `json:"unban"`
				EditTitle       string `json:"edit_title"`
				EditTags        string `json:"edit_tags"`
				Verify          string `json:"verify"`
				AlreadyVerified string `json:"already_verified"`
				Refresh         string `json:"refresh"`
			} `json:"buttons"`
			Alert struct {
				RemoveSuccess   string `json:"remove_success"`
				RemoveFailed    string `json:"remove_failed"`
				BanSuccess      string `json:"ban_success"`
				VerifySuccess   string `json:"verify_success"`
				AlreadyVerified string `json:"already_verified"`
			} `json:"alert"`
			Errors struct {
				FileID       string `json:"file_id"`
				MemeNotFound string `json:"meme_not_found"`
			} `json:"errors"`
			EditTitle struct {
				Success    string `json:"success"`
				EnterTitle string `json:"enter_title"`
			} `json:"edit_title"`
			EditTags struct {
				Success   string `json:"success"`
				EnterTags string `json:"enter_tags"`
			} `json:"edit_tags"`
		} `json:"meme_admin"`
	} `json:"meme"`

	ConvertToVoice struct {
		Help               string `json:"help"`
		AskMedia           string `json:"ask_media"`
		Processing         string `json:"processing"`
		AddedToQueue       string `json:"added_to_queue"`
		ErrorNotValid      string `json:"error_not_valid"`
		ErrorNotValidMedia string `json:"error_not_valid_media"`
		ErrorDuration      string `json:"error_duration"`
		ErrorSize          string `json:"error_size"`
		Timeout            string `json:"timeout"`
		Failed             string `json:"failed"`
	} `json:"convert_to_voice"`

	Errors struct {
		AccessDenied       string `json:"access_denied"`
		Banned             string `json:"banned"`
		InvalidCommand     string `json:"invalid_command"`
		DBError            string `json:"db_error"`
		NotFound           string `json:"not_found"`
		UserNotFound       string `json:"user_notfound"`
		FailedToFetchUser  string `json:"failed_to_fetch_user"`
		PrivateMessageOnly string `json:"private_message_only"`
		ReplyOnly          string `json:"reply_only"`
	} `json:"errors"`
}

// Store holds hot-reloadable configuration, limits, and localization texts.
type Store struct {
	mu        sync.RWMutex
	envPath   string
	textsPath string
	cfg       Config
	texts     Texts
	limits    Limits
}

func NewStore(envPath, textsPath string) (*Store, error) {
	s := &Store{
		envPath:   envPath,
		textsPath: textsPath,
	}
	if err := s.ReloadConfig(); err != nil {
		return nil, err
	}
	if err := s.ReloadTexts(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) ReloadConfig() error {
	envMap, err := readEnvMap(s.envPath)
	if err != nil {
		return err
	}
	get := func(key string) string {
		if v, ok := envMap[key]; ok {
			return v
		}
		return strings.TrimSpace(os.Getenv(key))
	}

	var requiredChats []RequiredChat
	if rawRC := get("REQUIRED_CHATS"); rawRC != "" {
		if err := json.Unmarshal([]byte(rawRC), &requiredChats); err != nil {
			return err
		}
	}

	dbPath := get("DB_PATH")
	if dbPath == "" {
		dbPath = "bot.db"
	}

	cfg := Config{
		BotToken:                 get("BOT_TOKEN"),
		ContentManager:           parseInt64List(get("CONTENT_MANAGER")),
		Admins:                   parseInt64List(get("ADMINS")),
		Owners:                   parseInt64List(get("OWNERS")),
		DBPath:                   dbPath,
		Version:                  get("VERSION"),
		MemeContentManagerChatID: parseInt64Val(get("MEME_CONTENT_MANAGER_CHAT_ID"), 0),
		MemeReviewChatID:         parseInt64Val(get("MEME_REVIEW_CHAT_ID"), 0),
		MemeApproveUpvotes:       parseIntVal(get("MEME_APPROVE_UPVOTES"), 10),
		MemeRejectGap:            parseIntVal(get("MEME_REJECT_GAP"), 5),
		NotifyNewUser:            parseBoolVal(get("NOTIFY_NEW_USER"), false),
		RequiredChats:            requiredChats,
	}

	limits := DefaultLimits()
	limits.MinTitleLen = parseIntVal(get("MIN_TITLE_LEN"), limits.MinTitleLen)
	limits.MaxTitleLen = parseIntVal(get("MAX_TITLE_LEN"), limits.MaxTitleLen)
	limits.MinTagCount = parseIntVal(get("MIN_TAG_COUNT"), limits.MinTagCount)
	limits.MaxTagCount = parseIntVal(get("MAX_TAG_COUNT"), limits.MaxTagCount)
	limits.MaxTagLen = parseIntVal(get("MAX_TAG_LEN"), limits.MaxTagLen)
	limits.VoiceMaxDuration = int64(parseIntVal(get("VOICE_MAX_DURATION"), int(limits.VoiceMaxDuration)))
	if mb := parseIntVal(get("VOICE_MAX_FILE_SIZE_MB"), 10); mb > 0 {
		limits.VoiceMaxFileSize = int64(mb) * 1024 * 1024
	}
	limits.InlinePageSize = parseIntVal(get("INLINE_PAGE_SIZE"), limits.InlinePageSize)
	limits.DailyUsageLimit = parseIntVal(get("DAILY_USAGE_LIMIT"), limits.DailyUsageLimit)
	limits.PremiumDailyUsageLimit = parseIntVal(get("PREMIUM_DAILY_USAGE_LIMIT"), limits.PremiumDailyUsageLimit)
	limits.FloodWindowSeconds = parseIntVal(get("FLOOD_WINDOW_SECONDS"), limits.FloodWindowSeconds)
	limits.FloodMaxQueries = parseIntVal(get("FLOOD_MAX_QUERIES"), limits.FloodMaxQueries)
	limits.TelegramProxy = get("TELEGRAM_PROXY")

	s.mu.Lock()
	s.cfg = cfg
	s.limits = limits
	s.mu.Unlock()
	return nil
}

func readEnvMap(path string) (map[string]string, error) {
	out := make(map[string]string)
	if path == "" {
		return out, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if k != "" {
			out[k] = v
		}
	}
	return out, nil
}

func parseInt64List(raw string) []int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	parts := strings.Split(raw, ",")
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if v, err := strconv.ParseInt(p, 10, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func parseInt64Val(raw string, fallback int64) int64 {
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

func parseIntVal(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func parseBoolVal(raw string, fallback bool) bool {
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(strings.ToLower(raw))
	if err != nil {
		return fallback
	}
	return v
}

func (s *Store) Limits() Limits {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.limits
}

func (s *Store) ReloadTexts() error {
	data, err := os.ReadFile(s.textsPath)
	if err != nil {
		return err
	}
	var texts Texts
	if err := json.Unmarshal(data, &texts); err != nil {
		return err
	}
	s.mu.Lock()
	s.texts = texts
	s.mu.Unlock()
	return nil
}

func (s *Store) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) Texts() Texts {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.texts
}

// Format replaces Python-style {key} placeholders with values from vars in a single pass.
func Format(tmpl string, vars map[string]string) string {
	if len(vars) == 0 {
		return tmpl
	}
	idx := strings.IndexByte(tmpl, '{')
	if idx < 0 {
		return tmpl
	}

	var sb strings.Builder
	sb.Grow(len(tmpl) + 32)
	pos := 0
	for {
		rel := strings.IndexByte(tmpl[pos:], '{')
		if rel < 0 {
			sb.WriteString(tmpl[pos:])
			break
		}
		open := pos + rel
		sb.WriteString(tmpl[pos:open])

		closeRel := strings.IndexByte(tmpl[open+1:], '}')
		if closeRel < 0 {
			sb.WriteString(tmpl[open:])
			break
		}
		closeIdx := open + 1 + closeRel
		key := tmpl[open+1 : closeIdx]
		if val, ok := vars[key]; ok {
			sb.WriteString(val)
		} else {
			sb.WriteString(tmpl[open : closeIdx+1])
		}
		pos = closeIdx + 1
	}
	return sb.String()
}
