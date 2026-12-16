package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"advanced-blog-management-system/internal/model"
)

type CommentRepo struct {
	db *sql.DB
}

func NewCommentRepo(db *sql.DB) *CommentRepo {
	return &CommentRepo{db: db}
}

func (r *CommentRepo) Create(ctx context.Context, comment *model.Comment) error {
	now := time.Now()
	comment.CreatedAt, comment.UpdatedAt = now, now

	err := r.db.QueryRowContext(ctx,
		`INSERT INTO comments (content, post_id, author_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		comment.Content, comment.PostID, comment.AuthorID, now, now,
	).Scan(&comment.ID)
	if err != nil {
		return fmt.Errorf("insert comment: %w", err)
	}
	return nil
}

func (r *CommentRepo) GetByID(ctx context.Context, id int) (*model.Comment, error) {
	comment := &model.Comment{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, content, post_id, author_id, created_at, updated_at
		 FROM comments WHERE id = $1`, id,
	).Scan(&comment.ID, &comment.Content, &comment.PostID, &comment.AuthorID,
		&comment.CreatedAt, &comment.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query comment %d: %w", id, err)
	}
	return comment, nil
}

func (r *CommentRepo) GetByPostID(ctx context.Context, postID int, limit, offset int) ([]*model.Comment, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, content, post_id, author_id, created_at, updated_at
		 FROM comments WHERE post_id = $1
		 ORDER BY created_at ASC, id ASC LIMIT $2 OFFSET $3`,
		postID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query comments of post %d: %w", postID, err)
	}
	defer rows.Close()

	comments := make([]*model.Comment, 0)
	for rows.Next() {
		comment := &model.Comment{}
		if err := rows.Scan(&comment.ID, &comment.Content, &comment.PostID, &comment.AuthorID,
			&comment.CreatedAt, &comment.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		comments = append(comments, comment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate comments: %w", err)
	}
	return comments, nil
}

func (r *CommentRepo) GetCountByPostID(ctx context.Context, postID int) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM comments WHERE post_id = $1`, postID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count comments of post %d: %w", postID, err)
	}
	return count, nil
}
