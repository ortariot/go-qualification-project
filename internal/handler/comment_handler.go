package handler

import (
	"encoding/json"
	"fmt"
	"net/http"

	"advanced-blog-management-system/internal/logger"
	"advanced-blog-management-system/internal/model"
	"advanced-blog-management-system/internal/service"
)

type CommentHandler struct {
	commentService service.CommentServiceInterface
	eventLogger    *logger.EventLogger
}

func NewCommentHandler(commentService service.CommentServiceInterface, eventLogger *logger.EventLogger) *CommentHandler {
	return &CommentHandler{
		commentService: commentService,
		eventLogger:    eventLogger,
	}
}

func (h *CommentHandler) Create(w http.ResponseWriter, r *http.Request) {
	postID, ok := postIDFromURL(w, r)
	if !ok {
		return
	}

	var req model.CommentCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	userID := userIDFromRequest(r)
	comment, err := h.commentService.Create(r.Context(), userID, postID, req.Content)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	h.eventLogger.LogEvent(fmt.Sprintf("user %d created comment %d", userID, comment.ID))

	resp, err := h.commentService.ToResponse(r.Context(), comment)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	WriteJSON(w, resp, http.StatusCreated)
}

// GetByPost обрабатывает GET /posts/{id}/comments?limit=10&offset=0.
func (h *CommentHandler) GetByPost(w http.ResponseWriter, r *http.Request) {
	postID, ok := postIDFromURL(w, r)
	if !ok {
		return
	}
	limit, offset, err := parsePagination(r.URL.Query())
	if err != nil {
		WriteError(w, err.Error(), http.StatusBadRequest)
		return
	}

	comments, total, err := h.commentService.GetByPost(r.Context(), postID, limit, offset)
	if err != nil {
		HandleServiceError(w, err)
		return
	}

	items := make([]*model.CommentResponse, 0, len(comments))
	for _, comment := range comments {
		resp, err := h.commentService.ToResponse(r.Context(), comment)
		if err != nil {
			HandleServiceError(w, err)
			return
		}
		items = append(items, resp)
	}
	WriteJSON(w, model.CommentsListResponse{
		Comments: items, Total: total, Limit: limit, Offset: offset,
	}, http.StatusOK)
}
