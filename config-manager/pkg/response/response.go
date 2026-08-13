package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type APIResponse struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data,omitempty"`
	Error     *ErrorInfo  `json:"error,omitempty"`
	Message   string      `json:"message,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
	RequestID string      `json:"request_id,omitempty"`
}

type ErrorInfo struct {
	Code    int    `json:"code"`
	Type    string `json:"type"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

type PaginatedResponse struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data"`
	Total     int         `json:"total"`
	Page      int         `json:"page"`
	PageSize  int         `json:"page_size"`
	HasMore   bool        `json:"has_more"`
	Timestamp time.Time   `json:"timestamp"`
}

type HealthResponse struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Uptime    string    `json:"uptime"`
}

type StatsResponse struct {
	Service      string    `json:"service"`
	TotalConfigs int       `json:"total_configs"`
	Tags         []string  `json:"tags"`
	Uptime       string    `json:"uptime"`
	Timestamp    time.Time `json:"timestamp"`
}

func NewSuccessResponse(data interface{}) APIResponse {
	return APIResponse{
		Success:   true,
		Data:      data,
		Timestamp: time.Now(),
	}
}

func NewSuccessResponseWithMessage(data interface{}, message string) APIResponse {
	return APIResponse{
		Success:   true,
		Data:      data,
		Message:   message,
		Timestamp: time.Now(),
	}
}

func NewErrorResponse(code int, errType, message string) APIResponse {
	return APIResponse{
		Success: false,
		Error: &ErrorInfo{
			Code:    code,
			Type:    errType,
			Message: message,
		},
		Timestamp: time.Now(),
	}
}

func NewErrorResponseWithDetail(code int, errType, message, detail string) APIResponse {
	return APIResponse{
		Success: false,
		Error: &ErrorInfo{
			Code:    code,
			Type:    errType,
			Message: message,
			Detail:  detail,
		},
		Timestamp: time.Now(),
	}
}

func NewPaginatedResponse(data interface{}, total, page, pageSize int) PaginatedResponse {
	hasMore := (page * pageSize) < total
	if pageSize <= 0 {
		pageSize = 10
	}
	return PaginatedResponse{
		Success:  true,
		Data:     data,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		HasMore:  hasMore,
		Timestamp: time.Now(),
	}
}

func NewHealthResponse(service, version string, uptime time.Duration) HealthResponse {
	return HealthResponse{
		Status:    "healthy",
		Service:   service,
		Version:   version,
		Timestamp: time.Now(),
		Uptime:    formatDuration(uptime),
	}
}

func NewStatsResponse(service string, totalConfigs int, tags []string, uptime time.Duration) StatsResponse {
	return StatsResponse{
		Service:      service,
		TotalConfigs: totalConfigs,
		Tags:         tags,
		Uptime:       formatDuration(uptime),
		Timestamp:    time.Now(),
	}
}

func WriteJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, `{"error":"encode_error"}`, http.StatusInternalServerError)
	}
}

func WriteSuccess(w http.ResponseWriter, data interface{}) {
	resp := NewSuccessResponse(data)
	WriteJSON(w, http.StatusOK, resp)
}

func WriteSuccessWithMessage(w http.ResponseWriter, data interface{}, message string) {
	resp := NewSuccessResponseWithMessage(data, message)
	WriteJSON(w, http.StatusOK, resp)
}

func WriteError(w http.ResponseWriter, status int, errType, message string) {
	resp := NewErrorResponse(status, errType, message)
	WriteJSON(w, status, resp)
}

func WriteErrorWithDetail(w http.ResponseWriter, status int, errType, message, detail string) {
	resp := NewErrorResponseWithDetail(status, errType, message, detail)
	WriteJSON(w, status, resp)
}

func WriteNotFound(w http.ResponseWriter, resource string) {
	resp := NewErrorResponse(http.StatusNotFound, "not_found", fmt.Sprintf("%s not found", resource))
	WriteJSON(w, http.StatusNotFound, resp)
}

