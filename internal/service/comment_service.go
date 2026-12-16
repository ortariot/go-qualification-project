package service

import (
	"context"
	"fmt"
	"strings"

	"advanced-blog-management-system/internal/errors/apperrors"
	"advanced-blog-management-system/internal/model"
	"advanced-blog-management-system/internal/repository"
)

const maxCommentContentLength = 1000

type CommentService struct {
	repo     repository.CommentRepository
	postRepo repository.PostRepository
	userRepo repository.UserRepository
}

func NewCommentService(
	repo repository.CommentRepository,
	postRepo repository.PostRepository,
	userRepo repository.UserRepository,
) *CommentService {
	return &CommentService{
		repo:     repo,
		postRepo: postRepo,
		userRepo: userRepo,
	}
}

func (s *CommentService) Create(ctx context.Context, userID, postID int, content string) (*model.Comment, error) {
	if postID <= 0 {
		return nil, apperrors.ErrInvalidPostID
	}
	content = strings.TrimSpace(content)
	if content == "" || len(content) > maxCommentContentLength {
		return nil, apperrors.ErrInvalidContent
	}

	exists, err := s.postRepo.Exists(ctx, postID)
	if err != nil {
		return nil, fmt.Errorf("check post exists: %w", err)
	}
	if !exists {
		return nil, apperrors.ErrPostNotFound
	}

	comment := &model.Comment{Content: content, PostID: postID, AuthorID: userID}
	if err := s.repo.Create(ctx, comment); err != nil {
		return nil, err
	}
	return comment, nil
}

func (s *CommentService) GetByPost(ctx context.Context, postID int, limit, offset int) ([]*model.Comment, int, error) {
	if postID <= 0 {
		return nil, 0, apperrors.ErrInvalidPostID
	}
	limit, offset = normalizePagination(limit, offset)

	exists, err := s.postRepo.Exists(ctx, postID)
	if err != nil {
		return nil, 0, fmt.Errorf("check post exists: %w", err)
	}
	if !exists {
		return nil, 0, apperrors.ErrPostNotFound
	}

	comments, err := s.repo.GetByPostID(ctx, postID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.repo.GetCountByPostID(ctx, postID)
	if err != nil {
		return nil, 0, err
	}
	return comments, total, nil
}

func (s *CommentService) ToResponse(ctx context.Context, comment *model.Comment) (*model.CommentResponse, error) {
	author, err := s.userRepo.GetByID(ctx, comment.AuthorID)
	if err != nil {
		return nil, fmt.Errorf("get comment author: %w", err)
	}
	if author == nil {
		return nil, apperrors.ErrUserNotFound
	}
	return &model.CommentResponse{
		ID:        comment.ID,
		Content:   comment.Content,
		PostID:    comment.PostID,
		AuthorID:  comment.AuthorID,
		Author:    author.ToResponse(),
		CreatedAt: comment.CreatedAt,
		UpdatedAt: comment.UpdatedAt,
	}, nil
}
