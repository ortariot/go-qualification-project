package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"advanced-blog-management-system/internal/logger"
	"advanced-blog-management-system/internal/model"
	"advanced-blog-management-system/internal/service"
)

type PostHandler struct {
	postService service.PostServiceInterface
	eventLogger *logger.EventLogger
}

func NewPostHandler(postService service.PostServiceInterface, eventLogger *logger.EventLogger) *PostHandler {
	return &PostHandler{
		postService: postService,
		eventLogger: eventLogger,
	}
}

func (h *PostHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.PostCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	userID := userIDFromRequest(r)
	post, err := h.postService.Create(r.Context(), userID, &req)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	h.eventLogger.LogEvent(fmt.Sprintf("user %d created post %d", userID, post.ID))

	h.writePost(w, r, post, http.StatusCreated)
}

func (h *PostHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	postID, ok := postIDFromURL(w, r)
	if !ok {
		return
	}

	post, err := h.postService.GetByID(r.Context(), postID, userIDFromRequest(r))
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	h.writePost(w, r, post, http.StatusOK)
}

func (h *PostHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r.URL.Query())
	if err != nil {
		WriteError(w, err.Error(), http.StatusBadRequest)
		return
	}

	posts, total, err := h.postService.GetAll(r.Context(), limit, offset)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	h.writePostsList(w, r, posts, total, limit, offset)
}

func (h *PostHandler) GetByAuthor(w http.ResponseWriter, r *http.Request) {
	authorID, err := strconv.Atoi(chi.URLParam(r, "authorID"))
	if err != nil || authorID <= 0 {
		WriteError(w, "invalid author id", http.StatusBadRequest)
		return
	}
	limit, offset, err := parsePagination(r.URL.Query())
	if err != nil {
		WriteError(w, err.Error(), http.StatusBadRequest)
		return
	}

	posts, total, err := h.postService.GetByAuthor(r.Context(), authorID, limit, offset)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	h.writePostsList(w, r, posts, total, limit, offset)
}

func (h *PostHandler) writePost(w http.ResponseWriter, r *http.Request, post *model.Post, statusCode int) {
	resp, err := h.postService.ToResponse(r.Context(), post)
	if err != nil {
		HandleServiceError(w, err)
		return
	}
	WriteJSON(w, resp, statusCode)
}

func (h *PostHandler) writePostsList(w http.ResponseWriter, r *http.Request, posts []*model.Post, total, limit, offset int) {
	items := make([]*model.PostResponse, 0, len(posts))
	for _, post := range posts {
		resp, err := h.postService.ToResponse(r.Context(), post)
		if err != nil {
			HandleServiceError(w, err)
			return
		}
		items = append(items, resp)
	}
	WriteJSON(w, model.PostsListResponse{
		Posts: items, Total: total, Limit: limit, Offset: offset,
	}, http.StatusOK)
}
