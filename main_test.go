package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNextRunHonorsIntervalAndOnce(t *testing.T) {
	now := time.Now()
	run := nextRun(Event{Schedule: Schedule{Kind: "interval", EverySeconds: 5}}, now)
	if run.Before(now.Add(4*time.Second)) || run.After(now.Add(6*time.Second)) {
		t.Fatalf("next run %v is outside expected interval", run)
	}
	future := now.Add(2 * time.Minute).UTC().Truncate(time.Second)
	onceRun := nextRun(Event{Schedule: Schedule{Kind: "once", StartAt: future.Format(time.RFC3339)}}, now)
	if !onceRun.Equal(future) {
		t.Fatalf("expected %v, got %v", future, onceRun)
	}
}

func TestCompactJSONNormalizesState(t *testing.T) {
	if got := compactJSON([]byte(`{ "stock": 3 }`)); got != `{"stock":3}` {
		t.Fatalf("got %q", got)
	}
	if got := compactJSON([]byte("invalid")); got != "{}" {
		t.Fatalf("invalid JSON should become empty object, got %q", got)
	}
	if strings.TrimSpace(compactJSON(nil)) != "{}" {
		t.Fatal("empty state should become empty object")
	}
}

func TestRedactSecrets(t *testing.T) {
	cfg := defaultAppSettings()
	cfg.TelegramBotToken = "123456:SUPER_SECRET_TG_TOKEN"
	cfg.BarkKey = "MY_SECRET_BARK_KEY"
	cfg.ProxyPassword = "PROXY_PASS_999"

	redacted := redactSecrets(cfg, "failed calling bot123456:SUPER_SECRET_TG_TOKEN with PROXY_PASS_999 and MY_SECRET_BARK_KEY")
	if strings.Contains(redacted, "SUPER_SECRET_TG_TOKEN") || strings.Contains(redacted, "PROXY_PASS_999") || strings.Contains(redacted, "MY_SECRET_BARK_KEY") {
		t.Fatalf("redaction leaked secret: %s", redacted)
	}
}

func TestImportSingleScriptZipAndExportWithoutSecrets(t *testing.T) {
	dir := t.TempDir()
	svc, err := newMonitorServiceWithDir(dir)
	if err != nil {
		t.Fatalf("init service: %v", err)
	}
	defer svc.Shutdown()

	cfg := svc.GetSettings()
	cfg.TelegramBotToken = "SECRET_TOKEN_XYZ"
	if _, err := svc.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}

	// 1) Import single script.
	script := "#!/bin/sh\nprintf '%s\\n' '{\"status\":\"not_matched\",\"summary\":\"ok\",\"state\":{\"n\":1}}'\n"
	ev, err := svc.ImportScript("check_stock.sh", base64.StdEncoding.EncodeToString([]byte(script)))
	if err != nil {
		t.Fatalf("import single script: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ev.PackageDir, "manifest.json")); err != nil {
		t.Fatalf("single script import must generate manifest.json: %v", err)
	}
	res, err := svc.TestEventScript(ev.ID)
	if err != nil || res.Status != "not_matched" || res.Summary != "ok" {
		t.Fatalf("unexpected test result: %+v err=%v", res, err)
	}

	// 2) Import zip package with helper file and README.
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	addFile := func(name, content string) {
		w, e := zw.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = w.Write([]byte(content))
	}
	addFile("my-pkg/manifest.json", `{"schema_version":1,"name":"Zip Monitor","entry":"monitor","runtime":"shell","timeout_seconds":10,"default_schedule":{"kind":"interval","every_seconds":45}}`)
	addFile("my-pkg/helper.txt", "helper-value")
	addFile("my-pkg/README.md", "# Demo README")
	addFile("my-pkg/monitor", "#!/bin/sh\nval=$(cat helper.txt)\nprintf '{\"status\":\"matched\",\"summary\":\"%s\"}\\n' \"$val\"\n")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	zipEv, err := svc.ImportPackage("my-pkg.zip", base64.StdEncoding.EncodeToString(zbuf.Bytes()))
	if err != nil {
		t.Fatalf("import zip: %v", err)
	}
	if zipEv.Schedule.EverySeconds != 45 || !strings.Contains(zipEv.Readme, "Demo README") {
		t.Fatalf("zip manifest/readme not loaded: %+v", zipEv)
	}
	zipRes, err := svc.TestEventScript(zipEv.ID)
	if err != nil || zipRes.Status != "matched" || zipRes.Summary != "helper-value" {
		t.Fatalf("zip helper file not preserved: %+v err=%v", zipRes, err)
	}

	// 3) Export zip must contain manifest & script, and never any secrets.
	exported, err := svc.ExportEventPackage(zipEv.ID)
	if err != nil {
		t.Fatalf("export zip: %v", err)
	}
	rawZip, err := base64.StdEncoding.DecodeString(exported.ContentBase64)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawZip, []byte("SECRET_TOKEN_XYZ")) {
		t.Fatal("exported zip must never contain secrets")
	}
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		t.Fatal(err)
	}
	foundManifest := false
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/manifest.json") {
			foundManifest = true
		}
	}
	if !foundManifest {
		t.Fatal("exported zip missing manifest.json")
	}
}

