package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/nimazerobit/pixelmemebot/internal/models"
	"github.com/nimazerobit/pixelmemebot/internal/search"
)

type MemeRepository struct {
	db      *sql.DB
	writeMu sync.Mutex
}

func NewMemeRepository(db *sql.DB) *MemeRepository {
	return &MemeRepository{db: db}
}

func (r *MemeRepository) Create(ctx context.Context, meme models.Meme) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	searchText := search.NormalizeText(meme.Title)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO memes (uuid, title, file_id, type, publisher_user_id, search_text)
		VALUES (?, ?, ?, ?, ?, ?)
	`, meme.UUID, meme.Title, meme.FileID, meme.Type, meme.PublisherUserID, searchText)
	return err
}

func (r *MemeRepository) GetByUUID(ctx context.Context, uuid string) (*models.Meme, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, uuid, title, file_id, type, publisher_user_id, is_verified, is_banned, review_message_id, review_chat_id, created_at, usage_count
		FROM memes WHERE uuid = ?`, uuid)
	return scanMeme(row)
}

func (r *MemeRepository) GetByFileID(ctx context.Context, fileID string) (*models.Meme, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, uuid, title, file_id, type, publisher_user_id, is_verified, is_banned, review_message_id, review_chat_id, created_at, usage_count
		FROM memes WHERE file_id = ?`, fileID)
	return scanMeme(row)
}

// GetRandomVerified returns a random verified, non-banned meme.
func (r *MemeRepository) GetRandomVerified(ctx context.Context) (*models.Meme, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, uuid, title, file_id, type, publisher_user_id, is_verified, is_banned, review_message_id, review_chat_id, created_at, usage_count
		FROM memes
		WHERE is_verified = 1 AND is_banned = 0
		ORDER BY RANDOM()
		LIMIT 1`)
	return scanMeme(row)
}

