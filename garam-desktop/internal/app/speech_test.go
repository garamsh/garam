package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func chose(language account.Language) *app.Speech {
	return app.NewSpeech(func(context.Context) (account.Language, error) { return language, nil }, "en_US.UTF-8")
}

func TestSpeechTongue(t *testing.T) {
	down := func(context.Context) (account.Language, error) { return "", errors.New("down") }
	tests := []struct {
		name   string
		speech *app.Speech
		want   app.Tongue
	}{
		{"chosen Korean", chose("ko"), app.Korean},
		{"chosen English on a Korean computer", app.NewSpeech(func(context.Context) (account.Language, error) { return "en", nil }, "ko_KR.UTF-8"), app.English},
		{"system on a Korean computer", app.NewSpeech(func(context.Context) (account.Language, error) { return "system", nil }, "ko_KR.UTF-8"), app.Korean},
		{"unreadable on a Korean computer", app.NewSpeech(down, "ko_KR.UTF-8"), app.Korean},
		{"unreadable on an English computer", app.NewSpeech(down, "en_US.UTF-8"), app.English},
		{"no speech", nil, app.English},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.speech.Tongue(t.Context()))
		})
	}
}

func TestNotifier_WordsAFaultInTheChosenLanguage(t *testing.T) {
	since := time.Date(2026, 12, 5, 14, 2, 0, 0, time.Local)
	bots := [][]place.Bot{
		{{Name: "tester"}},
		{{Name: "tester", Fault: place.Unresponsive, Available: &place.Availability{Since: since}}},
	}
	next := 0
	list := func(context.Context) ([]place.Bot, error) { next++; return bots[next-1], nil }
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	ctx, cancel := context.WithCancel(t.Context())
	sleep := func(context.Context, time.Duration) error {
		if next == len(bots) {
			cancel()
		}
		return ctx.Err()
	}
	app.NewNotifier(list, send, sleep, chose("ko")).Run(ctx, func(err error) { t.Error(err) })
	assert.Equal(t, []app.Notification{{Bot: "tester", Title: "tester 응답 없음", Body: "14:02 이후 응답이 없습니다."}}, sent)
}

func TestReplyNotifierRun_WordsAChatInTheChosenLanguage(t *testing.T) {
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }
	app.NewReplyNotifier(replied{}, nil, send, sleep, chose("ko")).Run(t.Context(), func(err error) { t.Error(err) })
	assert.Equal(t, []app.Notification{{ID: "m1", Chat: "mira", Title: "mira님이 답했습니다", Body: "garam을 열어 읽어 보세요."}}, sent)
}
