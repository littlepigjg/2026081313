package config

import (
	"fmt"
	"strings"
	"time"
)

type ConfigErrorType string

const (
	ErrorTypeValidation   ConfigErrorType = "validation_error"
	ErrorTypeNotFound     ConfigErrorType = "not_found"
	ErrorTypeInternal     ConfigErrorType = "internal_error"
	ErrorTypeUnauthorized ConfigErrorType = "unauthorized"
	ErrorTypeBadRequest   ConfigErrorType = "bad_request"
	ErrorTypeConflict     ConfigErrorType = "conflict"
	ErrorTypeRateLimit    ConfigErrorType = "rate_limit_exceeded"
	ErrorTypeTimeout      ConfigErrorType = "timeout"
	ErrorTypeNotAllowed   ConfigErrorType = "method_not_allowed"
)

type ConfigError struct {
	Type      ConfigErrorType `json:"type"`
	Message   string          `json:"message"`
	Code      int             `json:"code"`
	Field     string          `json:"field,omitempty"`
	Detail    string          `json:"detail,omitempty"`
	Timestamp time.Time       `json:"timestamp"`
}

func (e *ConfigError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: %s", e.Field, e.Message)
	}
	return e.Message
}

func NewConfigError(errType ConfigErrorType, message string, code int) *ConfigError {
	return &ConfigError{
		Type:      errType,
		Message:   message,
		Code:      code,
		Timestamp: time.Now(),
	}
}

func NewFieldError(field, message string) *ConfigError {
	return &ConfigError{
		Type:      ErrorTypeValidation,
		Message:   message,
		Code:      400,
		Field:     field,
		Timestamp: time.Now(),
	}
}

func NewNotFoundErrorWithDetail(resource, detail string) *ConfigError {
	return &ConfigError{
		Type:      ErrorTypeNotFound,
		Message:   resource + " not found",
		Code:      404,
		Detail:    detail,
		Timestamp: time.Now(),
	}
}

type ConfigErrorList struct {
	Errors []*ConfigError `json:"errors"`
}

func NewConfigErrorList() *ConfigErrorList {
	return &ConfigErrorList{
		Errors: make([]*ConfigError, 0),
	}
}

func (el *ConfigErrorList) Add(err *ConfigError) {
	el.Errors = append(el.Errors, err)
}

func (el *ConfigErrorList) HasErrors() bool {
	return len(el.Errors) > 0
}

func (el *ConfigErrorList) Error() string {
	var messages []string
	for _, e := range el.Errors {
		messages = append(messages, e.Error())
	}
	return strings.Join(messages, "; ")
}

func (el *ConfigErrorList) First() *ConfigError {
	if len(el.Errors) > 0 {
		return el.Errors[0]
	}
	return nil
}

type ConfigValidationError struct {
	FieldErrors map[string]string `json:"field_errors"`
	Message     string            `json:"message"`
}

func NewConfigValidationError() *ConfigValidationError {
	return &ConfigValidationError{
		FieldErrors: make(map[string]string),
		Message:     "validation failed",
	}
}

func (ve *ConfigValidationError) AddFieldError(field, message string) {
	ve.FieldErrors[field] = message
}

func (ve *ConfigValidationError) HasErrors() bool {
	return len(ve.FieldErrors) > 0
}

func (ve *ConfigValidationError) Error() string {
	var parts []string
	for field, msg := range ve.FieldErrors {
		parts = append(parts, fmt.Sprintf("%s: %s", field, msg))
	}
	if len(parts) == 0 {
		return ""
	}
	return ve.Message + ": " + strings.Join(parts, "; ")
}

func (ve *ConfigValidationError) ToErrorResponse() *ErrorResponse {
	return &ErrorResponse{
		ErrType: "validation_error",
		Message: ve.Error(),
		Code:    400,
	}
}

type ConfigErrorHandler struct {
	logger          ErrorLogger
	onError         func(error)
	continueOnError bool
}

type ErrorLogger interface {
	LogError(err error)
	LogWarning(msg string)
}

