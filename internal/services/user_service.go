package services

import (
	"context"

	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/models"
)

type UserService struct {
	repo *database.UserRepository
}

func NewUserService(repo *database.UserRepository) *UserService {
	return &UserService{repo: repo}
}

func (s *UserService) RegisterUser(ctx context.Context, userID int64, fullName string) error {
	return s.repo.Upsert(ctx, userID, fullName)
}

func (s *UserService) GetUserCount(ctx context.Context) (int, error) {
	return s.repo.GetUserCount(ctx)
}

func (s *UserService) GetUser(ctx context.Context, userID int64) (*models.User, error) {
	return s.repo.Get(ctx, userID)
}

func (s *UserService) GetAllUserIDs(ctx context.Context) ([]int64, error) {
	return s.repo.GetAllUserIDs(ctx)
}

func (s *UserService) GetUsersPage(ctx context.Context, limit, offset int) ([]models.User, error) {
	return s.repo.GetUsersPage(ctx, limit, offset)
}

func (s *UserService) SetBan(ctx context.Context, userID int64, ban bool) error {
	return s.repo.SetBanStatus(ctx, userID, ban)
}

func (s *UserService) UnbanAllUsers(ctx context.Context) (int64, error) {
	return s.repo.UnbanAll(ctx)
}
