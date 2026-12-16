package database

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

type UserRepository struct {
	db      *sql.DB
	writeMu sync.Mutex
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Get(ctx context.Context, userID int64) (*models.User, error) {
	var u models.User
	var fullName sql.NullString
	var bannedInt int
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id, full_name, banned, created_at FROM users WHERE user_id = ?`,
		userID,
	).Scan(&u.UserID, &fullName, &bannedInt, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.FullName = fullName.String
	u.Banned = bannedInt != 0
	return &u, nil
}

func (r *UserRepository) GetUserCount(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (r *UserRepository) GetAllUserIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT user_id FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *UserRepository) GetUsersPage(ctx context.Context, limit, offset int) ([]models.User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id, full_name, banned, created_at FROM users ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		var u models.User
		var fullName sql.NullString
		var bannedInt int
		if err := rows.Scan(&u.UserID, &fullName, &bannedInt, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.FullName = fullName.String
		u.Banned = bannedInt != 0
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *UserRepository) Upsert(ctx context.Context, userID int64, fullName string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO users(user_id, full_name) VALUES (?, ?)
		ON CONFLICT(user_id) DO UPDATE SET full_name = excluded.full_name
	`, userID, fullName)
	return err
}

func (r *UserRepository) SetBanStatus(ctx context.Context, userID int64, isBanned bool) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	val := 0
	if isBanned {
		val = 1
	}
	_, err := r.db.ExecContext(ctx, `UPDATE users SET banned = ? WHERE user_id = ?`, val, userID)
	return err
}

func (r *UserRepository) UnbanAll(ctx context.Context) (int64, error) {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	res, err := r.db.ExecContext(ctx, `UPDATE users SET banned = 0 WHERE banned = 1`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