func NewConfigErrorHandler(logger ErrorLogger) *ConfigErrorHandler {
	return &ConfigErrorHandler{
		logger:          logger,
		continueOnError: false,
	}
}

func (eh *ConfigErrorHandler) Handle(err error) {
	if err == nil {
		return
	}

	if eh.logger != nil {
		eh.logger.LogError(err)
	}

	if eh.onError != nil {
		eh.onError(err)
	}
}

func (eh *ConfigErrorHandler) SetOnError(fn func(error)) {
	eh.onError = fn
}

func (eh *ConfigErrorHandler) SetContinueOnError(shouldContinue bool) {
	eh.continueOnError = shouldContinue
}

type DefaultErrorLogger struct {
	prefix string
}

func NewDefaultErrorLogger(prefix string) *DefaultErrorLogger {
	return &DefaultErrorLogger{prefix: prefix}
}

func (dl *DefaultErrorLogger) LogError(err error) {
	fmt.Printf("[%s] ERROR: %v\n", dl.prefix, err)
}

func (dl *DefaultErrorLogger) LogWarning(msg string) {
	fmt.Printf("[%s] WARNING: %s\n", dl.prefix, msg)
}

func IsNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if ce, ok := err.(*ConfigError); ok {
		return ce.Type == ErrorTypeNotFound
	}
	return strings.Contains(err.Error(), "not found")
}

func IsValidationError(err error) bool {
	if err == nil {
		return false
	}
	if ce, ok := err.(*ConfigError); ok {
		return ce.Type == ErrorTypeValidation
	}
	if ce, ok := err.(*ErrorResponse); ok {
		return ce.ErrType == "validation_error"
	}
	return false
}

func IsUnauthorizedError(err error) bool {
	if err == nil {
		return false
	}
	if ce, ok := err.(*ConfigError); ok {
		return ce.Type == ErrorTypeUnauthorized
	}
	if ce, ok := err.(*ErrorResponse); ok {
		return ce.ErrType == "unauthorized"
	}
	return false
}

func WrapError(err error, context string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", context, err)
}

func NewConfigExistsError(key, tag string) *ConfigError {
	return &ConfigError{
		Type:      ErrorTypeConflict,
		Message:   fmt.Sprintf("config already exists: key=%s, tag=%s", key, tag),
		Code:      409,
		Timestamp: time.Now(),
	}
}

func NewConfigExpiredError(key string) *ConfigError {
	return &ConfigError{
		Type:      ErrorTypeTimeout,
		Message:   fmt.Sprintf("config expired: %s", key),
		Code:      410,
		Timestamp: time.Now(),
	}
}

func NewConfigLockedError(key string) *ConfigError {
	return &ConfigError{
		Type:      ErrorTypeConflict,
		Message:   fmt.Sprintf("config is locked: %s", key),
		Code:      423,
		Timestamp: time.Now(),
	}
}

func NewRateLimitError(limit int, window time.Duration) *ConfigError {
	return &ConfigError{
		Type:    ErrorTypeRateLimit,
		Message: fmt.Sprintf("rate limit exceeded: %d requests per %v", limit, window),
		Code:    429,
	}
}

func NewMethodNotAllowedError(allowedMethods ...string) *ConfigError {
	return &ConfigError{
		Type:    ErrorTypeNotAllowed,
		Message: fmt.Sprintf("method not allowed, allowed: %s", strings.Join(allowedMethods, ", ")),
		Code:    405,
	}
}

func ConvertToErrorResponse(err error) *ErrorResponse {
	if err == nil {
		return nil
	}

	if ce, ok := err.(*ConfigError); ok {
		return &ErrorResponse{
			ErrType: string(ce.Type),
			Message: ce.Message,
			Code:    ce.Code,
		}
	}

	if ce, ok := err.(*ErrorResponse); ok {
		return ce
	}

	return &ErrorResponse{
		ErrType: "internal_error",
		Message: err.Error(),
		Code:    500,
	}
}

func CreateFieldValidationErrors(fields map[string]string) *ConfigErrorList {
	list := NewConfigErrorList()
	for field, msg := range fields {
		list.Add(NewFieldError(field, msg))
	}
	return list
}
