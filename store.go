package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const settingsKeyApp = "app_settings"

// Store wraps MyGo's SQLite database for events, state, runs, deliveries, and settings.
type Store struct {
	db *sqlite.DB
}

func openStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	ctx := context.Background()
	db, err := sqlite.Open(ctx, dbPath, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA foreign_keys = ON`,
		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			version TEXT NOT NULL DEFAULT '',
			file_name TEXT NOT NULL,
			package_dir TEXT NOT NULL,
			script_path TEXT NOT NULL,
			runtime TEXT NOT NULL,
			status TEXT NOT NULL,
			schedule_kind TEXT NOT NULL,
			every_seconds INTEGER NOT NULL DEFAULT 300,
			start_at TEXT NOT NULL DEFAULT '',
			on_match TEXT NOT NULL DEFAULT 'stop',
			on_error TEXT NOT NULL DEFAULT 'continue',
			error_threshold INTEGER NOT NULL DEFAULT 3,
			timeout_second INTEGER NOT NULL DEFAULT 30,
			notify_channels TEXT NOT NULL DEFAULT '[]',
			notify_policy TEXT NOT NULL DEFAULT 'first_match',
			notify_cooldown_seconds INTEGER NOT NULL DEFAULT 0,
			config_json TEXT NOT NULL DEFAULT '{}',
			readme TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			archived_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS event_state (
			event_id TEXT PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
			last_state_json TEXT NOT NULL DEFAULT '{}',
			last_data_json TEXT NOT NULL DEFAULT '{}',
			last_fingerprint TEXT NOT NULL DEFAULT '',
			last_notified_fingerprint TEXT NOT NULL DEFAULT '',
			last_notified_at TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT '',
			last_summary TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT '',
			consecutive_errors INTEGER NOT NULL DEFAULT 0,
			run_count INTEGER NOT NULL DEFAULT 0,
			last_run_at TEXT NOT NULL DEFAULT '',
			next_run_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY,
			event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL,
			status TEXT NOT NULL,
			exit_code INTEGER NOT NULL DEFAULT 0,
			summary TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			stdout_excerpt TEXT NOT NULL DEFAULT '',
			stderr_excerpt TEXT NOT NULL DEFAULT '',
			log_path TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_event_started ON runs(event_id, started_at DESC)`,
		`CREATE TABLE IF NOT EXISTS deliveries (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL,
			event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
			channel TEXT NOT NULL,
			status TEXT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 3,
			next_attempt_at TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT '',
			payload_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_deliveries_pending ON deliveries(status, next_attempt_at)`,
		`CREATE INDEX IF NOT EXISTS idx_deliveries_event ON deliveries(event_id, created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value_json TEXT NOT NULL
		)`,
	}
	for _, stmt := range statements {
		if _, err := s.db.Execute(ctx, stmt); err != nil {
			return fmt.Errorf("migrate sqlite: %w", err)
		}
	}
	return nil
}

