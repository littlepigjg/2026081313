package config

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	store    *Store
	snapshot *SnapshotManager
	logger   *log.Logger
}

func NewHandler(store *Store, snapshot *SnapshotManager) *Handler {
	return &Handler{
		store:    store,
		snapshot: snapshot,
		logger:   log.New(log.Writer(), "[config-handler] ", log.LstdFlags),
	}
}

func (h *Handler) HandleConfigPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	var req CreateConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, NewBadRequestError("invalid JSON: "+err.Error()))
		return
	}

	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	entry, err := h.store.Set(req.Key, req.Tag, req.Value, req.Description)
	if err != nil {
		h.logger.Printf("Error creating config: %v", err)
		writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"key":         entry.Key,
		"tag":         entry.Tag,
		"version":     entry.Version,
		"updated_at":  entry.UpdatedAt,
		"description": entry.Description,
	})
}

func (h *Handler) HandleConfigGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	key := extractKeyFromPath(r.URL.Path, "/config/")
	if key == "" {
		writeError(w, http.StatusBadRequest, NewBadRequestError("key is required"))
		return
	}

	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = DefaultTag
	}

	entry, err := h.store.Get(key, tag)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, NewNotFoundError("config: "+key))
		} else {
			writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		}
		return
	}

	writeJSON(w, http.StatusOK, entry)
}

func (h *Handler) HandleConfigHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	path := r.URL.Path
	key := strings.TrimPrefix(path, "/config/")
	key = strings.TrimSuffix(key, "/history")

	if key == "" {
		writeError(w, http.StatusBadRequest, NewBadRequestError("key is required"))
		return
	}

	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = DefaultTag
	}

	history, err := h.store.GetHistory(key, tag)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, NewNotFoundError("config history: "+key))
		} else {
			writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		}
		return
	}

	writeJSON(w, http.StatusOK, ConfigHistoryResponse{
		History: history,
	})
}

func (h *Handler) HandleConfigDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	adminKey := r.Header.Get(AdminKeyHeader)
	if !h.store.ValidateAdminKey(adminKey) {
		writeError(w, http.StatusUnauthorized, NewUnauthorizedError())
		return
	}

	key := extractKeyFromPath(r.URL.Path, "/config/")
	if key == "" {
		writeError(w, http.StatusBadRequest, NewBadRequestError("key is required"))
		return
	}

	tag := r.URL.Query().Get("tag")

	removed, err := h.store.Delete(key, tag)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, NewNotFoundError("config: "+key))
		} else {
			writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		}
		return
	}

	writeJSON(w, http.StatusOK, DeleteConfigResponse{
		Deleted:         true,
		Key:             key,
		VersionsRemoved: removed,
	})
}

func (h *Handler) HandleConfigsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	tag := r.URL.Query().Get("tag")
	limit := 0
	offset := 0

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if v, err := strconv.Atoi(limitStr); err == nil {
			limit = v
		}
	}

	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if v, err := strconv.Atoi(offsetStr); err == nil {
			offset = v
		}
	}

	entries, total := h.store.List(tag, limit, offset)

	writeJSON(w, http.StatusOK, ConfigListResponse{
		Configs: entries,
		Total:   total,
	})
}

func (h *Handler) HandleSnapshotSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	adminKey := r.Header.Get(AdminKeyHeader)
	if !h.store.ValidateAdminKey(adminKey) {
		writeError(w, http.StatusUnauthorized, NewUnauthorizedError())
		return
	}

	if err := h.snapshot.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":  "success",
		"message": "snapshot saved",
	})
}

func (h *Handler) HandleSnapshotLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	adminKey := r.Header.Get(AdminKeyHeader)
	if !h.store.ValidateAdminKey(adminKey) {
		writeError(w, http.StatusUnauthorized, NewUnauthorizedError())
		return
	}

	if err := h.snapshot.Load(); err != nil {
		writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":  "success",
		"message": "snapshot loaded",
	})
}

func (h *Handler) HandleSnapshotInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	info, err := h.snapshot.Info()
	if err != nil {
		writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, info)
}