func TestScriptProtocolTimeoutProcessGroupAndStderr(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	cfg := defaultAppSettings()
	cfg.TelegramBotToken = "TOPSECRET_9876"

	// 1) Reads stdin previous_state & config, writes stderr and valid stdout.
	scriptPath := filepath.Join(dir, "ok.sh")
	scriptBody := `#!/bin/sh
input=$(cat)
echo "diag info TOPSECRET_9876" >&2
printf '{"status":"matched","summary":"got input","state":{"seen":true},"data":{"url":"https://example.com"},"fingerprint":"fp-1"}\n'
`
	if err := os.WriteFile(scriptPath, []byte(scriptBody), 0o700); err != nil {
		t.Fatal(err)
	}
	ev := Event{
		ID:            "ev1",
		ScriptPath:    scriptPath,
		Runtime:       "shell",
		TimeoutSecond: 5,
		LastStateJSON: `{"prev":1}`,
		ConfigJSON:    `{"min":2}`,
	}
	out := runEventScript(ev, "run1", time.Now(), cfg, logsDir)
	if out.Err != nil || out.Result.Status != "matched" || out.Result.Fingerprint != "fp-1" {
		t.Fatalf("unexpected script execution: %+v", out)
	}
	if strings.Contains(out.StderrExcerpt, "TOPSECRET_9876") || !strings.Contains(out.StderrExcerpt, "[REDACTED]") {
		t.Fatalf("stderr should redact secrets, got %q", out.StderrExcerpt)
	}
	logBytes, err := os.ReadFile(out.LogPath)
	if err != nil || strings.Contains(string(logBytes), "TOPSECRET_9876") {
		t.Fatalf("log file should exist and redact secrets: err=%v", err)
	}

	// 2) Timeout kills child process promptly.
	slowPath := filepath.Join(dir, "slow.sh")
	if err := os.WriteFile(slowPath, []byte("#!/bin/sh\nsleep 15\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	slowEv := Event{ID: "ev-slow", ScriptPath: slowPath, Runtime: "shell", TimeoutSecond: 1}
	start := time.Now()
	slowOut := runEventScript(slowEv, "run-slow", start, cfg, logsDir)
	if slowOut.Err == nil || !strings.Contains(slowOut.Err.Error(), "超时") {
		t.Fatalf("expected timeout error, got %+v", slowOut)
	}
	if time.Since(start) > 4*time.Second {
		t.Fatalf("timeout took too long: %v", time.Since(start))
	}

	// 3) Non-zero exit captures exit code and stderr.
	failPath := filepath.Join(dir, "fail.sh")
	if err := os.WriteFile(failPath, []byte("#!/bin/sh\necho 'boom detail' >&2\nexit 7\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	failOut := runEventScript(Event{ID: "ev-fail", ScriptPath: failPath, Runtime: "shell", TimeoutSecond: 3}, "run-fail", time.Now(), cfg, logsDir)
	if failOut.ExitCode != 7 || failOut.Err == nil || !strings.Contains(failOut.Err.Error(), "boom detail") {
		t.Fatalf("expected exit code 7 and stderr detail, got %+v", failOut)
	}
}

func TestRestartPersistenceArchiveAndNoConcurrentOverlap(t *testing.T) {
	dir := t.TempDir()
	svc, err := newMonitorServiceWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	script := "#!/bin/sh\nsleep 0.3\nprintf '{\"status\":\"not_matched\",\"summary\":\"tick\",\"state\":{\"count\":1}}\\n'\n"
	ev, err := svc.ImportScript("tick.sh", base64.StdEncoding.EncodeToString([]byte(script)))
	if err != nil {
		t.Fatal(err)
	}
	ev, err = svc.SetEventActive(ev.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	savedNextRun := ev.NextRunAt

	// Overlapping manual run must be rejected.
	if err := svc.RunEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunEvent(ev.ID); err == nil {
		t.Fatal("concurrent execution of same event must be rejected")
	}

	// Wait for run to finish.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runs := svc.ListRuns(ev.ID)
		if len(runs) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	svc.Shutdown()

	// Reopen service from same directory to simulate app restart.
	svc2, err := newMonitorServiceWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc2.Shutdown()

	events := svc2.ListEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 persisted event, got %d", len(events))
	}
	if events[0].Status != StatusActive || events[0].LastStateJSON != `{"count":1}` {
		t.Fatalf("persisted state mismatch: %+v", events[0])
	}
	if events[0].NextRunAt.IsZero() || !events[0].NextRunAt.Equal(savedNextRun) {
		t.Fatalf("manual run or restart altered NextRunAt: got %v want %v", events[0].NextRunAt, savedNextRun)
	}

	// Archive prevents execution; restore brings back to paused.
	if err := svc2.ArchiveEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc2.RunEvent(ev.ID); err == nil {
		t.Fatal("archived event must not run")
	}
	restored, err := svc2.RestoreEvent(ev.ID)
	if err != nil || restored.Status != StatusPaused {
		t.Fatalf("restore failed: %+v err=%v", restored, err)
	}
}

func TestNotificationsIndependentChannelsDedupAndRetry(t *testing.T) {
	var tgHits atomic.Int32
	var barkHits atomic.Int32
	var barkFail atomic.Bool
	barkFail.Store(true)

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tgHits.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "库存恢复") && !strings.Contains(string(body), "测试通知") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	barkServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		barkHits.Add(1)
		if barkFail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary error"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer barkServer.Close()

	dir := t.TempDir()
	svc, err := newMonitorServiceWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Shutdown()
	svc.telegramAPIBase = tgServer.URL

	cfg := svc.GetSettings()
	cfg.ProxyMode = "off"
	cfg.TelegramBotToken = "111:TOKEN_TG"
	cfg.TelegramChatID = "10001"
	cfg.BarkServerURL = barkServer.URL
	cfg.BarkKey = "KEY_BARK"
	cfg.SystemNotify = false
	if _, err := svc.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}

	// Direct test notification works immediately without any lock/unlock.
	if err := svc.TestNotification("telegram"); err != nil {
		t.Fatalf("test notification failed: %v", err)
	}
	if tgHits.Load() != 1 {
		t.Fatalf("expected 1 telegram test hit, got %d", tgHits.Load())
	}

	// Import matched event with both channels, on_change dedup, onMatch=continue.
	script := "#!/bin/sh\nprintf '{\"status\":\"matched\",\"summary\":\"库存恢复\",\"fingerprint\":\"stock:3\",\"data\":{\"url\":\"https://example.com\"}}\\n'\n"
	ev, err := svc.ImportScript("stock.sh", base64.StdEncoding.EncodeToString([]byte(script)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateEventSettings(ev.ID, ScheduleSettings{
		Name:           "库存监控",
		Kind:           "interval",
		EverySeconds:   60,
		OnMatch:        "continue",
		OnError:        "continue",
		ErrorThreshold: 3,
		TimeoutSecond:  5,
		NotifyChannels: []string{"telegram", "bark"},
		NotifyPolicy:   "on_change",
	})
	if err != nil {
		t.Fatal(err)
	}

	// First run: Telegram succeeds, Bark fails independently and stays pending for retry.
	if err := svc.RunEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ds := svc.ListDeliveries(ev.ID)
		if len(ds) == 2 && ds[0].Attempts > 0 && ds[1].Attempts > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	ds := svc.ListDeliveries(ev.ID)
	if len(ds) != 2 {
		t.Fatalf("expected 2 deliveries, got %d", len(ds))
	}
	byCh := map[string]DeliveryRecord{}
	for _, d := range ds {
		byCh[d.Channel] = d
	}
	if byCh["telegram"].Status != "sent" {
		t.Fatalf("expected telegram sent, got %+v", byCh["telegram"])
	}
	if byCh["bark"].Status != "pending" || byCh["bark"].Attempts != 1 {
		t.Fatalf("expected bark pending retry after 1 failure, got %+v", byCh["bark"])
	}

	// Second run with identical fingerprint must NOT enqueue duplicate notifications (on_change).
	if err := svc.RunEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if len(svc.ListDeliveries(ev.ID)) != 2 {
		t.Fatalf("on_change should deduplicate identical fingerprint, got %d deliveries", len(svc.ListDeliveries(ev.ID)))
	}

	// Bark recovers and manual retry succeeds.
	barkFail.Store(false)
	if err := svc.RetryDelivery(byCh["bark"].ID); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, d := range svc.ListDeliveries(ev.ID) {
			if d.Channel == "bark" && d.Status == "sent" {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("bark delivery did not succeed after retry")
}

func TestProxyModesAndScriptEnv(t *testing.T) {
	// Off mode strips proxy env vars.
	offCfg := defaultAppSettings()
	offCfg.ProxyMode = "off"
	envOff := buildScriptEnv([]string{"PATH=/usr/bin", "HTTP_PROXY=http://ambient:8080"}, "e1", "r1", offCfg)
	for _, kv := range envOff {
		if strings.HasPrefix(kv, "HTTP_PROXY=") || strings.HasPrefix(kv, "HTTPS_PROXY=") {
			t.Fatalf("off mode should strip proxy env, found %s", kv)
		}
	}

	// Custom mode injects proxy URL with credentials.
	customCfg := defaultAppSettings()
	customCfg.ProxyMode = "custom"
	customCfg.ProxyURL = "socks5://127.0.0.1:1080"
	customCfg.ProxyUsername = "u"
	customCfg.ProxyPassword = "p"
	envCustom := buildScriptEnv([]string{"PATH=/usr/bin"}, "e1", "r1", customCfg)
	found := false
	for _, kv := range envCustom {
		if kv == "ALL_PROXY=socks5://u:p@127.0.0.1:1080" {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom mode did not inject expected ALL_PROXY: %v", envCustom)
	}

	// Ensure custom HTTP client builds cleanly.
	if _, err := buildHTTPClient(customCfg, 5*time.Second); err != nil {
		t.Fatalf("buildHTTPClient custom failed: %v", err)
	}
}

func TestShouldNotifyPolicies(t *testing.T) {
	now := time.Now()
	matched := scriptResult{Status: "matched", Summary: "hit", Fingerprint: "fp1"}
	notMatched := scriptResult{Status: "not_matched", Summary: "miss"}

	ev := Event{NotifyChannels: []string{"telegram"}, NotifyPolicy: "first_match"}
	if ok, _ := shouldNotify(ev, notMatched, now); ok {
		t.Fatal("not_matched must never notify")
	}
	if ok, _ := shouldNotify(ev, matched, now); !ok {
		t.Fatal("first_match should notify first time")
	}
	ev.LastNotifiedAt = now
	if ok, _ := shouldNotify(ev, matched, now.Add(time.Minute)); ok {
		t.Fatal("first_match must not notify second time")
	}

	// every_match with cooldown.
	ev2 := Event{
		NotifyChannels:        []string{"bark"},
		NotifyPolicy:          "every_match",
		NotifyCooldownSeconds: 60,
		LastNotifiedAt:        now,
	}
	if ok, _ := shouldNotify(ev2, matched, now.Add(30*time.Second)); ok {
		t.Fatal("cooldown should suppress notification")
	}
	if ok, _ := shouldNotify(ev2, matched, now.Add(61*time.Second)); !ok {
		t.Fatal("after cooldown should notify again")
	}

	// Verify scriptInput JSON marshal shape.
	raw, _ := json.Marshal(scriptInput{EventID: "e", RunID: "r", Now: now.UTC().Format(time.RFC3339), PreviousState: json.RawMessage(`{}`), Config: json.RawMessage(`{}`)})
	if !strings.Contains(string(raw), `"config":{}`) {
		t.Fatalf("scriptInput missing config field: %s", string(raw))
	}
}
