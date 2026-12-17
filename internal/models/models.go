package models

type User struct {
	UserID    int64
	FullName  string
	Banned    bool
	CreatedAt int64
}

type Meme struct {
	ID              int64
	UUID            string
	Title           string
	FileID          string
	Type            string
	PublisherUserID int64
	IsVerified      bool
	IsBanned        bool
	ReviewMessageID *int64
	ReviewChatID    *int64
	CreatedAt       int64
	UsageCount      int
	Tags            []string
}

type InlineMeme struct {
	UUID       string
	FileID     string
	Title      string
	Type       string
	CreatedAt  int64
	UsageCount int
	LastUsedTS *int64
	Tags       string
}

type VoteStats struct {
	Likes    int
	Dislikes int
}

type BotStats struct {
	TotalUsers       int
	BannedUsers      int
	TodayUsers       int
	TotalUsage       int
	TodayUsage       int
	TotalMemes       int
	UnverifiedMemes  int
	TodayMemes       int
}

type UserStats struct {
	TotalMemes      int
	UnverifiedMemes int
	TodayMemes      int
	TotalUsage      int
	TodayUsage      int
}

type PublisherRank struct {
	UserID    int64
	FullName  string
	MemeCount int
	Rank      int
}

type MemeRank struct {
	UUID       string
	Title      string
	Type       string
	UsageCount int
	Rank       int
}
