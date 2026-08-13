package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type SnapshotManager struct {
	store      *Store
	filePath   string
	interval   time.Duration
	stopChan   chan struct{}
	running    bool
	onSnapshot func(*SnapshotData)
}

func NewSnapshotManager(store *Store, filePath string) *SnapshotManager {
	return &SnapshotManager{
		store:    store,
		filePath: filePath,
		interval: 10 * time.Minute,
		stopChan: make(chan struct{}),
	}
}

func NewSnapshotManagerWithInterval(store *Store, filePath string, interval time.Duration) *SnapshotManager {
	return &SnapshotManager{
		store:    store,
		filePath: filePath,
		interval: interval,
		stopChan: make(chan struct{}),
	}
}

func (sm *SnapshotManager) SetOnSnapshot(fn func(*SnapshotData)) {
	sm.onSnapshot = fn
}

func (sm *SnapshotManager) Save() error {
	sm.store.snapshotMu.Lock()
	defer sm.store.snapshotMu.Unlock()

	snapshot := sm.store.ExportSnapshot()

	if sm.onSnapshot != nil {
		sm.onSnapshot(snapshot)
	}

	dir := filepath.Dir(sm.filePath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create snapshot directory: %w", err)
		}
	}

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal snapshot: %w", err)
	}

	tmpPath := sm.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write snapshot temp file: %w", err)
	}

	if err := os.Rename(tmpPath, sm.filePath); err != nil {
		return fmt.Errorf("failed to rename snapshot file: %w", err)
	}

	return nil
}

func (sm *SnapshotManager) Load() error {
	sm.store.snapshotMu.Lock()
	defer sm.store.snapshotMu.Unlock()

	file, err := os.Open(sm.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to open snapshot file: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("failed to read snapshot file: %w", err)
	}

	var snapshot SnapshotData
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return fmt.Errorf("failed to unmarshal snapshot: %w", err)
	}

	sm.store.ImportSnapshot(&snapshot)

	return nil
}

func (sm *SnapshotManager) Start() {
	sm.running = true
	go sm.loop()
}

func (sm *SnapshotManager) Stop() {
	if sm.running {
		sm.stopChan <- struct{}{}
		sm.running = false
	}
}

func (sm *SnapshotManager) loop() {
	ticker := time.NewTicker(sm.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			_ = sm.Save()
		case <-sm.stopChan:
			return
		}
	}
}

func (sm *SnapshotManager) GetFilePath() string {
	return sm.filePath
}

func (sm *SnapshotManager) SetInterval(interval time.Duration) {
	sm.interval = interval
}

func (sm *SnapshotManager) SaveWithTimeout(timeout time.Duration) error {
	done := make(chan error, 1)
	go func() {
		done <- sm.Save()
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return fmt.Errorf("snapshot save timed out")
	}
}

func (sm *SnapshotManager) SaveAsync() <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- sm.Save()
	}()
	return done
}

type SnapshotInfo struct {
	FilePath string    `json:"file_path"`
	Size     int64     `json:"size"`
	SavedAt  time.Time `json:"saved_at"`
	Configs  int       `json:"configs_count"`
}

func (sm *SnapshotManager) Info() (*SnapshotInfo, error) {
	info := &SnapshotInfo{
		FilePath: sm.filePath,
	}

	fileInfo, err := os.Stat(sm.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return info, nil
		}
		return nil, fmt.Errorf("failed to stat snapshot file: %w", err)
	}

	info.Size = fileInfo.Size()
	info.SavedAt = fileInfo.ModTime()

	snapshot := sm.store.ExportSnapshot()
	info.Configs = len(snapshot.Configs)

	return info, nil
}

func (sm *SnapshotManager) Exists() bool {
	_, err := os.Stat(sm.filePath)
	return err == nil
}

func (sm *SnapshotManager) Delete() error {
	if err := os.Remove(sm.filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete snapshot file: %w", err)
	}
	return nil
}

func (sm *SnapshotManager) Backup(backupDir string) (string, error) {
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("snapshot_backup_%s.json", timestamp))

	data, err := os.ReadFile(sm.filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read snapshot file for backup: %w", err)
	}

	if err := os.WriteFile(backupPath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write backup file: %w", err)
	}

	return backupPath, nil
}

func (sm *SnapshotManager) RestoreFromBackup(backupPath string) error {
	if err := os.Rename(backupPath, sm.filePath); err != nil {
		return fmt.Errorf("failed to restore from backup: %w", err)
	}
	return sm.Load()
}
