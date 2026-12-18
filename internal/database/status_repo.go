package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

type StatusRepository struct {
	db *sql.DB
}

func NewStatusRepository(db *sql.DB) *StatusRepository {
	return &StatusRepository{db: db}
}

func (r *StatusRepository) GetBotStats(ctx context.Context) (models.BotStats, error) {
	var s models.BotStats
	err := r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users) AS total_users,
			(SELECT COUNT(*) FROM users WHERE banned = 1) AS banned_users,
			(SELECT COUNT(*) FROM users WHERE created_at >= strftime('%s','now','start of day')) AS today_users,
			(SELECT COUNT(*) FROM meme_usage) AS total_usage,
			(SELECT COUNT(*) FROM meme_usage WHERE created_at >= strftime('%s','now','start of day')) AS today_usage,
			(SELECT COUNT(*) FROM memes WHERE is_verified = 1 AND is_banned = 0) AS total_memes,
			(SELECT COUNT(*) FROM memes WHERE is_verified = 0 AND is_banned = 0) AS unverified_memes,
			(SELECT COUNT(*) FROM memes WHERE created_at >= strftime('%s','now','start of day')) AS today_memes
	`).Scan(
		&s.TotalUsers, &s.BannedUsers, &s.TodayUsers,
		&s.TotalUsage, &s.TodayUsage,
		&s.TotalMemes, &s.UnverifiedMemes, &s.TodayMemes,
	)
	return s, err
}

func (r *StatusRepository) GetUserStats(ctx context.Context, userID int64) (*models.UserStats, error) {
	var s models.UserStats
	err := r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM memes WHERE publisher_user_id = ?1 AND is_verified = 1 AND is_banned = 0),
			(SELECT COUNT(*) FROM memes WHERE publisher_user_id = ?1 AND is_verified = 0 AND is_banned = 0),
			(SELECT COUNT(*) FROM memes WHERE publisher_user_id = ?1 AND created_at >= strftime('%s','now','start of day')),
			(SELECT COUNT(*) FROM meme_usage WHERE user_id = ?1),
			(SELECT COUNT(*) FROM meme_usage WHERE user_id = ?1 AND created_at >= strftime('%s','now','start of day'))
	`, userID).Scan(
		&s.TotalMemes, &s.UnverifiedMemes, &s.TodayMemes,
		&s.TotalUsage, &s.TodayUsage,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// GetUserTodayUsage returns how many memes the user has used since UTC midnight today.
func (r *StatusRepository) GetUserTodayUsage(ctx context.Context, userID int64) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM meme_usage WHERE user_id = ? AND created_at >= strftime('%s','now','start of day')`,
		userID,
	).Scan(&count)
	return count, err
}

func (r *StatusRepository) GetTopPublishers(ctx context.Context, limit int, timestamp *int64) ([]models.PublisherRank, error) {
	whereClause := "m.is_verified = 1 AND m.is_banned = 0 AND u.banned = 0"
	var args []any
	if timestamp != nil {
		whereClause += " AND m.created_at >= ?"
		args = append(args, *timestamp)
	}
	args = append(args, limit)

	query := fmt.Sprintf(`
		SELECT
			m.publisher_user_id,
			COALESCE(u.full_name, ''),
			COUNT(*) AS meme_count,
			ROW_NUMBER() OVER (ORDER BY COUNT(*) DESC) AS rank
		FROM memes m
		JOIN users u ON u.user_id = m.publisher_user_id
		WHERE %s
		GROUP BY m.publisher_user_id, u.full_name
		ORDER BY meme_count DESC
		LIMIT ?
	`, whereClause)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.PublisherRank
	for rows.Next() {
		var p models.PublisherRank
		if err := rows.Scan(&p.UserID, &p.FullName, &p.MemeCount, &p.Rank); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatusRepository) GetPublisherRank(ctx context.Context, publisherUserID int64, timestamp *int64) (*models.PublisherRank, error) {
	whereClause := "m.is_verified = 1 AND m.is_banned = 0 AND u.banned = 0"
	var args []any
	if timestamp != nil {
		whereClause += " AND m.created_at >= ?"
		args = append(args, *timestamp)
	}
	args = append(args, publisherUserID)

	query := fmt.Sprintf(`
		WITH leaderboard AS (
			SELECT
				m.publisher_user_id,
				COUNT(*) AS meme_count,
				ROW_NUMBER() OVER (ORDER BY COUNT(*) DESC) AS rank
			FROM memes m
			JOIN users u ON u.user_id = m.publisher_user_id
			WHERE %s
			GROUP BY m.publisher_user_id
		)
		SELECT publisher_user_id, meme_count, rank
		FROM leaderboard
		WHERE publisher_user_id = ?
	`, whereClause)

	var p models.PublisherRank
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&p.UserID, &p.MemeCount, &p.Rank)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// GetTopUsedMemes returns the top verified, non-banned memes ordered by usage_count descending.
func (r *StatusRepository) GetTopUsedMemes(ctx context.Context, limit int) ([]models.MemeRank, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			m.uuid,
			m.title,
			m.type,
			m.usage_count,
			ROW_NUMBER() OVER (ORDER BY m.usage_count DESC, m.id ASC) AS rank
		FROM memes m
		WHERE m.is_verified = 1 AND m.is_banned = 0 AND m.usage_count > 0
		ORDER BY m.usage_count DESC, m.id ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MemeRank
	for rows.Next() {
		var m models.MemeRank
		if err := rows.Scan(&m.UUID, &m.Title, &m.Type, &m.UsageCount, &m.Rank); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