func (s *Store) SaveEvent(ctx context.Context, e Event) error {
	channelsJSON, _ := json.Marshal(normalizeChannels(e.NotifyChannels))
	if e.ErrorThreshold <= 0 {
		e.ErrorThreshold = 3
	}
	if e.NotifyPolicy == "" {
		e.NotifyPolicy = "first_match"
	}
	if strings.TrimSpace(e.ConfigJSON) == "" {
		e.ConfigJSON = "{}"
	}
	if strings.TrimSpace(e.LastStateJSON) == "" {
		e.LastStateJSON = "{}"
	}
	if strings.TrimSpace(e.LastDataJSON) == "" {
		e.LastDataJSON = "{}"
	}
	_, err := s.db.Transaction(ctx, []sqlite.Statement{
		{
			SQL: `INSERT INTO events (
				id, name, description, version, file_name, package_dir, script_path, runtime, status,
				schedule_kind, every_seconds, start_at, on_match, on_error, error_threshold,
				timeout_second, notify_channels, notify_policy, notify_cooldown_seconds,
				config_json, readme, created_at, archived_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name=excluded.name,
				description=excluded.description,
				version=excluded.version,
				file_name=excluded.file_name,
				package_dir=excluded.package_dir,
				script_path=excluded.script_path,
				runtime=excluded.runtime,
				status=excluded.status,
				schedule_kind=excluded.schedule_kind,
				every_seconds=excluded.every_seconds,
				start_at=excluded.start_at,
				on_match=excluded.on_match,
				on_error=excluded.on_error,
				error_threshold=excluded.error_threshold,
				timeout_second=excluded.timeout_second,
				notify_channels=excluded.notify_channels,
				notify_policy=excluded.notify_policy,
				notify_cooldown_seconds=excluded.notify_cooldown_seconds,
				config_json=excluded.config_json,
				readme=excluded.readme,
				archived_at=excluded.archived_at`,
			Args: []any{
				e.ID, e.Name, e.Description, e.Version, e.FileName, e.PackageDir, e.ScriptPath, e.Runtime, e.Status,
				e.Schedule.Kind, e.Schedule.EverySeconds, e.Schedule.StartAt, e.OnMatch, e.OnError, int64(e.ErrorThreshold),
				e.TimeoutSecond, string(channelsJSON), e.NotifyPolicy, e.NotifyCooldownSeconds,
				e.ConfigJSON, e.Readme, formatTime(e.CreatedAt), formatTime(e.ArchivedAt),
			},
		},
		{
			SQL: `INSERT INTO event_state (
				event_id, last_state_json, last_data_json, last_fingerprint,
				last_notified_fingerprint, last_notified_at, last_status, last_summary,
				last_error, consecutive_errors, run_count, last_run_at, next_run_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(event_id) DO UPDATE SET
				last_state_json=excluded.last_state_json,
				last_data_json=excluded.last_data_json,
				last_fingerprint=excluded.last_fingerprint,
				last_notified_fingerprint=excluded.last_notified_fingerprint,
				last_notified_at=excluded.last_notified_at,
				last_status=excluded.last_status,
				last_summary=excluded.last_summary,
				last_error=excluded.last_error,
				consecutive_errors=excluded.consecutive_errors,
				run_count=excluded.run_count,
				last_run_at=excluded.last_run_at,
				next_run_at=excluded.next_run_at`,
			Args: []any{
				e.ID, e.LastStateJSON, e.LastDataJSON, e.LastFingerprint,
				e.LastNotifiedFingerprint, formatTime(e.LastNotifiedAt), e.LastStatus, e.LastSummary,
				e.LastError, int64(e.ConsecutiveErrors), int64(e.RunCount), formatTime(e.LastRunAt), formatTime(e.NextRunAt),
			},
		},
	})
	return err
}

