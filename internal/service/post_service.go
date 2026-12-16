package service

import (
	"context"
	"fmt"

	"advanced-blog-management-system/internal/errors/apperrors"
	"advanced-blog-management-system/internal/model"
	"advanced-blog-management-system/internal/repository"
)

type PostService struct {
	postRepo repository.PostRepository
	userRepo repository.UserRepository
}

func NewPostService(postRepo repository.PostRepository, userRepo repository.UserRepository) *PostService {
	return &PostService{
		postRepo: postRepo,
		userRepo: userRepo,
	}
}

func (s *PostService) Create(ctx context.Context, userID int, req *model.PostCreateRequest) (*model.Post, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if userID <= 0 {
		return nil, apperrors.ErrUnauthorized
	}

	post := &model.Post{Title: req.Title, Content: req.Content, AuthorID: userID}
	if err := s.postRepo.Create(ctx, post); err != nil {
		return nil, err
	}
	return post, nil
}

func (s *PostService) GetByID(ctx context.Context, id int, requestorID int) (*model.Post, error) {
	if id <= 0 {
		return nil, apperrors.ErrInvalidPostID
	}
	post, err := s.postRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get post: %w", err)
	}
	if post == nil {
		return nil, apperrors.ErrPostNotFound
	}
	return post, nil
}

func (s *PostService) GetAll(ctx context.Context, limit, offset int) ([]*model.Post, int, error) {
	limit, offset = normalizePagination(limit, offset)

	posts, err := s.postRepo.GetAll(ctx, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.postRepo.GetTotalCount(ctx)
	if err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

func (s *PostService) GetByAuthor(ctx context.Context, authorID int, limit, offset int) ([]*model.Post, int, error) {
	limit, offset = normalizePagination(limit, offset)

	author, err := s.userRepo.GetByID(ctx, authorID)
	if err != nil {
		return nil, 0, fmt.Errorf("get author: %w", err)
	}
	if author == nil {
		return nil, 0, apperrors.ErrUserNotFound
	}

	posts, err := s.postRepo.GetByAuthorID(ctx, authorID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.postRepo.GetTotalCountByAuthorID(ctx, authorID)
	if err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

func (s *PostService) ToResponse(ctx context.Context, post *model.Post) (*model.PostResponse, error) {
	author, err := s.userRepo.GetByID(ctx, post.AuthorID)
	if err != nil {
		return nil, fmt.Errorf("get post author: %w", err)
	}
	if author == nil {
		return nil, apperrors.ErrUserNotFound
	}
	return &model.PostResponse{
		ID:        post.ID,
		Title:     post.Title,
		Content:   post.Content,
		AuthorID:  post.AuthorID,
		Author:    author.ToResponse(),
		CreatedAt: post.CreatedAt,
	}, nil
}
