package config

import (
	"fmt"
	"sync"
	"time"
)

type Store struct {
	configs     map[string]*ConfigItem
	mu          sync.RWMutex
	snapshotMu  sync.Mutex
	adminKey    string
	maxVersions int
}

func NewStore(adminKey string) *Store {
	return &Store{
		configs:     make(map[string]*ConfigItem),
		adminKey:    adminKey,
		maxVersions: MaxVersions,
	}
}

func NewStoreWithDefaults() *Store {
	return NewStore(DefaultAdminKey)
}

func (s *Store) Set(key, tag, value, description string) (*ConfigEntry, error) {
	if key == "" {
		return nil, fmt.Errorf("key cannot be empty")
	}
	if tag == "" {
		tag = DefaultTag
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	configKey := s.buildConfigKey(key, tag)

	item, exists := s.configs[configKey]
	if !exists {
		item = NewConfigItem(key, tag, description)
		s.configs[configKey] = item
	}

	if description != "" {
		item.Description = description
	}

	cv := item.AddVersion(value)

	entry := ConfigEntry{
		Key:         key,
		Tag:         tag,
		Value:       cv.Value,
		Version:     cv.Version,
		Description: item.Description,
		UpdatedAt:   cv.UpdatedAt,
	}

	return &entry, nil
}

func (s *Store) Get(key, tag string) (*ConfigEntry, error) {
	if key == "" {
		return nil, fmt.Errorf("key cannot be empty")
	}
	if tag == "" {
		tag = DefaultTag
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	configKey := s.buildConfigKey(key, tag)

	item, exists := s.configs[configKey]
	if !exists {
		return nil, fmt.Errorf("config not found: key=%s, tag=%s", key, tag)
	}

	latest, ok := item.GetLatestVersion()
	if !ok {
		return nil, fmt.Errorf("no versions available for key=%s, tag=%s", key, tag)
	}

	entry := &ConfigEntry{
		Key:         item.Key,
		Tag:         item.Tag,
		Value:       latest.Value,
		Version:     latest.Version,
		Description: item.Description,
		UpdatedAt:   latest.UpdatedAt,
	}

	return entry, nil
}

func (s *Store) GetHistory(key, tag string) ([]ConfigVersion, error) {
	if key == "" {
		return nil, fmt.Errorf("key cannot be empty")
	}
	if tag == "" {
		tag = DefaultTag
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	configKey := s.buildConfigKey(key, tag)

	item, exists := s.configs[configKey]
	if !exists {
		return nil, fmt.Errorf("config not found: key=%s, tag=%s", key, tag)
	}

	return item.GetHistory(), nil
}

func (s *Store) Delete(key, tag string) (int, error) {
	if key == "" {
		return 0, fmt.Errorf("key cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if tag == "" {
		totalRemoved := 0
		for k, item := range s.configs {
			if item.Key == key {
				totalRemoved += len(item.Versions)
				delete(s.configs, k)
			}
		}
		return totalRemoved, nil
	}

	configKey := s.buildConfigKey(key, tag)
	item, exists := s.configs[configKey]
	if !exists {
		return 0, fmt.Errorf("config not found: key=%s, tag=%s", key, tag)
	}

	removed := len(item.Versions)
	delete(s.configs, configKey)
	return removed, nil
}

func (s *Store) List(tag string, limit, offset int) ([]ConfigEntry, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var entries []ConfigEntry
	var total int

	for _, item := range s.configs {
		if tag == "" || item.Tag == tag {
			entry := item.GetLatestEntry()
			entries = append(entries, entry)
			total++
		}
	}

	if offset >= len(entries) {
		return []ConfigEntry{}, total
	}

	end := offset + limit
	if limit <= 0 || end > len(entries) {
		end = len(entries)
	}

	if offset < 0 {
		offset = 0
	}

	return entries[offset:end], total
}

func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.configs)
}

func (s *Store) CountByTag(tag string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, item := range s.configs {
		if item.Tag == tag {
			count++
		}
	}
	return count
}

func (s *Store) GetAllTags() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tagSet := make(map[string]bool)
	for _, item := range s.configs {
		tagSet[item.Tag] = true
	}
	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	return tags
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configs = make(map[string]*ConfigItem)
}

func (s *Store) TrimAllVersions(maxCount int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	totalTrimmed := 0
	for _, item := range s.configs {
		trimmed := item.TrimVersions(maxCount)
		totalTrimmed += trimmed
	}
	return totalTrimmed
}

func (s *Store) Exists(key, tag string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	configKey := s.buildConfigKey(key, tag)
	_, exists := s.configs[configKey]
	return exists
}

func (s *Store) GetItem(key, tag string) *ConfigItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	configKey := s.buildConfigKey(key, tag)
	return s.configs[configKey]
}

func (s *Store) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.configs))
	for k := range s.configs {
		keys = append(keys, k)
	}
	return keys
}

func (s *Store) ForEach(fn func(key string, item *ConfigItem) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for k, v := range s.configs {
		if !fn(k, v) {
			break
		}
	}
}

func (s *Store) FilterByTag(tag string) map[string]*ConfigItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]*ConfigItem)
	for k, v := range s.configs {
		if v.Tag == tag {
			result[k] = v
		}
	}
	return result
}

func (s *Store) ExportSnapshot() *SnapshotData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := &SnapshotData{
		Configs: make(map[string]*ConfigItem),
		SavedAt: time.Now(),
		Version: "1.0",
	}

	for k, v := range s.configs {
		snapshot.Configs[k] = v
	}

	return snapshot
}

func (s *Store) ImportSnapshot(snapshot *SnapshotData) {
	if snapshot == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.configs = make(map[string]*ConfigItem)
	for k, v := range snapshot.Configs {
		s.configs[k] = v
	}
}

func (s *Store) ValidateAdminKey(key string) bool {
	return s.adminKey != "" && s.adminKey == key
}

func (s *Store) SetAdminKey(key string) {
	s.adminKey = key
}

func (s *Store) buildConfigKey(key, tag string) string {
	return tag + ":" + key
}

func (s *Store) SetMaxVersions(max int) {
	if max > 0 {
		s.maxVersions = max
	}
}

func (s *Store) GetMaxVersions() int {
	return s.maxVersions
}