func (s *Store) LoadEvents(ctx context.Context) ([]Event, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			e.id, e.name, e.description, e.version, e.file_name, e.package_dir, e.script_path, e.runtime, e.status,
			e.schedule_kind, e.every_seconds, e.start_at, e.on_match, e.on_error, e.error_threshold,
			e.timeout_second, e.notify_channels, e.notify_policy, e.notify_cooldown_seconds,
			e.config_json, e.readme, e.created_at, e.archived_at,
			COALESCE(st.last_state_json, '{}'), COALESCE(st.last_data_json, '{}'),
			COALESCE(st.last_fingerprint, ''), COALESCE(st.last_notified_fingerprint, ''),
			COALESCE(st.last_notified_at, ''), COALESCE(st.last_status, ''), COALESCE(st.last_summary, ''),
			COALESCE(st.last_error, ''), COALESCE(st.consecutive_errors, 0), COALESCE(st.run_count, 0),
			COALESCE(st.last_run_at, ''), COALESCE(st.next_run_at, '')
		FROM events e
		LEFT JOIN event_state st ON st.event_id = e.id
		ORDER BY e.created_at DESC`)
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(rows.Values))
	for _, r := range rows.Values {
		var channels []string
		_ = json.Unmarshal([]byte(asString(r[16])), &channels)
		if channels == nil {
			channels = []string{}
		}
		e := Event{
			ID:                      asString(r[0]),
			Name:                    asString(r[1]),
			Description:             asString(r[2]),
			Version:                 asString(r[3]),
			FileName:                asString(r[4]),
			PackageDir:              asString(r[5]),
			ScriptPath:              asString(r[6]),
			Runtime:                 asString(r[7]),
			Status:                  asString(r[8]),
			Schedule:                Schedule{Kind: asString(r[9]), EverySeconds: asInt64(r[10]), StartAt: asString(r[11])},
			OnMatch:                 asString(r[12]),
			OnError:                 asString(r[13]),
			ErrorThreshold:          int(asInt64(r[14])),
			TimeoutSecond:           asInt64(r[15]),
			NotifyChannels:          channels,
			NotifyPolicy:            asString(r[17]),
			NotifyCooldownSeconds:   asInt64(r[18]),
			ConfigJSON:              asString(r[19]),
			Readme:                  asString(r[20]),
			CreatedAt:               parseTime(asString(r[21])),
			ArchivedAt:              parseTime(asString(r[22])),
			LastStateJSON:           asString(r[23]),
			LastDataJSON:            asString(r[24]),
			LastFingerprint:         asString(r[25]),
			LastNotifiedFingerprint: asString(r[26]),
			LastNotifiedAt:          parseTime(asString(r[27])),
			LastStatus:              asString(r[28]),
			LastSummary:             asString(r[29]),
			LastError:               asString(r[30]),
			ConsecutiveErrors:       int(asInt64(r[31])),
			RunCount:                int(asInt64(r[32])),
			LastRunAt:               parseTime(asString(r[33])),
			NextRunAt:               parseTime(asString(r[34])),
		}
		if e.ErrorThreshold <= 0 {
			e.ErrorThreshold = 3
		}
		if e.NotifyPolicy == "" {
			e.NotifyPolicy = "first_match"
		}
		events = append(events, e)
	}
	return events, nil
}

func (s *Store) DeleteEvent(ctx context.Context, id string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM events WHERE id = ?`, id)
	return err
}

func (s *Store) InsertRun(ctx context.Context, run RunRecord) error {
	_, err := s.db.Execute(ctx, `
		INSERT INTO runs (
			id, event_id, started_at, finished_at, status, exit_code,
			summary, error, stdout_excerpt, stderr_excerpt, log_path, duration_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.EventID, formatTime(run.StartedAt), formatTime(run.FinishedAt), run.Status, int64(run.ExitCode),
		run.Summary, run.Error, run.StdoutExcerpt, run.StderrExcerpt, run.LogPath, run.DurationMs,
	)
	if err != nil {
		return err
	}
	// Trim very old run history per event to keep DB compact (retain latest 200 per event).
	_, _ = s.db.Execute(ctx, `
		DELETE FROM runs WHERE event_id = ? AND id NOT IN (
			SELECT id FROM runs WHERE event_id = ? ORDER BY started_at DESC LIMIT 200
		)`, run.EventID, run.EventID)
	return nil
}

func (s *Store) ListRuns(ctx context.Context, eventID string, limit int) ([]RunRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	var (
		rows sqlite.Rows
		err  error
	)
	if eventID != "" {
		rows, err = s.db.Query(ctx, `
			SELECT id, event_id, started_at, finished_at, status, exit_code,
			       summary, error, stdout_excerpt, stderr_excerpt, log_path, duration_ms
			FROM runs WHERE event_id = ? ORDER BY started_at DESC LIMIT ?`, eventID, int64(limit))
	} else {
		rows, err = s.db.Query(ctx, `
			SELECT id, event_id, started_at, finished_at, status, exit_code,
			       summary, error, stdout_excerpt, stderr_excerpt, log_path, duration_ms
			FROM runs ORDER BY started_at DESC LIMIT ?`, int64(limit))
	}
	if err != nil {
		return nil, err
	}
	result := make([]RunRecord, 0, len(rows.Values))
	for _, r := range rows.Values {
		result = append(result, RunRecord{
			ID:            asString(r[0]),
			EventID:       asString(r[1]),
			StartedAt:     parseTime(asString(r[2])),
			FinishedAt:    parseTime(asString(r[3])),
			Status:        asString(r[4]),
			ExitCode:      int(asInt64(r[5])),
			Summary:       asString(r[6]),
			Error:         asString(r[7]),
			StdoutExcerpt: asString(r[8]),
			StderrExcerpt: asString(r[9]),
			LogPath:       asString(r[10]),
			DurationMs:    asInt64(r[11]),
		})
	}
	return result, nil
}

func (s *Store) GetRun(ctx context.Context, runID string) (RunRecord, bool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, event_id, started_at, finished_at, status, exit_code,
		       summary, error, stdout_excerpt, stderr_excerpt, log_path, duration_ms
		FROM runs WHERE id = ? LIMIT 1`, runID)
	if err != nil {
		return RunRecord{}, false, err
	}
	if len(rows.Values) == 0 {
		return RunRecord{}, false, nil
	}
	r := rows.Values[0]
	return RunRecord{
		ID:            asString(r[0]),
		EventID:       asString(r[1]),
		StartedAt:     parseTime(asString(r[2])),
		FinishedAt:    parseTime(asString(r[3])),
		Status:        asString(r[4]),
		ExitCode:      int(asInt64(r[5])),
		Summary:       asString(r[6]),
		Error:         asString(r[7]),
		StdoutExcerpt: asString(r[8]),
		StderrExcerpt: asString(r[9]),
		LogPath:       asString(r[10]),
		DurationMs:    asInt64(r[11]),
	}, true, nil
}

