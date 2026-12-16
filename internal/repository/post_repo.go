package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"advanced-blog-management-system/internal/model"
)

type PostRepo struct {
	db *sql.DB
}

func NewPostRepo(db *sql.DB) *PostRepo {
	return &PostRepo{db: db}
}

func (r *PostRepo) Create(ctx context.Context, post *model.Post) error {
	post.CreatedAt = time.Now()

	err := r.db.QueryRowContext(ctx,
		`INSERT INTO posts (title, content, author_id, created_at)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		post.Title, post.Content, post.AuthorID, post.CreatedAt,
	).Scan(&post.ID)
	if err != nil {
		return fmt.Errorf("insert post: %w", err)
	}
	return nil
}

func (r *PostRepo) GetByID(ctx context.Context, id int) (*model.Post, error) {
	post := &model.Post{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, title, content, author_id, created_at FROM posts WHERE id = $1`, id,
	).Scan(&post.ID, &post.Title, &post.Content, &post.AuthorID, &post.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query post %d: %w", id, err)
	}
	return post, nil
}

func (r *PostRepo) GetAll(ctx context.Context, limit, offset int) ([]*model.Post, error) {
	return r.list(ctx,
		`SELECT id, title, content, author_id, created_at FROM posts
		 ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit, offset)
}

func (r *PostRepo) GetByAuthorID(ctx context.Context, authorID int, limit, offset int) ([]*model.Post, error) {
	return r.list(ctx,
		`SELECT id, title, content, author_id, created_at FROM posts
		 WHERE author_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`,
		authorID, limit, offset)
}

func (r *PostRepo) GetTotalCount(ctx context.Context) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count posts: %w", err)
	}
	return count, nil
}

func (r *PostRepo) GetTotalCountByAuthorID(ctx context.Context, authorID int) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM posts WHERE author_id = $1`, authorID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count posts of author %d: %w", authorID, err)
	}
	return count, nil
}

func (r *PostRepo) Exists(ctx context.Context, id int) (bool, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM posts WHERE id = $1)`, id,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check post %d exists: %w", id, err)
	}
	return exists, nil
}

func (r *PostRepo) list(ctx context.Context, query string, args ...any) ([]*model.Post, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query posts: %w", err)
	}
	defer rows.Close()

	posts := make([]*model.Post, 0)
	for rows.Next() {
		post := &model.Post{}
		if err := rows.Scan(&post.ID, &post.Title, &post.Content, &post.AuthorID, &post.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan post: %w", err)
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate posts: %w", err)
	}
	return posts, nil
}
