package platformremnawave

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestWithLogging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		path      string
		status    int
		rtErr     error
		delay     time.Duration
		wantLevel zapcore.Level
		wantMsg   string
	}{
		{
			name:      "успешный запрос другого пути логируется",
			path:      "/api/users",
			status:    http.StatusOK,
			wantLevel: zapcore.InfoLevel,
			wantMsg:   "remnawave request done",
		},
		{
			name:   "успешный опрос нод не логируется",
			path:   "/api/nodes",
			status: http.StatusOK,
		},
		{
			name:      "ошибка транспорта на опросе нод",
			path:      "/api/nodes",
			rtErr:     errors.New("panel unavailable"),
			wantLevel: zapcore.ErrorLevel,
			wantMsg:   "remnawave request failed",
		},
		{
			name:      "HTTP 500 на опросе нод",
			path:      "/api/nodes",
			status:    http.StatusInternalServerError,
			wantLevel: zapcore.ErrorLevel,
			wantMsg:   "remnawave request failed",
		},
		{
			name:      "медленный опрос нод логируется",
			path:      "/api/nodes",
			status:    http.StatusOK,
			delay:     1100 * time.Millisecond,
			wantLevel: zapcore.WarnLevel,
			wantMsg:   "remnawave request slow",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zapcore.DebugLevel)
			logger := zap.New(core)
			rt := withLogging(logger)(RoundTripperFunc(func(*http.Request) (*http.Response, error) {
				if tc.delay > 0 {
					time.Sleep(tc.delay)
				}
				if tc.rtErr != nil {
					return nil, tc.rtErr
				}

				return &http.Response{
					StatusCode: tc.status,
					Body:       http.NoBody,
					Header:     make(http.Header),
				}, nil
			}))
			req := httptest.NewRequest(http.MethodGet, "https://panel.example"+tc.path, nil)

			_, err := rt.RoundTrip(req)
			if tc.rtErr != nil {
				if !errors.Is(err, tc.rtErr) {
					t.Fatalf("ошибка %v, ожидали %v", err, tc.rtErr)
				}
			} else if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}

			entries := logs.All()
			if tc.wantMsg == "" {
				if len(entries) != 0 {
					t.Fatalf("получили %d записей лога, ожидали 0: %v", len(entries), entries)
				}

				return
			}
			if len(entries) != 1 {
				t.Fatalf("получили %d записей лога, ожидали 1: %v", len(entries), entries)
			}
			entry := entries[0]
			if entry.Level != tc.wantLevel || entry.Message != tc.wantMsg {
				t.Fatalf("получили %s %q, ожидали %s %q",
					entry.Level, entry.Message, tc.wantLevel, tc.wantMsg)
			}
			if got := entry.ContextMap()["path"]; got != tc.path {
				t.Fatalf("путь в логе %v, ожидали %s", got, tc.path)
			}
		})
	}
}