func (s *Store) SaveDelivery(ctx context.Context, d DeliveryRecord) error {
	_, err := s.db.Execute(ctx, `
		INSERT INTO deliveries (
			id, run_id, event_id, channel, status, attempts, max_attempts,
			next_attempt_at, last_error, payload_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status=excluded.status,
			attempts=excluded.attempts,
			max_attempts=excluded.max_attempts,
			next_attempt_at=excluded.next_attempt_at,
			last_error=excluded.last_error,
			payload_json=excluded.payload_json,
			updated_at=excluded.updated_at`,
		d.ID, d.RunID, d.EventID, d.Channel, d.Status, int64(d.Attempts), int64(d.MaxAttempts),
		formatTime(d.NextAttemptAt), d.LastError, d.PayloadJSON, formatTime(d.CreatedAt), formatTime(d.UpdatedAt),
	)
	return err
}

func (s *Store) GetDelivery(ctx context.Context, deliveryID string) (DeliveryRecord, bool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, event_id, channel, status, attempts, max_attempts,
		       next_attempt_at, last_error, payload_json, created_at, updated_at
		FROM deliveries WHERE id = ? LIMIT 1`, deliveryID)
	if err != nil {
		return DeliveryRecord{}, false, err
	}
	list := scanDeliveries(rows)
	if len(list) == 0 {
		return DeliveryRecord{}, false, nil
	}
	return list[0], true, nil
}

func (s *Store) ListDeliveries(ctx context.Context, eventID string, limit int) ([]DeliveryRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	var (
		rows sqlite.Rows
		err  error
	)
	if eventID != "" {
		rows, err = s.db.Query(ctx, `
			SELECT id, run_id, event_id, channel, status, attempts, max_attempts,
			       next_attempt_at, last_error, payload_json, created_at, updated_at
			FROM deliveries WHERE event_id = ? ORDER BY created_at DESC LIMIT ?`, eventID, int64(limit))
	} else {
		rows, err = s.db.Query(ctx, `
			SELECT id, run_id, event_id, channel, status, attempts, max_attempts,
			       next_attempt_at, last_error, payload_json, created_at, updated_at
			FROM deliveries ORDER BY created_at DESC LIMIT ?`, int64(limit))
	}
	if err != nil {
		return nil, err
	}
	return scanDeliveries(rows), nil
}

func (s *Store) ListDueDeliveries(ctx context.Context, now time.Time) ([]DeliveryRecord, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, run_id, event_id, channel, status, attempts, max_attempts,
		       next_attempt_at, last_error, payload_json, created_at, updated_at
		FROM deliveries
		WHERE status = 'pending' AND (next_attempt_at = '' OR next_attempt_at <= ?)
		ORDER BY created_at ASC LIMIT 20`, formatTime(now))
	if err != nil {
		return nil, err
	}
	return scanDeliveries(rows), nil
}