func WriteBadRequest(w http.ResponseWriter, message string) {
	resp := NewErrorResponse(http.StatusBadRequest, "bad_request", message)
	WriteJSON(w, http.StatusBadRequest, resp)
}

func WriteUnauthorized(w http.ResponseWriter, message string) {
	resp := NewErrorResponse(http.StatusUnauthorized, "unauthorized", message)
	WriteJSON(w, http.StatusUnauthorized, resp)
}

func WriteForbidden(w http.ResponseWriter, message string) {
	resp := NewErrorResponse(http.StatusForbidden, "forbidden", message)
	WriteJSON(w, http.StatusForbidden, resp)
}

func WriteInternalError(w http.ResponseWriter, message string) {
	resp := NewErrorResponse(http.StatusInternalServerError, "internal_error", message)
	WriteJSON(w, http.StatusInternalServerError, resp)
}

func WriteMethodNotAllowed(w http.ResponseWriter, allowedMethods ...string) {
	message := "method not allowed"
	if len(allowedMethods) > 0 {
		message = fmt.Sprintf("method not allowed, allowed: %s", strings.Join(allowedMethods, ", "))
	}
	resp := NewErrorResponse(http.StatusMethodNotAllowed, "method_not_allowed", message)
	WriteJSON(w, http.StatusMethodNotAllowed, resp)
}

func WriteTooManyRequests(w http.ResponseWriter) {
	resp := NewErrorResponse(http.StatusTooManyRequests, "rate_limit_exceeded", "too many requests")
	WriteJSON(w, http.StatusTooManyRequests, resp)
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		minutes := int(d.Minutes())
		seconds := int(d.Seconds()) % 60
		return fmt.Sprintf("%dm%ds", minutes, seconds)
	}
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh%dm", hours, minutes)
}

type ResponseBuilder struct {
	data      interface{}
	err       *ErrorInfo
	success   bool
	message   string
	requestID string
}

func NewResponseBuilder() *ResponseBuilder {
	return &ResponseBuilder{
		success: true,
	}
}

func (rb *ResponseBuilder) WithData(data interface{}) *ResponseBuilder {
	rb.data = data
	return rb
}

func (rb *ResponseBuilder) WithMessage(message string) *ResponseBuilder {
	rb.message = message
	return rb
}

func (rb *ResponseBuilder) WithError(code int, errType, message string) *ResponseBuilder {
	rb.success = false
	rb.err = &ErrorInfo{
		Code:    code,
		Type:    errType,
		Message: message,
	}
	return rb
}

func (rb *ResponseBuilder) WithRequestID(id string) *ResponseBuilder {
	rb.requestID = id
	return rb
}

func (rb *ResponseBuilder) Build() APIResponse {
	return APIResponse{
		Success:   rb.success,
		Data:      rb.data,
		Error:     rb.err,
		Message:   rb.message,
		RequestID: rb.requestID,
		Timestamp: time.Now(),
	}
}

func (rb *ResponseBuilder) Write(w http.ResponseWriter, status int) {
	WriteJSON(w, status, rb.Build())
}

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func NewValidationError(field, message string) ValidationError {
	return ValidationError{
		Field:   field,
		Message: message,
	}
}

type ValidationErrors []ValidationError

func (ve ValidationErrors) Error() string {
	if len(ve) == 0 {
		return ""
	}
	var messages []string
	for _, e := range ve {
		messages = append(messages, fmt.Sprintf("%s: %s", e.Field, e.Message))
	}
	return strings.Join(messages, "; ")
}

func WriteValidationError(w http.ResponseWriter, errors ValidationErrors) {
	resp := NewErrorResponse(http.StatusBadRequest, "validation_error", errors.Error())
	resp.Data = errors
	WriteJSON(w, http.StatusBadRequest, resp)
}
