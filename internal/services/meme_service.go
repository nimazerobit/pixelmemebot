package services

import (
	"context"
	"fmt"

	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/models"
	"github.com/nimazerobit/pixelmemebot/internal/search"
)

type MemeService struct {
	repo  *database.MemeRepository
	index *search.Index
}

func NewMemeService(repo *database.MemeRepository) *MemeService {
	s := &MemeService{
		repo:  repo,
		index: search.NewIndex(),
	}
	_ = s.RefreshIndex(context.Background())
	return s
}

func (s *MemeService) RefreshIndex(ctx context.Context) error {
	items, err := s.repo.GetAllVerifiedForIndex(ctx)
	if err != nil {
		return err
	}
	s.index.Rebuild(items)
	return nil
}

func (s *MemeService) AddMeme(ctx context.Context, uuid, title, fileID, mediaType string, publisherID int64, tags []string) error {
	m := models.Meme{
		UUID:            uuid,
		Title:           title,
		FileID:          fileID,
		Type:            mediaType,
		PublisherUserID: publisherID,
	}
	if err := s.repo.Create(ctx, m); err != nil {
		return err
	}
	if len(tags) > 0 {
		if err := s.repo.AddTags(ctx, uuid, tags); err != nil {
			return err
		}
	}
	return nil
}

func (s *MemeService) GetMemeFullDetails(ctx context.Context, uuid string) (*models.Meme, error) {
	m, err := s.repo.GetByUUID(ctx, uuid)
	if err != nil || m == nil {
		return m, err
	}
	tags, err := s.repo.GetTags(ctx, uuid)
	if err != nil {
		return nil, err
	}
	m.Tags = tags
	return m, nil
}

func (s *MemeService) GetMemeByFileID(ctx context.Context, fileID string) (*models.Meme, error) {
	m, err := s.repo.GetByFileID(ctx, fileID)
	if err != nil || m == nil {
		return m, err
	}
	tags, err := s.repo.GetTags(ctx, m.UUID)
	if err != nil {
		return nil, err
	}
	m.Tags = tags
	return m, nil
}

func (s *MemeService) MemeFileExists(ctx context.Context, fileID string) (bool, error) {
	return s.repo.ExistsByFileID(ctx, fileID)
}

func (s *MemeService) UpdateTitle(ctx context.Context, uuid, newTitle string) error {
	if err := s.repo.UpdateTitle(ctx, uuid, newTitle); err != nil {
		return err
	}
	return s.RefreshIndex(ctx)
}

func (s *MemeService) UpdateTags(ctx context.Context, uuid string, tags []string) error {
	if err := s.repo.UpdateTags(ctx, uuid, tags); err != nil {
		return err
	}
	return s.RefreshIndex(ctx)
}

func (s *MemeService) VerifyMeme(ctx context.Context, uuid string, verified bool) error {
	if err := s.repo.UpdateVerification(ctx, uuid, verified); err != nil {
		return err
	}
	return s.RefreshIndex(ctx)
}

func (s *MemeService) SetBan(ctx context.Context, uuid string, banned bool) error {
	if err := s.repo.UpdateBanStatus(ctx, uuid, banned); err != nil {
		return err
	}
	return s.RefreshIndex(ctx)
}

func (s *MemeService) GetAllUnverified(ctx context.Context) ([]models.Meme, error) {
	return s.repo.GetAllUnverified(ctx)
}

func (s *MemeService) DeleteMeme(ctx context.Context, uuid string) (bool, error) {
	ok, err := s.repo.Delete(ctx, uuid)
	if err != nil {
		return false, err
	}
	if ok {
		_ = s.RefreshIndex(ctx)
	}
	return ok, nil
}

func (s *MemeService) SetReviewMessage(ctx context.Context, uuid string, chatID, messageID int64) error {
	return s.repo.SetReviewDetails(ctx, uuid, chatID, messageID)
}

func (s *MemeService) VoteForMeme(ctx context.Context, uuid string, userID int64, vote int) error {
	if vote != 1 && vote != -1 {
		return fmt.Errorf("vote must be 1 or -1")
	}
	return s.repo.UpsertVote(ctx, uuid, userID, vote)
}

func (s *MemeService) GetVoteInfo(ctx context.Context, uuid string, userID int64) (models.VoteStats, *int, error) {
	stats, err := s.repo.GetVoteStats(ctx, uuid)
	if err != nil {
		return models.VoteStats{}, nil, err
	}
	userVote, err := s.repo.GetUserVote(ctx, uuid, userID)
	if err != nil {
		return models.VoteStats{}, nil, err
	}
	return stats, userVote, nil
}

func (s *MemeService) SearchMemesForInline(ctx context.Context, userID int64, query, mediaTypeFilter string, limit, offset int) ([]models.InlineMeme, error) {
	userRecent, err := s.repo.GetUserRecentUsage(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.index.Search(query, mediaTypeFilter, userRecent, limit, offset), nil
}

func (s *MemeService) RecordUsage(ctx context.Context, uuid string, userID int64, query string) error {
	if err := s.repo.LogUsage(ctx, uuid, userID, query); err != nil {
		return err
	}
	s.index.IncrementUsage(uuid)
	return nil
}

// GetRandomMeme returns a random verified, non-banned meme.
func (s *MemeService) GetRandomMeme(ctx context.Context) (*models.Meme, error) {
	return s.repo.GetRandomVerified(ctx)
}
