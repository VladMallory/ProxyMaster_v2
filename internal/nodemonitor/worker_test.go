package nodemonitor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	panel "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"go.uber.org/zap"
)

const (
	down = `{"response":[{"uuid":"node-a","name":"Frankfurt",` +
		`"isConnected":false,"isDisabled":false,"isConnecting":false}]}`
	up = `{"response":[{"uuid":"node-a","name":"Frankfurt",` +
		`"isConnected":true,"isDisabled":false,"isConnecting":false}]}`
	disabled = `{"response":[{"uuid":"node-a","name":"Frankfurt",` +
		`"isConnected":false,"isDisabled":true,"isConnecting":false}]}`
	connecting = `{"response":[{"uuid":"node-a","name":"Frankfurt",` +
		`"isConnected":false,"isDisabled":false,"isConnecting":true}]}`
	sameName = `{"response":[` +
		`{"uuid":"node-a","name":"Frankfurt","isConnected":false,"isDisabled":false,"isConnecting":false},` +
		`{"uuid":"node-b","name":"Frankfurt","isConnected":false,"isDisabled":false,"isConnecting":false}]}`
)

type delivery struct {
	adminID int64
	text    string
}

type fakeSender struct {
	calls []delivery
	err   error
}

func (s *fakeSender) Send(_ context.Context, adminID int64, text string) error {
	s.calls = append(s.calls, delivery{adminID, text})

	return s.err
}

type monitorStep struct {
	body       string
	panelFails bool
	sendFails  bool
	want       []delivery
}

type monitorCase struct {
	name  string
	steps []monitorStep
}

func monitorCases() []monitorCase {
	red := delivery{42, "🔴 Нода Frankfurt недоступна"}
	green := delivery{42, "🟢 Нода Frankfurt снова доступна"}

	return []monitorCase{
		{"уведомляет один раз за падение и восстановление", []monitorStep{
			{body: down, want: []delivery{red}},
			{body: down},
			{body: up, want: []delivery{green}},
			{body: up},
			{body: down, want: []delivery{red}},
		}},
		{"пропускает пустой список, подключённые, отключённые и подключающиеся ноды", []monitorStep{
			{body: `{"response":[]}`}, {body: up}, {body: disabled}, {body: connecting},
		}},
		{"различает ноды с одинаковым именем по UUID", []monitorStep{
			{body: down, want: []delivery{red}}, {body: sameName, want: []delivery{red}},
		}},
		{"ошибка панели сохраняет уведомление о падении", []monitorStep{
			{body: down, want: []delivery{red}},
			{panelFails: true},
			{body: down},
			{body: up, want: []delivery{green}},
		}},
		{"повторяет отправку пока статус актуален", []monitorStep{
			{body: down, sendFails: true, want: []delivery{red}},
			{body: down, want: []delivery{red}},
			{body: down},
			{body: up, sendFails: true, want: []delivery{green}},
			{body: up, want: []delivery{green}},
			{body: up},
		}},
		{"пропускает восстановление после неотправленного падения", []monitorStep{
			{body: down, sendFails: true, want: []delivery{red}}, {body: up},
		}},
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	for _, tc := range monitorCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			runMonitorCase(t, tc)
		})
	}
}

func runMonitorCase(t *testing.T, tc monitorCase) {
	t.Helper()

	var current atomic.Pointer[monitorStep]
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			s := current.Load()
			if s.panelFails {
				http.Error(w, "panel unavailable", http.StatusServiceUnavailable)

				return
			}
			_, _ = fmt.Fprint(w, s.body)
		}),
	)
	defer server.Close()
	logger := zap.NewNop()
	client := panel.New(server.URL, "token", logger)
	sender := &fakeSender{}
	alerted := make(map[string]bool)
	for i, s := range tc.steps {
		step := s
		current.Store(&step)
		sender.calls = nil
		sender.err = nil
		if step.sendFails {
			sender.err = errors.New("telegram unavailable")
		}
		check(t.Context(), client, "/api/nodes", sender, []int64{42}, logger, alerted)
		if !reflect.DeepEqual(sender.calls, step.want) {
			t.Fatalf("шаг %d: получили %v, ожидали %v", i+1, sender.calls, step.want)
		}
	}
}

func TestRunStartup(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		admins []int64
		want   int32
	}{
		{"опрашивает панель при запуске", []int64{42}, 1},
		{"без чата админа запросы не нужны", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var calls atomic.Int32
			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if r.Method != "GET" || r.URL.RequestURI() != "/api/nodes?api_key=test" ||
						r.Header.Get("Authorization") != "Bearer token" {
						t.Errorf("неверный запрос: %s %s", r.Method, r.URL.RequestURI())
					}
					cancel()
					_, _ = fmt.Fprint(w, `{"response":[]}`)
				}),
			)
			defer server.Close()
			logger := zap.NewNop()
			Run(
				ctx,
				panel.New(server.URL, "token", logger),
				"api_key=test",
				&fakeSender{},
				tc.admins,
				logger,
			)
			if got := calls.Load(); got != tc.want {
				t.Fatalf("запросов %d, ожидали %d", got, tc.want)
			}
		})
	}
}
