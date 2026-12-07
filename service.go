package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// MonitorService is the core backend service bound to the Svelte UI via MyGo.
type MonitorService struct {
	mu              sync.Mutex
	dataDir         string
	logsDir         string
	store           *Store
	settings        AppSettings
	events          map[string]Event
	running         map[string]bool
	deliveryActive  map[string]bool
	sem             chan struct{}
	stopCh          chan struct{}
	stopOnce        sync.Once
	telegramAPIBase string

	// Desktop hooks wired by main.go (nil in headless tests).
	onStateChange func()
	openPath      func(path string) error
	pickDirectory func() (string, error)
	setLoginItem  func(enabled bool) error
	notifyDesktop func(title, body string)
}

func newMonitorService() (*MonitorService, error) {
	dataDir, err := os.UserConfigDir()
	if err != nil {
		dataDir = "."
	}
	dataDir = filepath.Join(dataDir, "Event Monitor")
	return newMonitorServiceWithDir(dataDir)
}

func newMonitorServiceWithDir(dataDir string) (*MonitorService, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "events"), 0o700); err != nil {
		return nil, err
	}
	logsDir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, err
	}
	store, err := openStore(filepath.Join(dataDir, "event-monitor.db"))
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	store.migrateLegacyJSON(ctx, filepath.Join(dataDir, "events.json"))

	settings := store.LoadAppSettings(ctx)

	eventsList, err := store.LoadEvents(ctx)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	eventsMap := make(map[string]Event, len(eventsList))
	for _, e := range eventsList {
		// Ensure active events always have a valid next run after app restart.
		if e.Status == StatusActive && e.NextRunAt.IsZero() {
			e.NextRunAt = nextRun(e, time.Now())
			_ = store.SaveEvent(ctx, e)
		}
		eventsMap[e.ID] = e
	}

	maxConc := settings.MaxConcurrency
	if maxConc <= 0 {
		maxConc = 4
	}

	return &MonitorService{
		dataDir:        dataDir,
		logsDir:        logsDir,
		store:          store,
		settings:       settings,
		events:         eventsMap,
		running:        map[string]bool{},
		deliveryActive: map[string]bool{},
		sem:            make(chan struct{}, maxConc),
		stopCh:         make(chan struct{}),
	}, nil
}

func (s *MonitorService) Shutdown() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	if s.store != nil {
		_ = s.store.Close()
	}
}

func (s *MonitorService) emitStateChange() {
	s.mu.Lock()
	cb := s.onStateChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *MonitorService) startScheduler() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case now := <-ticker.C:
				s.tickScheduler(now)
			}
		}
	}()
	go func() {
		// Process any persisted pending deliveries on startup and periodically.
		s.processDueDeliveries(time.Now())
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case now := <-ticker.C:
				s.processDueDeliveries(now)
			}
		}
	}()
}

func (s *MonitorService) tickScheduler(now time.Time) {
	var due []Event
	s.mu.Lock()
	for _, event := range s.events {
		if event.Status == StatusActive && !event.NextRunAt.IsZero() && !event.NextRunAt.After(now) && !s.running[event.ID] {
			s.running[event.ID] = true
			due = append(due, event)
		}
	}
	s.mu.Unlock()
	if len(due) > 0 {
		s.emitStateChange()
	}
	for _, event := range due {
		go s.execute(event, false)
	}
}

// ---- Events API ----

func (s *MonitorService) ListEvents() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		event.IsRunning = s.running[event.ID]
		result = append(result, event)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *MonitorService) ListRuns(eventID string) []RunRecord {
	runs, err := s.store.ListRuns(context.Background(), eventID, 60)
	if err != nil {
		return []RunRecord{}
	}
	return runs
}

func (s *MonitorService) ListDeliveries(eventID string) []DeliveryRecord {
	deliveries, err := s.store.ListDeliveries(context.Background(), eventID, 60)
	if err != nil {
		return []DeliveryRecord{}
	}
	return deliveries
}