func (r *MemeRepository) ExistsByFileID(ctx context.Context, fileID string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM memes WHERE file_id = ? LIMIT 1`, fileID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *MemeRepository) UpdateTitle(ctx context.Context, uuid, newTitle string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE memes SET title = ? WHERE uuid = ?`, newTitle, uuid); err != nil {
		return err
	}
	if err := syncMemeFTSTx(ctx, tx, uuid); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) UpdateTags(ctx context.Context, uuid string, tags []string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM meme_tags WHERE meme_uuid = ?`, uuid); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO meme_tags (meme_uuid, tag) VALUES (?, ?)`, uuid, t); err != nil {
			return err
		}
	}
	if err := syncMemeFTSTx(ctx, tx, uuid); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) UpdateVerification(ctx context.Context, uuid string, isVerified bool) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	val := 0
	if isVerified {
		val = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE memes SET is_verified = ? WHERE uuid = ?`, val, uuid); err != nil {
		return err
	}
	if err := syncMemeFTSTx(ctx, tx, uuid); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) UpdateBanStatus(ctx context.Context, uuid string, isBanned bool) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	val := 0
	if isBanned {
		val = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE memes SET is_banned = ? WHERE uuid = ?`, val, uuid); err != nil {
		return err
	}
	if err := syncMemeFTSTx(ctx, tx, uuid); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) GetAllUnverified(ctx context.Context) ([]models.Meme, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, uuid, title, file_id, type, publisher_user_id, is_verified, is_banned, review_message_id, review_chat_id, created_at, usage_count
		FROM memes WHERE is_verified = 0 AND is_banned = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Meme
	for rows.Next() {
		m, err := scanMeme(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (r *MemeRepository) Delete(ctx context.Context, uuid string) (bool, error) {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM memes WHERE uuid = ?`, uuid)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}

	for _, q := range []string{
		`DELETE FROM meme_tags WHERE meme_uuid = ?`,
		`DELETE FROM meme_votes WHERE meme_uuid = ?`,
		`DELETE FROM meme_usage WHERE meme_uuid = ?`,
		`DELETE FROM memes_fts WHERE uuid = ?`,
		`DELETE FROM memes_fts_trigram WHERE uuid = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, uuid); err != nil {
			return false, err
		}
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *MemeRepository) SetReviewDetails(ctx context.Context, uuid string, chatID, messageID int64) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_, err := r.db.ExecContext(ctx,
		`UPDATE memes SET review_chat_id = ?, review_message_id = ? WHERE uuid = ?`,
		chatID, messageID, uuid,
	)
	return err
}

func (r *MemeRepository) AddTags(ctx context.Context, uuid string, tags []string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, t := range tags {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO meme_tags (meme_uuid, tag) VALUES (?, ?)`, uuid, t); err != nil {
			return err
		}
	}
	if err := syncMemeFTSTx(ctx, tx, uuid); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) GetTags(ctx context.Context, uuid string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT tag FROM meme_tags WHERE meme_uuid = ?`, uuid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (r *MemeRepository) GetTagsMap(ctx context.Context, uuids []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(uuids) == 0 {
		return result, nil
	}
	placeholders := strings.Repeat("?,", len(uuids))
	placeholders = placeholders[:len(placeholders)-1]

	args := make([]any, len(uuids))
	for i, id := range uuids {
		args[i] = id
	}

	query := fmt.Sprintf(
		`SELECT meme_uuid, GROUP_CONCAT(tag, ', ') AS tags FROM meme_tags WHERE meme_uuid IN (%s) GROUP BY meme_uuid`,
		placeholders,
	)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var uuid string
		var tags sql.NullString
		if err := rows.Scan(&uuid, &tags); err != nil {
			return nil, err
		}
		result[uuid] = tags.String
	}
	return result, rows.Err()
}

func (r *MemeRepository) UpsertVote(ctx context.Context, uuid string, userID int64, vote int) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO meme_votes (meme_uuid, user_id, vote) VALUES (?, ?, ?)
		ON CONFLICT(meme_uuid, user_id) DO UPDATE SET vote = excluded.vote
	`, uuid, userID, vote)
	return err
}

func (r *MemeRepository) GetVoteStats(ctx context.Context, uuid string) (models.VoteStats, error) {
	var likes, dislikes sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT
			SUM(CASE WHEN vote = 1 THEN 1 ELSE 0 END),
			SUM(CASE WHEN vote = -1 THEN 1 ELSE 0 END)
		FROM meme_votes WHERE meme_uuid = ?
	`, uuid).Scan(&likes, &dislikes)
	if err != nil {
		return models.VoteStats{}, err
	}
	return models.VoteStats{
		Likes:    int(likes.Int64),
		Dislikes: int(dislikes.Int64),
	}, nil
}

func (r *MemeRepository) GetUserVote(ctx context.Context, uuid string, userID int64) (*int, error) {
	var vote int
	err := r.db.QueryRowContext(ctx,
		`SELECT vote FROM meme_votes WHERE meme_uuid = ? AND user_id = ?`,
		uuid, userID,
	).Scan(&vote)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &vote, nil
}

func (r *MemeRepository) LogUsage(ctx context.Context, uuid string, userID int64, queryText string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO meme_usage (meme_uuid, user_id, query_text) VALUES (?, ?, ?)`,
		uuid, userID, queryText,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE memes SET usage_count = usage_count + 1 WHERE uuid = ?`,
		uuid,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MemeRepository) GetAllVerifiedForIndex(ctx context.Context) ([]models.InlineMeme, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.uuid, m.file_id, m.title, m.type, m.created_at, m.usage_count,
			COALESCE(GROUP_CONCAT(mt.tag, ', '), '') AS tags
		FROM memes m
		LEFT JOIN meme_tags mt ON mt.meme_uuid = m.uuid
		WHERE m.is_verified = 1 AND m.is_banned = 0
		GROUP BY m.uuid, m.file_id, m.title, m.type, m.created_at, m.usage_count
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.InlineMeme
	for rows.Next() {
		var m models.InlineMeme
		if err := rows.Scan(&m.UUID, &m.FileID, &m.Title, &m.Type, &m.CreatedAt, &m.UsageCount, &m.Tags); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MemeRepository) GetUserRecentUsage(ctx context.Context, userID int64) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT meme_uuid, MAX(created_at)
		FROM meme_usage
		WHERE user_id = ?
		GROUP BY meme_uuid
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	recent := make(map[string]int64)
	for rows.Next() {
		var uuid string
		var ts int64
		if err := rows.Scan(&uuid, &ts); err != nil {
			return nil, err
		}
		recent[uuid] = ts
	}
	return recent, rows.Err()
}

