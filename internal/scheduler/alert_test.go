package scheduler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"modellens/internal/store"
)

type deliveryFunc func(*http.Request) (*http.Response, error)

func (send deliveryFunc) RoundTrip(req *http.Request) (*http.Response, error) { return send(req) }

func TestAlertDelivery(t *testing.T) {
	for _, channel := range []string{"webhook", "feishu", "telegram", "bark"} {
		t.Run(channel, func(t *testing.T) {
			config := store.AlertConfig{Channel: channel, URL: "https://notify.example/hooks/private", BotToken: "123:sample", Secret: "hmac-secret", ChatID: "-42"}
			message := notification{Event: "alert", ScheduleID: "id", ScheduleName: "nightly", Reason: "bad", Target: store.ScheduleTarget{ChannelName: "test", Model: "sample"}, RecordID: "record"}
			called := false
			client := &http.Client{Transport: deliveryFunc(func(req *http.Request) (*http.Response, error) {
				called = true
				if req.Method != "POST" || req.Header.Get("Content-Type") != "application/json" {
					t.Fatal("not a JSON POST")
				}
				var data map[string]any
				if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
					t.Fatal(err)
				}
				if channel != "telegram" && req.URL.String() != config.URL {
					t.Fatal("wrong destination")
				}
				reply := `{"code":0}`
				switch channel {
				case "webhook":
					if len(data) != 12 || data["event"] != "alert" || data["recordId"] != "record" || data["target"].(map[string]any)["model"] != "sample" {
						t.Fatal(data)
					}
				case "telegram":
					if req.URL.String() != "https://api.telegram.org/bot123:sample/sendMessage" || data["chat_id"] != "-42" || !strings.Contains(data["text"].(string), "nightly") {
						t.Fatal("invalid Telegram body")
					}
					reply = `{"ok":true}`
				case "feishu":
					mac := hmac.New(sha256.New, []byte(data["timestamp"].(string)+"\n"+config.Secret))
					if data["msg_type"] != "text" || data["sign"] != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
						t.Fatal("invalid signature")
					}
				case "bark":
					if data["title"] != "ModelLens · nightly" || !strings.Contains(data["body"].(string), "bad") {
						t.Fatal(data)
					}
					reply = `{"code":200}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})}
			if err := sendAlert(t.Context(), client, config, message); err != nil || !called {
				t.Fatal(err)
			}
		})
	}
}

func TestAlertSecretsNeverReturned(t *testing.T) {
	client := &http.Client{Transport: deliveryFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("secret-value sample-token private-path query-value " + req.URL.String())
	})}
	for _, channel := range []string{"feishu", "telegram"} {
		config := store.AlertConfig{Channel: channel, URL: "https://notify.example/private-path?token=query-value", Secret: "secret-value", BotToken: "sample-token", ChatID: "id"}
		err := sendAlert(t.Context(), client, config, notification{})
		if err == nil {
			t.Fatal("expected delivery failure")
		}
		for _, token := range []string{config.Secret, config.BotToken, "private-path", "query-value"} {
			if strings.Contains(err.Error(), token) {
				t.Fatal("secret disclosed")
			}
		}
	}
}

func TestAlertTriggers(t *testing.T) {
	config := store.AlertConfig{Enabled: true, OnDrift: true, ConsecutiveFailures: 2}
	base := store.ScheduleRun{FPMatchModel: "first"}
	alertReason(config, &base, store.ScheduleRun{})
	first := store.ScheduleRun{FPMatchModel: "other"}
	if alertReason(config, &first, base) != "" || !first.Drift || first.Failures != 1 {
		t.Fatal(first)
	}
	second := store.ScheduleRun{FPMatchModel: "other"}
	if alertReason(config, &second, first) == "" || second.Failures != 2 {
		t.Fatal(second)
	}
	reset := store.ScheduleRun{FPMatchModel: "first"}
	if alertReason(config, &reset, second) != "" || reset.Failures != 0 {
		t.Fatal(reset)
	}
	config.ConsecutiveFailures = 1
	if alertReason(config, &store.ScheduleRun{ExpectedModel: "a", FPMatchModel: "b"}, reset) == "" {
		t.Fatal("missed drift")
	}
	config.OnDrift, config.OnError = false, true
	for _, status := range []string{"bad", "error"} {
		if alertReason(config, &store.ScheduleRun{Status: status}, reset) == "" {
			t.Fatal(status)
		}
	}
	config.OnError, config.OnBadHealth = false, true
	if alertReason(config, &store.ScheduleRun{HealthBad: 1}, reset) == "" || alertReason(config, &store.ScheduleRun{Status: "error"}, reset) != "" {
		t.Fatal("health trigger")
	}
}