func (s *MonitorService) GetSummary() TraySummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum TraySummary
	for _, e := range s.events {
		if e.Status == StatusArchived {
			continue
		}
		if s.running[e.ID] {
			sum.RunningCount++
		}
		switch e.Status {
		case StatusActive:
			sum.ActiveCount++
		case StatusMatchedStopped:
			sum.MatchedCount++
		case StatusErrorPaused:
			sum.ErrorCount++
		case StatusPaused, StatusDraft:
			sum.PausedCount++
		}
		if e.Status == StatusActive && e.LastStatus == "matched" {
			sum.MatchedCount++
		}
	}
	return sum
}

func (s *MonitorService) ImportScript(fileName, contentBase64 string) (Event, error) {
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return Event{}, errors.New("脚本内容不是有效的 base64")
	}
	s.mu.Lock()
	defaultTimeout := s.settings.DefaultTimeoutSec
	s.mu.Unlock()

	event, err := importSingleScriptFile(s.dataDir, fileName, content, defaultTimeout)
	if err != nil {
		return Event{}, err
	}
	return s.persistNewEvent(event)
}

func (s *MonitorService) ImportPackage(fileName, contentBase64 string) (Event, error) {
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return Event{}, errors.New("事件包内容不是有效的 base64")
	}
	if !strings.EqualFold(filepath.Ext(fileName), ".zip") {
		return s.ImportScript(fileName, contentBase64)
	}
	s.mu.Lock()
	defaultTimeout := s.settings.DefaultTimeoutSec
	s.mu.Unlock()

	event, err := importZipPackage(s.dataDir, content, defaultTimeout)
	if err != nil {
		return Event{}, err
	}
	return s.persistNewEvent(event)
}

func (s *MonitorService) ImportDirectory(dirPath string) (Event, error) {
	s.mu.Lock()
	defaultTimeout := s.settings.DefaultTimeoutSec
	s.mu.Unlock()

	event, err := importLocalDirectory(s.dataDir, dirPath, defaultTimeout)
	if err != nil {
		return Event{}, err
	}
	return s.persistNewEvent(event)
}

func (s *MonitorService) PickAndImportDirectory() (Event, error) {
	s.mu.Lock()
	picker := s.pickDirectory
	s.mu.Unlock()
	if picker == nil {
		return Event{}, errors.New("当前环境不支持原生目录选择")
	}
	dir, err := picker()
	if err != nil {
		return Event{}, err
	}
	if strings.TrimSpace(dir) == "" {
		return Event{}, errors.New("已取消导入")
	}
	return s.ImportDirectory(dir)
}

func (s *MonitorService) persistNewEvent(event Event) (Event, error) {
	if err := s.store.SaveEvent(context.Background(), event); err != nil {
		_ = os.RemoveAll(event.PackageDir)
		return Event{}, err
	}
	s.mu.Lock()
	s.events[event.ID] = event
	s.mu.Unlock()
	s.emitStateChange()
	return event, nil
}

func (s *MonitorService) ExportEventPackage(id string) (ExportResult, error) {
	s.mu.Lock()
	event, ok := s.events[id]
	s.mu.Unlock()
	if !ok {
		return ExportResult{}, errors.New("事件不存在")
	}
	return exportEventZip(event)
}

func (s *MonitorService) OpenEventFolder(id string) error {
	s.mu.Lock()
	event, ok := s.events[id]
	opener := s.openPath
	s.mu.Unlock()
	if !ok {
		return errors.New("事件不存在")
	}
	dir := event.PackageDir
	if dir == "" && event.ScriptPath != "" {
		dir = filepath.Dir(event.ScriptPath)
	}
	if dir == "" {
		return errors.New("事件目录不存在")
	}
	if opener == nil {
		return errors.New("当前环境不支持打开目录")
	}
	return opener(dir)
}

