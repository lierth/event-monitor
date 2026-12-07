package main

import "time"

// Event status constants.
const (
	StatusDraft          = "draft"
	StatusActive         = "active"
	StatusPaused         = "paused"
	StatusMatchedStopped = "matched_stopped"
	StatusCompleted      = "completed"
	StatusErrorPaused    = "error_paused"
	StatusArchived       = "archived"
)

// Schedule defines when an event should execute.
type Schedule struct {
	Kind         string `json:"kind"`         // "once" | "interval"
	EverySeconds int64  `json:"everySeconds"` // interval period in seconds
	StartAt      string `json:"startAt"`      // RFC3339 timestamp for "once"
}

// Event combines event metadata, configuration, and current runtime state.
type Event struct {
	ID                    string    `json:"id"`
	Name                  string    `json:"name"`
	Description           string    `json:"description"`
	Version               string    `json:"version"`
	FileName              string    `json:"fileName"`
	PackageDir            string    `json:"packageDir"`
	ScriptPath            string    `json:"scriptPath"`
	Runtime               string    `json:"runtime"` // "shell" | "executable"
	Status                string    `json:"status"`
	Schedule              Schedule  `json:"schedule"`
	OnMatch               string    `json:"onMatch"` // "stop" | "continue"
	OnError               string    `json:"onError"` // "retry" | "continue" | "pause"
	ErrorThreshold        int       `json:"errorThreshold"`
	TimeoutSecond         int64     `json:"timeoutSecond"`
	NotifyChannels        []string  `json:"notifyChannels"` // ["telegram", "bark"]
	NotifyPolicy          string    `json:"notifyPolicy"`   // "first_match" | "on_change" | "every_match"
	NotifyCooldownSeconds int64     `json:"notifyCooldownSeconds"`
	ConfigJSON            string    `json:"configJson"`
	Readme                string    `json:"readme"`
	CreatedAt             time.Time `json:"createdAt"`
	ArchivedAt            time.Time `json:"archivedAt"`

	// Runtime state (persisted in event_state table).
	NextRunAt               time.Time `json:"nextRunAt"`
	LastRunAt               time.Time `json:"lastRunAt"`
	RunCount                int       `json:"runCount"`
	ConsecutiveErrors       int       `json:"consecutiveErrors"`
	LastStatus              string    `json:"lastStatus"`
	LastSummary             string    `json:"lastSummary"`
	LastFingerprint         string    `json:"lastFingerprint"`
	LastNotifiedFingerprint string    `json:"lastNotifiedFingerprint"`
	LastNotifiedAt          time.Time `json:"lastNotifiedAt"`
	LastStateJSON           string    `json:"lastStateJson"`
	LastDataJSON            string    `json:"lastDataJson"`
	LastError               string    `json:"lastError"`
	IsRunning               bool      `json:"isRunning"`
}

// ScheduleSettings holds user-editable event settings.
type ScheduleSettings struct {
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	Kind                  string   `json:"kind"`
	EverySeconds          int64    `json:"everySeconds"`
	StartAt               string   `json:"startAt"`
	OnMatch               string   `json:"onMatch"`
	OnError               string   `json:"onError"`
	ErrorThreshold        int      `json:"errorThreshold"`
	TimeoutSecond         int64    `json:"timeoutSecond"`
	NotifyChannels        []string `json:"notifyChannels"`
	NotifyPolicy          string   `json:"notifyPolicy"`
	NotifyCooldownSeconds int64    `json:"notifyCooldownSeconds"`
	ConfigJSON            string   `json:"configJson"`
}

