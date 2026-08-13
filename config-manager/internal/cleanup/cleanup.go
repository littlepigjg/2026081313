package cleanup

import (
	"log"
	"sync"
	"time"

	"config-manager/internal/config"
)

type VersionCleaner struct {
	store       *config.Store
	maxVersions int
	interval    time.Duration
	stopChan    chan struct{}
	running     bool
	logger      *log.Logger
	mu          sync.Mutex
	stats       CleanerStats
	onCleanup   func(int, int)
}

type CleanerStats struct {
	TotalRuns      int
	TotalTrimmed   int
	LastRunTime    time.Time
	LastTrimmed    int
	ConfigsAffected int
}

func NewVersionCleaner(store *config.Store) *VersionCleaner {
	return &VersionCleaner{
		store:       store,
		maxVersions: config.MaxVersions,
		interval:    config.CleanupInterval,
		stopChan:    make(chan struct{}),
		logger:      log.New(log.Writer(), "[cleanup] ", log.LstdFlags),
	}
}

func NewVersionCleanerWithConfig(store *config.Store, maxVersions int, interval time.Duration) *VersionCleaner {
	return &VersionCleaner{
		store:       store,
		maxVersions: maxVersions,
		interval:    interval,
		stopChan:    make(chan struct{}),
		logger:      log.New(log.Writer(), "[cleanup] ", log.LstdFlags),
	}
}

func (vc *VersionCleaner) Start() {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	if vc.running {
		vc.logger.Println("Cleaner is already running")
		return
	}

	vc.running = true
	vc.stopChan = make(chan struct{})
	go vc.loop()
	vc.logger.Printf("Version cleaner started: max_versions=%d, interval=%v", vc.maxVersions, vc.interval)
}

func (vc *VersionCleaner) Stop() {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	if !vc.running {
		return
	}

	vc.stopChan <- struct{}{}
	vc.running = false
	vc.logger.Println("Version cleaner stopped")
}

func (vc *VersionCleaner) IsRunning() bool {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.running
}

func (vc *VersionCleaner) RunOnce() (int, int) {
	vc.logger.Printf("Running version cleanup: max_versions=%d", vc.maxVersions)

	trimmed := vc.store.TrimAllVersions(vc.maxVersions)
	totalConfigs := vc.store.Count()

	vc.mu.Lock()
	vc.stats.TotalRuns++
	vc.stats.TotalTrimmed += trimmed
	vc.stats.LastRunTime = time.Now()
	vc.stats.LastTrimmed = trimmed
	vc.stats.ConfigsAffected = totalConfigs
	vc.mu.Unlock()

	if vc.onCleanup != nil {
		vc.onCleanup(trimmed, totalConfigs)
	}

	vc.logger.Printf("Cleanup complete: trimmed=%d versions from %d configs", trimmed, totalConfigs)
	return trimmed, totalConfigs
}

func (vc *VersionCleaner) loop() {
	ticker := time.NewTicker(vc.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			vc.RunOnce()
		case <-vc.stopChan:
			vc.logger.Println("Cleanup loop exiting")
			return
		}
	}
}

func (vc *VersionCleaner) SetInterval(interval time.Duration) {
	if interval > 0 {
		vc.interval = interval
		vc.logger.Printf("Interval updated to %v", interval)
	}
}

func (vc *VersionCleaner) SetMaxVersions(max int) {
	if max > 0 {
		vc.maxVersions = max
		vc.store.SetMaxVersions(max)
		vc.logger.Printf("Max versions updated to %d", max)
	}
}

func (vc *VersionCleaner) GetMaxVersions() int {
	return vc.maxVersions
}

func (vc *VersionCleaner) GetInterval() time.Duration {
	return vc.interval
}

func (vc *VersionCleaner) GetStats() CleanerStats {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.stats
}

func (vc *VersionCleaner) ResetStats() {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	vc.stats = CleanerStats{}
	vc.logger.Println("Cleaner stats reset")
}

func (vc *VersionCleaner) SetOnCleanup(fn func(int, int)) {
	vc.onCleanup = fn
}

type SnapshotCleaner struct {
	snapshotDir string
	maxSnapshots int
	interval    time.Duration
	stopChan    chan struct{}
	running     bool
	logger      *log.Logger
}

func NewSnapshotCleaner(snapshotDir string, maxSnapshots int) *SnapshotCleaner {
	return &SnapshotCleaner{
		snapshotDir:  snapshotDir,
		maxSnapshots: maxSnapshots,
		interval:     1 * time.Hour,
		stopChan:     make(chan struct{}),
		logger:       log.New(log.Writer(), "[snapshot-cleaner] ", log.LstdFlags),
	}
}

func (sc *SnapshotCleaner) Start() {
	if sc.running {
		return
	}

	sc.running = true
	sc.stopChan = make(chan struct{})
	go sc.loop()
	sc.logger.Printf("Snapshot cleaner started: dir=%s, max_snapshots=%d", sc.snapshotDir, sc.maxSnapshots)
}

func (sc *SnapshotCleaner) Stop() {
	if !sc.running {
		return
	}

	sc.stopChan <- struct{}{}
	sc.running = false
}

func (sc *SnapshotCleaner) loop() {
	ticker := time.NewTicker(sc.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			sc.cleanup()
		case <-sc.stopChan:
			return
		}
	}
}

func (sc *SnapshotCleaner) cleanup() {
	sc.logger.Printf("Snapshot cleanup would run for dir: %s", sc.snapshotDir)
}

type ExpiredConfigCleaner struct {
	store    *config.Store
	ttl      time.Duration
	interval time.Duration
	stopChan chan struct{}
	running  bool
	logger   *log.Logger
}

func NewExpiredConfigCleaner(store *config.Store, ttl time.Duration) *ExpiredConfigCleaner {
	return &ExpiredConfigCleaner{
		store:    store,
		ttl:      ttl,
		interval: 1 * time.Hour,
		stopChan: make(chan struct{}),
		logger:   log.New(log.Writer(), "[expired-cleaner] ", log.LstdFlags),
	}
}

func (ec *ExpiredConfigCleaner) Start() {
	if ec.running {
		return
	}

	ec.running = true
	ec.stopChan = make(chan struct{})
	go ec.loop()
	ec.logger.Printf("Expired config cleaner started: ttl=%v", ec.ttl)
}

func (ec *ExpiredConfigCleaner) Stop() {
	if !ec.running {
		return
	}

	ec.stopChan <- struct{}{}
	ec.running = false
}

func (ec *ExpiredConfigCleaner) loop() {
	ticker := time.NewTicker(ec.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ec.cleanup()
		case <-ec.stopChan:
			return
		}
	}
}

func (ec *ExpiredConfigCleaner) cleanup() {
	ec.logger.Println("Expired config cleanup would run")
}