func (s *MonitorService) UpdateEventSettings(id string, settings ScheduleSettings) (Event, error) {
	s.mu.Lock()
	event, ok := s.events[id]
	if !ok {
		s.mu.Unlock()
		return Event{}, errors.New("事件不存在")
	}
	if settings.Kind != "once" && settings.Kind != "interval" {
		s.mu.Unlock()
		return Event{}, errors.New("调度类型无效")
	}
	if settings.Kind == "interval" && settings.EverySeconds < 1 {
		s.mu.Unlock()
		return Event{}, errors.New("循环间隔必须至少为 1 秒")
	}
	if settings.Kind == "once" && strings.TrimSpace(settings.StartAt) != "" {
		if _, err := time.Parse(time.RFC3339, strings.TrimSpace(settings.StartAt)); err != nil {
			s.mu.Unlock()
			return Event{}, errors.New("一次性执行时间格式无效，请使用有效时间")
		}
	}
	if settings.OnMatch != "stop" && settings.OnMatch != "continue" {
		s.mu.Unlock()
		return Event{}, errors.New("匹配后的行为无效")
	}
	if settings.OnError != "retry" && settings.OnError != "continue" && settings.OnError != "pause" {
		s.mu.Unlock()
		return Event{}, errors.New("错误处理方式无效")
	}
	policy := settings.NotifyPolicy
	if policy == "" {
		policy = "first_match"
	}
	if policy != "first_match" && policy != "on_change" && policy != "every_match" {
		s.mu.Unlock()
		return Event{}, errors.New("通知去重策略无效")
	}
	if settings.NotifyCooldownSeconds < 0 {
		s.mu.Unlock()
		return Event{}, errors.New("通知冷却时间不能为负数")
	}
	cfgJSON := strings.TrimSpace(settings.ConfigJSON)
	if cfgJSON == "" {
		cfgJSON = "{}"
	}
	if !json.Valid([]byte(cfgJSON)) {
		s.mu.Unlock()
		return Event{}, errors.New("事件 config 必须是有效的 JSON")
	}

	if strings.TrimSpace(settings.Name) != "" {
		event.Name = strings.TrimSpace(settings.Name)
	}
	event.Description = strings.TrimSpace(settings.Description)
	event.Schedule = Schedule{
		Kind:         settings.Kind,
		EverySeconds: settings.EverySeconds,
		StartAt:      strings.TrimSpace(settings.StartAt),
	}
	event.OnMatch = settings.OnMatch
	event.OnError = settings.OnError
	if settings.ErrorThreshold > 0 {
		event.ErrorThreshold = settings.ErrorThreshold
	}
	if settings.TimeoutSecond > 0 {
		event.TimeoutSecond = settings.TimeoutSecond
	}
	event.NotifyChannels = normalizeChannels(settings.NotifyChannels)
	event.NotifyPolicy = policy
	event.NotifyCooldownSeconds = settings.NotifyCooldownSeconds
	event.ConfigJSON = compactJSON(json.RawMessage(cfgJSON))
	if event.Status == StatusActive {
		event.NextRunAt = nextRun(event, time.Now())
	}
	s.events[id] = event
	s.mu.Unlock()

	if err := s.store.SaveEvent(context.Background(), event); err != nil {
		return Event{}, err
	}
	s.emitStateChange()
	return event, nil
}

func (s *MonitorService) SetEventActive(id string, active bool) (Event, error) {
	s.mu.Lock()
	event, ok := s.events[id]
	if !ok {
		s.mu.Unlock()
		return Event{}, errors.New("事件不存在")
	}
	if event.Status == StatusArchived {
		s.mu.Unlock()
		return Event{}, errors.New("归档事件不能直接启动")
	}
	if active {
		event.Status = StatusActive
		event.ConsecutiveErrors = 0
		event.NextRunAt = nextRun(event, time.Now())
		// Re-activating a stopped/completed event allows first_match to fire again.
		if event.LastStatus == "matched" && event.NotifyPolicy == "first_match" {
			event.LastNotifiedAt = time.Time{}
		}
	} else {
		event.Status = StatusPaused
		event.NextRunAt = time.Time{}
	}
	s.events[id] = event
	s.mu.Unlock()

	if err := s.store.SaveEvent(context.Background(), event); err != nil {
		return Event{}, err
	}
	s.emitStateChange()
	return event, nil
}