// RunRecord captures one execution of an event script.
type RunRecord struct {
	ID            string    `json:"id"`
	EventID       string    `json:"eventId"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	Status        string    `json:"status"` // "matched" | "not_matched" | "error"
	ExitCode      int       `json:"exitCode"`
	Summary       string    `json:"summary"`
	Error         string    `json:"error"`
	StdoutExcerpt string    `json:"stdoutExcerpt"`
	StderrExcerpt string    `json:"stderrExcerpt"`
	LogPath       string    `json:"logPath"`
	DurationMs    int64     `json:"durationMs"`
}

// DeliveryRecord tracks one notification attempt for one channel.
type DeliveryRecord struct {
	ID            string    `json:"id"`
	RunID         string    `json:"runId"`
	EventID       string    `json:"eventId"`
	Channel       string    `json:"channel"` // "telegram" | "bark"
	Status        string    `json:"status"`  // "pending" | "sent" | "failed"
	Attempts      int       `json:"attempts"`
	MaxAttempts   int       `json:"maxAttempts"`
	NextAttemptAt time.Time `json:"nextAttemptAt"`
	LastError     string    `json:"lastError"`
	PayloadJSON   string    `json:"payloadJson"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// AppSettings holds local application settings.
type AppSettings struct {
	Theme             string `json:"theme"`             // "system" | "light" | "dark"
	ProxyMode         string `json:"proxyMode"`         // "system" | "off" | "custom"
	ProxyURL          string `json:"proxyUrl"`          // e.g. http://127.0.0.1:7890 or socks5://127.0.0.1:1080
	ProxyUsername     string `json:"proxyUsername"`
	ProxyPassword     string `json:"proxyPassword"`
	LaunchAtLogin     bool   `json:"launchAtLogin"`
	ShowInMenuBar     bool   `json:"showInMenuBar"`
	DefaultTimeoutSec int64  `json:"defaultTimeoutSec"`
	DefaultMaxRetries int    `json:"defaultMaxRetries"`
	MaxConcurrency    int    `json:"maxConcurrency"`
	TelegramBotToken  string `json:"telegramBotToken"`
	TelegramChatID    string `json:"telegramChatId"`
	TelegramTemplate  string `json:"telegramTemplate"`
	BarkServerURL     string `json:"barkServerUrl"`
	BarkKey           string `json:"barkKey"`
	BarkLevel         string `json:"barkLevel"` // "active" | "timeSensitive" | "passive"
	BarkGroup         string `json:"barkGroup"`
	SystemNotify      bool   `json:"systemNotify"`
	AutoCheckUpdates  bool   `json:"autoCheckUpdates"`
}

func defaultAppSettings() AppSettings {
	return AppSettings{
		Theme:             "system",
		ProxyMode:         "system",
		ProxyURL:          "",
		LaunchAtLogin:     false,
		ShowInMenuBar:     true,
		DefaultTimeoutSec: 30,
		DefaultMaxRetries: 3,
		MaxConcurrency:    4,
		TelegramBotToken:  "",
		TelegramChatID:    "",
		TelegramTemplate:  "[Event Monitor] {{event}}\n状态: {{summary}}\n时间: {{time}}{{urlLine}}",
		BarkServerURL:     "https://api.day.app",
		BarkKey:           "",
		BarkLevel:         "active",
		BarkGroup:         "Event Monitor",
		SystemNotify:      true,
		AutoCheckUpdates:  true,
	}
}

// TestScriptResult returns the full dry-run output of an event script.
type TestScriptResult struct {
	Status        string `json:"status"`
	ExitCode      int    `json:"exitCode"`
	Summary       string `json:"summary"`
	Error         string `json:"error"`
	Fingerprint   string `json:"fingerprint"`
	StateJSON     string `json:"stateJson"`
	DataJSON      string `json:"dataJson"`
	StdoutExcerpt string `json:"stdoutExcerpt"`
	StderrExcerpt string `json:"stderrExcerpt"`
	DurationMs    int64  `json:"durationMs"`
}

// ExportResult holds a zipped event package (never contains settings/tokens).
type ExportResult struct {
	FileName      string `json:"fileName"`
	ContentBase64 string `json:"contentBase64"`
}

// TraySummary summarizes live counts for the menu bar and header.
type TraySummary struct {
	ActiveCount  int `json:"activeCount"`
	RunningCount int `json:"runningCount"`
	MatchedCount int `json:"matchedCount"`
	ErrorCount   int `json:"errorCount"`
	PausedCount  int `json:"pausedCount"`
}

// UpdateInfo describes the result of checking GitHub Releases for a newer version.
type UpdateInfo struct {
	CurrentVersion      string `json:"currentVersion"`
	LatestVersion       string `json:"latestVersion"`
	HasUpdate           bool   `json:"hasUpdate"`
	ReleaseName         string `json:"releaseName"`
	ReleaseNotes        string `json:"releaseNotes"`
	ReleaseURL          string `json:"releaseUrl"`
	PublishedAt         string `json:"publishedAt"`
	AssetName           string `json:"assetName"`
	DownloadURL         string `json:"downloadUrl"`
	AssetSize           int64  `json:"assetSize"`
	SumsURL             string `json:"sumsUrl"`
	CanAutoInstall      bool   `json:"canAutoInstall"`
	CannotInstallReason string `json:"cannotInstallReason"`
}

// UpdateProgress reports live progress during one-click download and installation.
type UpdateProgress struct {
	Stage           string `json:"stage"` // "idle" | "checking" | "downloading" | "verifying" | "installing" | "restarting" | "done" | "error"
	Percent         int    `json:"percent"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	TotalBytes      int64  `json:"totalBytes"`
	Message         string `json:"message"`
	Error           string `json:"error"`
}
