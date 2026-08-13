package config

import (
	"time"
)

type ConfigVersion struct {
	Version   int       `json:"version"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ConfigItem struct {
	Key         string          `json:"key"`
	Tag         string          `json:"tag"`
	Description string          `json:"description,omitempty"`
	Versions    []ConfigVersion `json:"versions"`
}

type ConfigEntry struct {
	Key         string    `json:"key"`
	Tag         string    `json:"tag"`
	Value       string    `json:"value"`
	Version     int       `json:"version"`
	Description string    `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateConfigRequest struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Tag         string `json:"tag"`
	Description string `json:"description,omitempty"`
}

type UpdateConfigRequest struct {
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type ConfigHistoryResponse struct {
	History []ConfigVersion `json:"history"`
}

type ConfigListResponse struct {
	Configs []ConfigEntry `json:"configs"`
	Total   int           `json:"total"`
}

type DeleteConfigResponse struct {
	Deleted         bool `json:"deleted"`
	Key             string `json:"key"`
	VersionsRemoved int  `json:"versions_removed"`
}

type SnapshotData struct {
	Configs   map[string]*ConfigItem `json:"configs"`
	SavedAt   time.Time             `json:"saved_at"`
	Version   string                `json:"version"`
}

type ErrorResponse struct {
	ErrType string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

func (e *ErrorResponse) Error() string {
	return e.Message
}

const (
	DefaultTag     = "prod"
	MaxVersions    = 10
	SnapshotFile   = "config_snapshot.json"
	AdminKeyHeader = "X-Admin-Key"
	DefaultAdminKey = "secret"
	ServerPort     = ":8080"
	CleanupInterval = 30 * time.Second
)

func NewConfigItem(key, tag, description string) *ConfigItem {
	return &ConfigItem{
		Key:         key,
		Tag:         tag,
		Description: description,
		Versions:    make([]ConfigVersion, 0),
	}
}

func (c *ConfigItem) AddVersion(value string) ConfigVersion {
	version := len(c.Versions) + 1
	cv := ConfigVersion{
		Version:   version,
		Value:     value,
		UpdatedAt: time.Now(),
	}
	c.Versions = append(c.Versions, cv)
	return cv
}

func (c *ConfigItem) GetLatestVersion() (ConfigVersion, bool) {
	if len(c.Versions) == 0 {
		return ConfigVersion{}, false
	}
	latest := c.Versions[len(c.Versions)-1]
	return latest, true
}

func (c *ConfigItem) GetVersion(version int) (ConfigVersion, bool) {
	for _, v := range c.Versions {
		if v.Version == version {
			return v, true
		}
	}
	return ConfigVersion{}, false
}

func (c *ConfigItem) GetLatestEntry() ConfigEntry {
	latest, _ := c.GetLatestVersion()
	return ConfigEntry{
		Key:         c.Key,
		Tag:         c.Tag,
		Value:       latest.Value,
		Version:     latest.Version,
		Description: c.Description,
		UpdatedAt:   latest.UpdatedAt,
	}
}

func (c *ConfigItem) GetHistory() []ConfigVersion {
	history := make([]ConfigVersion, len(c.Versions))
	for i, v := range c.Versions {
		history[len(c.Versions)-1-i] = v
	}
	return history
}

func (c *ConfigItem) TrimVersions(maxCount int) int {
	if len(c.Versions) <= maxCount {
		return 0
	}
	removed := len(c.Versions) - maxCount
	c.Versions = c.Versions[removed:]
	return removed
}

func (r *CreateConfigRequest) Validate() error {
	if r.Key == "" {
		return NewValidationError("key", "key is required")
	}
	if r.Value == "" {
		return NewValidationError("value", "value is required")
	}
	if r.Tag == "" {
		r.Tag = DefaultTag
	}
	return nil
}

func NewValidationError(field, message string) *ErrorResponse {
	return &ErrorResponse{
		ErrType: "validation_error",
		Message: field + ": " + message,
		Code:    400,
	}
}

func NewNotFoundError(resource string) *ErrorResponse {
	return &ErrorResponse{
		ErrType: "not_found",
		Message: resource + " not found",
		Code:    404,
	}
}

func NewInternalError(message string) *ErrorResponse {
	return &ErrorResponse{
		ErrType: "internal_error",
		Message: message,
		Code:    500,
	}
}

func NewUnauthorizedError() *ErrorResponse {
	return &ErrorResponse{
		ErrType: "unauthorized",
		Message: "admin key is required",
		Code:    401,
	}
}

func NewBadRequestError(message string) *ErrorResponse {
	return &ErrorResponse{
		ErrType: "bad_request",
		Message: message,
		Code:    400,
	}
}