func (s *MonitorService) PauseAllEvents() error {
	s.mu.Lock()
	var changed []Event
	for id, e := range s.events {
		if e.Status == StatusActive {
			e.Status = StatusPaused
			e.NextRunAt = time.Time{}
			s.events[id] = e
			changed = append(changed, e)
		}
	}
	s.mu.Unlock()
	for _, e := range changed {
		if err := s.store.SaveEvent(context.Background(), e); err != nil {
			return err
		}
	}
	s.emitStateChange()
	return nil
}

func (s *MonitorService) ResumeAllEvents() error {
	now := time.Now()
	s.mu.Lock()
	var changed []Event
	for id, e := range s.events {
		if e.Status == StatusPaused || e.Status == StatusErrorPaused {
			e.Status = StatusActive
			e.ConsecutiveErrors = 0
			e.NextRunAt = nextRun(e, now)
			s.events[id] = e
			changed = append(changed, e)
		}
	}
	s.mu.Unlock()
	for _, e := range changed {
		if err := s.store.SaveEvent(context.Background(), e); err != nil {
			return err
		}
	}
	s.emitStateChange()
	return nil
}

func (s *MonitorService) ArchiveEvent(id string) error {
	s.mu.Lock()
	event, ok := s.events[id]
	if !ok {
		s.mu.Unlock()
		return errors.New("事件不存在")
	}
	event.Status = StatusArchived
	event.NextRunAt = time.Time{}
	event.ArchivedAt = time.Now()
	s.events[id] = event
	s.mu.Unlock()

	if err := s.store.SaveEvent(context.Background(), event); err != nil {
		return err
	}
	s.emitStateChange()
	return nil
}

func (s *MonitorService) RestoreEvent(id string) (Event, error) {
	s.mu.Lock()
	event, ok := s.events[id]
	if !ok {
		s.mu.Unlock()
		return Event{}, errors.New("事件不存在")
	}
	event.Status = StatusPaused
	event.ArchivedAt = time.Time{}
	s.events[id] = event
	s.mu.Unlock()

	if err := s.store.SaveEvent(context.Background(), event); err != nil {
		return Event{}, err
	}
	s.emitStateChange()
	return event, nil
}

func (s *MonitorService) RunEvent(id string) error {
	s.mu.Lock()
	event, ok := s.events[id]
	if !ok {
		s.mu.Unlock()
		return errors.New("事件不存在")
	}
	if event.Status == StatusArchived {
		s.mu.Unlock()
		return errors.New("归档事件不能运行")
	}
	if s.running[id] {
		s.mu.Unlock()
		return errors.New("事件正在运行")
	}
	s.running[id] = true
	s.mu.Unlock()
	s.emitStateChange()
	go s.execute(event, true)
	return nil
}

// TestEventScript executes the script once as a dry run without changing schedule, state, or notifications.
func (s *MonitorService) TestEventScript(id string) (TestScriptResult, error) {
	s.mu.Lock()
	event, ok := s.events[id]
	settings := s.settings
	s.mu.Unlock()
	if !ok {
		return TestScriptResult{}, errors.New("事件不存在")
	}
	execOut := runEventScript(event, "test-"+randomID(), time.Now(), settings, "")
	res := TestScriptResult{
		Status:        execOut.Result.Status,
		ExitCode:      execOut.ExitCode,
		Summary:       execOut.Result.Summary,
		Fingerprint:   execOut.Result.Fingerprint,
		StateJSON:     compactJSON(execOut.Result.State),
		DataJSON:      compactJSON(execOut.Result.Data),
		StdoutExcerpt: execOut.StdoutExcerpt,
		StderrExcerpt: execOut.StderrExcerpt,
		DurationMs:    execOut.DurationMs,
	}
	if execOut.Err != nil {
		res.Status = "error"
		res.Error = execOut.Err.Error()
	}
	return res, nil
}

