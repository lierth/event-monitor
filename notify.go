package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type notificationPayload struct {
	EventID     string `json:"eventId"`
	EventName   string `json:"eventName"`
	RunID       string `json:"runId"`
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	Fingerprint string `json:"fingerprint"`
	Time        string `json:"time"`
	URL         string `json:"url"`
}

// shouldNotify evaluates notify_policy, fingerprint dedup, and cooldown for a matched run.
func shouldNotify(event Event, result scriptResult, now time.Time) (bool, string) {
	if result.Status != "matched" || len(event.NotifyChannels) == 0 {
		return false, ""
	}
	fp := strings.TrimSpace(result.Fingerprint)
	if fp == "" {
		fp = strings.TrimSpace(result.Summary)
	}
	switch event.NotifyPolicy {
	case "on_change":
		if !event.LastNotifiedAt.IsZero() && fp != "" && fp == event.LastNotifiedFingerprint {
			return false, fp
		}
		if event.NotifyCooldownSeconds > 0 && !event.LastNotifiedAt.IsZero() {
			if now.Sub(event.LastNotifiedAt) < time.Duration(event.NotifyCooldownSeconds)*time.Second {
				return false, fp
			}
		}
		return true, fp
	case "every_match":
		if event.NotifyCooldownSeconds > 0 && !event.LastNotifiedAt.IsZero() {
			if now.Sub(event.LastNotifiedAt) < time.Duration(event.NotifyCooldownSeconds)*time.Second {
				return false, fp
			}
		}
		return true, fp
	default: // "first_match"
		if !event.LastNotifiedAt.IsZero() {
			return false, fp
		}
		return true, fp
	}
}

func extractURLFromData(dataJSON string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(dataJSON), &m); err != nil {
		return ""
	}
	if u, ok := m["url"].(string); ok {
		return strings.TrimSpace(u)
	}
	return ""
}

func renderTelegramMessage(tmpl string, payload notificationPayload) string {
	if strings.TrimSpace(tmpl) == "" {
		tmpl = defaultAppSettings().TelegramTemplate
	}
	urlLine := ""
	if payload.URL != "" {
		urlLine = "\n链接: " + payload.URL
	}
	r := strings.NewReplacer(
		"{{event}}", payload.EventName,
		"{{status}}", payload.Status,
		"{{summary}}", payload.Summary,
		"{{time}}", payload.Time,
		"{{url}}", payload.URL,
		"{{urlLine}}", urlLine,
	)
	return strings.TrimSpace(r.Replace(tmpl))
}

func sendTelegram(
	ctx context.Context,
	client *http.Client,
	apiBaseURL string,
	settings AppSettings,
	payload notificationPayload,
) error {
	botToken := strings.TrimSpace(settings.TelegramBotToken)
	chatID := strings.TrimSpace(settings.TelegramChatID)
	if botToken == "" {
		return errors.New("未配置 Telegram Bot Token")
	}
	if chatID == "" {
		return errors.New("未配置 Telegram Chat ID")
	}
	if strings.TrimSpace(apiBaseURL) == "" {
		apiBaseURL = "https://api.telegram.org"
	}
	endpoint := strings.TrimRight(apiBaseURL, "/") + "/bot" + botToken + "/sendMessage"
	reqBody, err := json.Marshal(map[string]any{
		"chat_id": chatID,
		"text":    renderTelegramMessage(settings.TelegramTemplate, payload),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return errors.New(redactSecrets(settings, err.Error()))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New(redactSecrets(settings, fmt.Sprintf("Telegram 请求失败: %v", err)))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New(redactSecrets(settings, fmt.Sprintf("Telegram 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))))
	}
	return nil
}

func sendBark(
	ctx context.Context,
	client *http.Client,
	settings AppSettings,
	payload notificationPayload,
) error {
	barkKey := strings.TrimSpace(settings.BarkKey)
	serverURL := strings.TrimSpace(settings.BarkServerURL)
	if barkKey == "" {
		return errors.New("未配置 Bark Key")
	}
	if serverURL == "" {
		serverURL = "https://api.day.app"
	}
	endpoint := strings.TrimRight(serverURL, "/") + "/" + strings.TrimLeft(barkKey, "/")
	bodyMap := map[string]any{
		"title": payload.EventName,
		"body":  payload.Summary,
	}
	if payload.URL != "" {
		bodyMap["url"] = payload.URL
	}
	if strings.TrimSpace(settings.BarkLevel) != "" {
		bodyMap["level"] = settings.BarkLevel
	}
	if strings.TrimSpace(settings.BarkGroup) != "" {
		bodyMap["group"] = settings.BarkGroup
	}
	reqBody, err := json.Marshal(bodyMap)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return errors.New(redactSecrets(settings, err.Error()))
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New(redactSecrets(settings, fmt.Sprintf("Bark 请求失败: %v", err)))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New(redactSecrets(settings, fmt.Sprintf("Bark 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))))
	}
	return nil
}

func deliveryBackoff(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 5 * time.Second
	case 2:
		return 20 * time.Second
	default:
		return 60 * time.Second
	}
}