func (h *Handler) HandleHealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":  "healthy",
		"service": "config-manager",
		"configs": h.store.Count(),
	})
}

func (h *Handler) HandleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	tags := h.store.GetAllTags()
	tagCounts := make(map[string]int)
	for _, tag := range tags {
		tagCounts[tag] = h.store.CountByTag(tag)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_configs": h.store.Count(),
		"tags":          tags,
		"tag_counts":    tagCounts,
	})
}

func (h *Handler) HandleTrimVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	adminKey := r.Header.Get(AdminKeyHeader)
	if !h.store.ValidateAdminKey(adminKey) {
		writeError(w, http.StatusUnauthorized, NewUnauthorizedError())
		return
	}

	maxVersions := MaxVersions
	if maxStr := r.URL.Query().Get("max"); maxStr != "" {
		if v, err := strconv.Atoi(maxStr); err == nil && v > 0 {
			maxVersions = v
		}
	}

	trimmed := h.store.TrimAllVersions(maxVersions)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":             "success",
		"versions_trimmed":   trimmed,
		"max_versions_kept":  maxVersions,
	})
}

func (h *Handler) HandleConfigUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	key := extractKeyFromPath(r.URL.Path, "/config/")
	if key == "" {
		writeError(w, http.StatusBadRequest, NewBadRequestError("key is required"))
		return
	}

	var req UpdateConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, NewBadRequestError("invalid JSON: "+err.Error()))
		return
	}

	if req.Value == "" {
		writeError(w, http.StatusBadRequest, NewValidationError("value", "value is required"))
		return
	}

	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = DefaultTag
	}

	entry, err := h.store.Set(key, tag, req.Value, req.Description)
	if err != nil {
		writeError(w, http.StatusInternalServerError, NewInternalError(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"key":        entry.Key,
		"tag":        entry.Tag,
		"version":    entry.Version,
		"updated_at": entry.UpdatedAt,
	})
}

func (h *Handler) HandleBatchDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, NewBadRequestError("method not allowed"))
		return
	}

	adminKey := r.Header.Get(AdminKeyHeader)
	if !h.store.ValidateAdminKey(adminKey) {
		writeError(w, http.StatusUnauthorized, NewUnauthorizedError())
		return
	}

	var req struct {
		Keys []string `json:"keys"`
		Tag  string   `json:"tag,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, NewBadRequestError("invalid JSON: "+err.Error()))
		return
	}

	totalRemoved := 0
	results := make([]map[string]interface{}, 0)

	for _, key := range req.Keys {
		removed, err := h.store.Delete(key, req.Tag)
		if err != nil {
			results = append(results, map[string]interface{}{
				"key":   key,
				"status": "error",
				"error": err.Error(),
			})
		} else {
			totalRemoved += removed
			results = append(results, map[string]interface{}{
				"key":              key,
				"status":           "deleted",
				"versions_removed": removed,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_removed": totalRemoved,
		"results":       results,
	})
}

func extractKeyFromPath(path, prefix string) string {
	key := strings.TrimPrefix(path, prefix)
	if idx := strings.Index(key, "/"); idx != -1 {
		key = key[:idx]
	}
	return key
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, err error) {
	if errResp, ok := err.(*ErrorResponse); ok {
		writeJSON(w, status, errResp)
	} else {
		writeJSON(w, status, NewInternalError(err.Error()))
	}
}

func NewHandlerWithDeps(store *Store, snapshot *SnapshotManager, logger *log.Logger) *Handler {
	return &Handler{
		store:    store,
		snapshot: snapshot,
		logger:   logger,
	}
}

func (h *Handler) Logger() *log.Logger {
	return h.logger
}

func (h *Handler) Store() *Store {
	return h.store
}

func (h *Handler) Snapshot() *SnapshotManager {
	return h.snapshot
}

func NewConfigNotFoundError(key string) error {
	return fmt.Errorf("config not found: %s", key)
}

func NewConfigAlreadyExistsError(key string) error {
	return fmt.Errorf("config already exists: %s", key)
}