func (s *MonitorService) execute(event Event, manual bool) {
	// Acquire global concurrency slot.
	s.mu.Lock()
	sem := s.sem
	settings := s.settings
	s.mu.Unlock()

	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-s.stopCh:
		s.mu.Lock()
		delete(s.running, event.ID)
		s.mu.Unlock()
		return
	}

	started := time.Now()
	runID := randomID()
	maxRetries := settings.DefaultMaxRetries
	if maxRetries < 1 {
		maxRetries = 3
	}

	execOut := runEventScript(event, runID, started, settings, s.logsDir)
	for attempt := 1; execOut.Err != nil && event.OnError == "retry" && attempt < maxRetries; attempt++ {
		select {
		case <-s.stopCh:
			break
		case <-time.After(time.Duration(attempt) * time.Second):
		}
		execOut = runEventScript(event, runID, time.Now(), settings, s.logsDir)
	}

	finished := time.Now()
	run := RunRecord{
		ID:            runID,
		EventID:       event.ID,
		StartedAt:     started,
		FinishedAt:    finished,
		ExitCode:      execOut.ExitCode,
		StdoutExcerpt: execOut.StdoutExcerpt,
		StderrExcerpt: execOut.StderrExcerpt,
		LogPath:       execOut.LogPath,
		DurationMs:    finished.Sub(started).Milliseconds(),
	}

	var (
		deliveriesToSend []DeliveryRecord
		desktopTitle     string
		desktopBody      string
	)

	s.mu.Lock()
	delete(s.running, event.ID)
	current, ok := s.events[event.ID]
	if !ok {
		s.mu.Unlock()
		return
	}
	current.RunCount++
	current.LastRunAt = finished

	if execOut.Err != nil {
		errText := redactSecrets(settings, execOut.Err.Error())
		current.LastStatus = "error"
		current.LastError = errText
		current.ConsecutiveErrors++
		run.Status = "error"
		run.Error = errText
		threshold := current.ErrorThreshold
		if threshold <= 0 {
			threshold = 3
		}
		if current.OnError == "pause" && current.ConsecutiveErrors >= threshold {
			current.Status = StatusErrorPaused
			current.NextRunAt = time.Time{}
			desktopTitle = "监控已暂停（执行错误）"
			desktopBody = fmt.Sprintf("%s: %s", current.Name, errText)
		} else if !manual && current.Status == StatusActive {
			if current.Schedule.Kind == "once" {
				current.Status = StatusCompleted
				current.NextRunAt = time.Time{}
			} else {
				current.NextRunAt = nextRun(current, finished)
			}
		}
	} else {
		result := execOut.Result
		current.ConsecutiveErrors = 0
		current.LastStatus = result.Status
		current.LastSummary = result.Summary
		current.LastError = ""
		current.LastStateJSON = compactJSON(result.State)
		current.LastDataJSON = compactJSON(result.Data)
		current.LastFingerprint = strings.TrimSpace(result.Fingerprint)
		run.Status = result.Status
		run.Summary = result.Summary

		if result.Status == "matched" {
			if okNotify, fp := shouldNotify(current, result, finished); okNotify {
				current.LastNotifiedAt = finished
				current.LastNotifiedFingerprint = fp
				payload := notificationPayload{
					EventID:     current.ID,
					EventName:   current.Name,
					RunID:       runID,
					Status:      result.Status,
					Summary:     result.Summary,
					Fingerprint: fp,
					Time:        finished.Format("2006-01-02 15:04:05"),
					URL:         extractURLFromData(current.LastDataJSON),
				}
				payloadBytes, _ := json.Marshal(payload)
				for _, ch := range normalizeChannels(current.NotifyChannels) {
					deliveriesToSend = append(deliveriesToSend, DeliveryRecord{
						ID:            randomID(),
						RunID:         runID,
						EventID:       current.ID,
						Channel:       ch,
						Status:        "pending",
						Attempts:      0,
						MaxAttempts:   maxRetries,
						NextAttemptAt: finished,
						PayloadJSON:   string(payloadBytes),
						CreatedAt:     finished,
						UpdatedAt:     finished,
					})
				}
				desktopTitle = current.Name
				desktopBody = result.Summary
				if desktopBody == "" {
					desktopBody = "监控条件已达成"
				}
			}
		}

		// Schedule transitions.
		if !manual {
			if current.Schedule.Kind == "once" {
				if result.Status == "matched" {
					current.Status = StatusMatchedStopped
				} else {
					current.Status = StatusCompleted
				}
				current.NextRunAt = time.Time{}
			} else if result.Status == "matched" && current.OnMatch == "stop" {
				current.Status = StatusMatchedStopped
				current.NextRunAt = time.Time{}
			} else if current.Status == StatusActive {
				current.NextRunAt = nextRun(current, finished)
			}
		} else {
			// Manual run preserves existing schedule unless matched with onMatch=stop.
			if result.Status == "matched" && current.OnMatch == "stop" && current.Status == StatusActive {
				current.Status = StatusMatchedStopped
				current.NextRunAt = time.Time{}
			}
		}
	}

	s.events[event.ID] = current
	notifySys := s.settings.SystemNotify
	desktopFn := s.notifyDesktop
	s.mu.Unlock()

	ctx := context.Background()
	_ = s.store.SaveEvent(ctx, current)
	_ = s.store.InsertRun(ctx, run)

	for _, d := range deliveriesToSend {
		if err := s.store.SaveDelivery(ctx, d); err == nil {
			go s.attemptDelivery(d)
		}
	}
	if notifySys && desktopFn != nil && desktopTitle != "" {
		desktopFn(desktopTitle, desktopBody)
	}
	s.emitStateChange()
}

