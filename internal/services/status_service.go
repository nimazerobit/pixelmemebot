package services

import (
	"context"

	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/models"
)

type StatusService struct {
	repo *database.StatusRepository
}

func NewStatusService(repo *database.StatusRepository) *StatusService {
	return &StatusService{repo: repo}
}

func (s *StatusService) GetDashboardStats(ctx context.Context) (models.BotStats, error) {
	return s.repo.GetBotStats(ctx)
}

func (s *StatusService) GetUserStats(ctx context.Context, userID int64) (*models.UserStats, error) {
	return s.repo.GetUserStats(ctx, userID)
}

func (s *StatusService) GetUserTodayUsage(ctx context.Context, userID int64) (int, error) {
	return s.repo.GetUserTodayUsage(ctx, userID)
}

func (s *StatusService) GetTopPublishers(ctx context.Context, limit int, timestamp *int64) ([]models.PublisherRank, error) {
	return s.repo.GetTopPublishers(ctx, limit, timestamp)
}

func (s *StatusService) GetPublisherRank(ctx context.Context, userID int64, timestamp *int64) (*models.PublisherRank, error) {
	return s.repo.GetPublisherRank(ctx, userID, timestamp)
}

func (s *StatusService) GetTopUsedMemes(ctx context.Context, limit int) ([]models.MemeRank, error) {
	return s.repo.GetTopUsedMemes(ctx, limit)
}