func scanDeliveries(rows sqlite.Rows) []DeliveryRecord {
	result := make([]DeliveryRecord, 0, len(rows.Values))
	for _, r := range rows.Values {
		result = append(result, DeliveryRecord{
			ID:            asString(r[0]),
			RunID:         asString(r[1]),
			EventID:       asString(r[2]),
			Channel:       asString(r[3]),
			Status:        asString(r[4]),
			Attempts:      int(asInt64(r[5])),
			MaxAttempts:   int(asInt64(r[6])),
			NextAttemptAt: parseTime(asString(r[7])),
			LastError:     asString(r[8]),
			PayloadJSON:   asString(r[9]),
			CreatedAt:     parseTime(asString(r[10])),
			UpdatedAt:     parseTime(asString(r[11])),
		})
	}
	return result
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	rows, err := s.db.Query(ctx, `SELECT value_json FROM settings WHERE key = ?`, key)
	if err != nil {
		return "", false, err
	}
	if len(rows.Values) == 0 {
		return "", false, nil
	}
	return asString(rows.Values[0][0]), true, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.Execute(ctx, `
		INSERT INTO settings (key, value_json) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json`,
		key, value,
	)
	return err
}

func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM settings WHERE key = ?`, key)
	return err
}

func (s *Store) LoadAppSettings(ctx context.Context) AppSettings {
	cfg := defaultAppSettings()
	raw, ok, err := s.GetSetting(ctx, settingsKeyApp)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return cfg
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	if cfg.Theme == "" {
		cfg.Theme = "system"
	}
	if cfg.ProxyMode == "" {
		cfg.ProxyMode = "system"
	}
	if cfg.DefaultTimeoutSec <= 0 {
		cfg.DefaultTimeoutSec = 30
	}
	if cfg.DefaultMaxRetries <= 0 {
		cfg.DefaultMaxRetries = 3
	}
	if cfg.MaxConcurrency <= 0 {
		cfg.MaxConcurrency = 4
	}
	if cfg.BarkServerURL == "" {
		cfg.BarkServerURL = "https://api.day.app"
	}
	if cfg.TelegramTemplate == "" {
		cfg.TelegramTemplate = defaultAppSettings().TelegramTemplate
	}
	return cfg
}

func (s *Store) SaveAppSettings(ctx context.Context, cfg AppSettings) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, settingsKeyApp, string(b))
}

// migrateLegacyJSON imports an old events.json file if the SQLite database has no events yet.
func (s *Store) migrateLegacyJSON(ctx context.Context, jsonPath string) {
	events, err := s.LoadEvents(ctx)
	if err != nil || len(events) > 0 {
		return
	}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		return
	}
	var legacy struct {
		Events []Event     `json:"events"`
		Runs   []RunRecord `json:"runs"`
	}
	if json.Unmarshal(b, &legacy) != nil {
		return
	}
	for _, e := range legacy.Events {
		if e.PackageDir == "" && e.ScriptPath != "" {
			e.PackageDir = filepath.Dir(e.ScriptPath)
		}
		if e.ErrorThreshold <= 0 {
			e.ErrorThreshold = 3
		}
		if e.NotifyPolicy == "" {
			e.NotifyPolicy = "first_match"
		}
		if e.NotifyChannels == nil {
			e.NotifyChannels = []string{}
		}
		if e.ConfigJSON == "" {
			e.ConfigJSON = "{}"
		}
		_ = s.SaveEvent(ctx, e)
	}
	for _, r := range legacy.Runs {
		_ = s.InsertRun(ctx, r)
	}
	_ = os.Rename(jsonPath, jsonPath+".migrated")
}

func normalizeChannels(channels []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(channels))
	for _, ch := range channels {
		ch = strings.ToLower(strings.TrimSpace(ch))
		if (ch == "telegram" || ch == "bark") && !seen[ch] {
			seen[ch] = true
			out = append(out, ch)
		}
	}
	return out
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