// ---- Settings, Proxy & Notifications API ----

func (s *MonitorService) GetSettings() AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

func (s *MonitorService) UpdateSettings(next AppSettings) (AppSettings, error) {
	switch next.Theme {
	case "system", "light", "dark":
	default:
		next.Theme = "system"
	}
	switch next.ProxyMode {
	case "system", "off", "custom":
	default:
		return AppSettings{}, errors.New("代理模式无效")
	}
	if next.ProxyMode == "custom" {
		if _, err := resolveCustomProxyURL(next); err != nil {
			return AppSettings{}, err
		}
	}
	if next.DefaultTimeoutSec < 1 {
		next.DefaultTimeoutSec = 30
	}
	if next.DefaultMaxRetries < 1 {
		next.DefaultMaxRetries = 3
	}
	if next.MaxConcurrency < 1 {
		next.MaxConcurrency = 4
	}
	if next.MaxConcurrency > 32 {
		next.MaxConcurrency = 32
	}
	if strings.TrimSpace(next.BarkServerURL) == "" {
		next.BarkServerURL = "https://api.day.app"
	}
	if strings.TrimSpace(next.TelegramTemplate) == "" {
		next.TelegramTemplate = defaultAppSettings().TelegramTemplate
	}

	s.mu.Lock()
	prevLogin := s.settings.LaunchAtLogin
	loginHook := s.setLoginItem
	s.mu.Unlock()

	if loginHook != nil && prevLogin != next.LaunchAtLogin {
		if err := loginHook(next.LaunchAtLogin); err != nil {
			log.Printf("set open at login: %v", err)
		}
	}

	if err := s.store.SaveAppSettings(context.Background(), next); err != nil {
		return AppSettings{}, err
	}

	s.mu.Lock()
	oldConc := cap(s.sem)
	s.settings = next
	if next.MaxConcurrency != oldConc {
		s.sem = make(chan struct{}, next.MaxConcurrency)
	}
	s.mu.Unlock()

	s.emitStateChange()
	return next, nil
}