func (r *MemeRepository) SearchInline(ctx context.Context, userID int64, query string, limit, offset int) ([]models.InlineMeme, error) {
	keywords := strings.Fields(strings.TrimSpace(query))

	var sb strings.Builder
	sb.Grow(512)
	sb.WriteString(`
		WITH user_recent AS (
			SELECT meme_uuid, MAX(created_at) AS last_used_ts
			FROM meme_usage
			WHERE user_id = ?
			GROUP BY meme_uuid
		)
		SELECT
			m.uuid, m.file_id, m.title, m.type, m.created_at, ur.last_used_ts
		FROM memes m
		LEFT JOIN user_recent ur ON ur.meme_uuid = m.uuid
		WHERE m.is_verified = 1 AND m.is_banned = 0
	`)

	args := make([]any, 0, 3+len(keywords)*2)
	args = append(args, userID)
	for _, word := range keywords {
		pattern := "%" + word + "%"
		sb.WriteString(`
			AND (
				m.title LIKE ?
				OR EXISTS (
					SELECT 1 FROM meme_tags mt
					WHERE mt.meme_uuid = m.uuid AND mt.tag LIKE ?
				)
			)
		`)
		args = append(args, pattern, pattern)
	}

	sb.WriteString(`
		ORDER BY ur.last_used_ts DESC NULLS LAST, m.created_at DESC
		LIMIT ? OFFSET ?
	`)
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	capHint := limit
	if capHint <= 0 || capHint > 64 {
		capHint = 50
	}
	memes := make([]models.InlineMeme, 0, capHint)
	for rows.Next() {
		var m models.InlineMeme
		var lastUsed sql.NullInt64
		if err := rows.Scan(&m.UUID, &m.FileID, &m.Title, &m.Type, &m.CreatedAt, &lastUsed); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			v := lastUsed.Int64
			m.LastUsedTS = &v
		}
		memes = append(memes, m)
	}
	return memes, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMeme(s rowScanner) (*models.Meme, error) {
	var m models.Meme
	var isVerified, isBanned int
	var reviewMsgID, reviewChatID sql.NullInt64

	err := s.Scan(
		&m.ID, &m.UUID, &m.Title, &m.FileID, &m.Type, &m.PublisherUserID,
		&isVerified, &isBanned, &reviewMsgID, &reviewChatID, &m.CreatedAt, &m.UsageCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.IsVerified = isVerified != 0
	m.IsBanned = isBanned != 0
	if reviewMsgID.Valid {
		v := reviewMsgID.Int64
		m.ReviewMessageID = &v
	}
	if reviewChatID.Valid {
		v := reviewChatID.Int64
		m.ReviewChatID = &v
	}
	return &m, nil
}

func syncMemeFTSTx(ctx context.Context, tx *sql.Tx, uuid string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM memes_fts WHERE uuid = ?`, uuid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memes_fts_trigram WHERE uuid = ?`, uuid); err != nil {
		return err
	}

	var title string
	var isVerified, isBanned int
	err := tx.QueryRowContext(ctx, `SELECT title, is_verified, is_banned FROM memes WHERE uuid = ?`, uuid).Scan(&title, &isVerified, &isBanned)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `SELECT tag FROM meme_tags WHERE meme_uuid = ?`, uuid)
	if err != nil {
		return err
	}
	var tags []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return err
		}
		tags = append(tags, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	tagsJoined := strings.Join(tags, " ")
	searchText := search.NormalizeText(title + " " + tagsJoined)
	if _, err := tx.ExecContext(ctx, `UPDATE memes SET search_text = ? WHERE uuid = ?`, searchText, uuid); err != nil {
		return err
	}

	if isVerified != 1 || isBanned != 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO memes_fts (uuid, title, tags, search_text) VALUES (?, ?, ?, ?)`,
		uuid, search.NormalizeText(title), search.NormalizeText(tagsJoined), searchText,
	); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO memes_fts_trigram (uuid, search_text) VALUES (?, ?)`,
		uuid, searchText,
	)
	return err
}
