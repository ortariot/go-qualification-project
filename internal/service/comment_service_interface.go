package service

import (
	"context"

	"advanced-blog-management-system/internal/model"
)

type CommentServiceInterface interface {
	Create(ctx context.Context, userID, postID int, content string) (*model.Comment, error)
	GetByPost(ctx context.Context, postID, limit, offset int) ([]*model.Comment, int, error)
	ToResponse(ctx context.Context, comment *model.Comment) (*model.CommentResponse, error)
}