func (s *MonitorService) TestNotification(channel string) error {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel != "telegram" && channel != "bark" {
		return errors.New("不支持的通知渠道")
	}
	payload := notificationPayload{
		EventID:   "test",
		EventName: "Event Monitor 测试通知",
		RunID:     "test",
		Status:    "matched",
		Summary:   "这是一条测试通知，说明当前渠道与网络代理配置正常。",
		Time:      time.Now().Format("2006-01-02 15:04:05"),
	}
	return s.dispatchChannel(context.Background(), channel, payload)
}

func (s *MonitorService) RetryDelivery(deliveryID string) error {
	deliveries, err := s.store.ListDeliveries(context.Background(), "", 200)
	if err != nil {
		return err
	}
	for _, d := range deliveries {
		if d.ID == deliveryID {
			d.Status = "pending"
			d.Attempts = 0
			d.NextAttemptAt = time.Now()
			d.UpdatedAt = time.Now()
			if err := s.store.SaveDelivery(context.Background(), d); err != nil {
				return err
			}
			go s.attemptDelivery(d)
			return nil
		}
	}
	return errors.New("找不到该通知记录")
}

func (s *MonitorService) dispatchChannel(ctx context.Context, channel string, payload notificationPayload) error {
	s.mu.Lock()
	settings := s.settings
	tgBase := s.telegramAPIBase
	s.mu.Unlock()

	client, err := buildHTTPClient(settings, 15*time.Second)
	if err != nil {
		return err
	}
	switch channel {
	case "telegram":
		return sendTelegram(ctx, client, tgBase, settings, payload)
	case "bark":
		return sendBark(ctx, client, settings, payload)
	default:
		return errors.New("未知通知渠道")
	}
}

func (s *MonitorService) processDueDeliveries(now time.Time) {
	due, err := s.store.ListDueDeliveries(context.Background(), now)
	if err != nil {
		return
	}
	for _, d := range due {
		go s.attemptDelivery(d)
	}
}

func (s *MonitorService) attemptDelivery(d DeliveryRecord) {
	s.mu.Lock()
	if s.deliveryActive[d.ID] {
		s.mu.Unlock()
		return
	}
	s.deliveryActive[d.ID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.deliveryActive, d.ID)
		s.mu.Unlock()
	}()

	var payload notificationPayload
	_ = json.Unmarshal([]byte(d.PayloadJSON), &payload)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	err := s.dispatchChannel(ctx, d.Channel, payload)
	now := time.Now()
	d.Attempts++
	d.UpdatedAt = now
	if err == nil {
		d.Status = "sent"
		d.LastError = ""
		d.NextAttemptAt = time.Time{}
	} else {
		s.mu.Lock()
		settings := s.settings
		s.mu.Unlock()
		d.LastError = redactSecrets(settings, err.Error())
		maxAttempts := d.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = 3
		}
		if d.Attempts < maxAttempts {
			d.Status = "pending"
			d.NextAttemptAt = now.Add(deliveryBackoff(d.Attempts))
		} else {
			d.Status = "failed"
			d.NextAttemptAt = time.Time{}
		}
	}
	_ = s.store.SaveDelivery(context.Background(), d)
}

// ---- Helpers ----

func nextRun(event Event, now time.Time) time.Time {
	if event.Schedule.Kind == "once" {
		if event.Schedule.StartAt != "" {
			if t, err := time.Parse(time.RFC3339, event.Schedule.StartAt); err == nil && t.After(now) {
				return t
			}
		}
		return now
	}
	interval := time.Duration(event.Schedule.EverySeconds) * time.Second
	if interval < time.Second {
		interval = time.Second
	}
	return now.Add(interval)
}

func compactJSON(value json.RawMessage) string {
	if len(value) == 0 {
		return "{}"
	}
	var compact bytes.Buffer
	if json.Compact(&compact, value) != nil {
		return "{}"
	}
	return compact.String()
}

func randomID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", b)
}
