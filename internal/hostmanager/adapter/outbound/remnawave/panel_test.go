package remnawave

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/VladMallory/ProxyMaster_v2/internal/hostmanager"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"go.uber.org/zap"
)

func TestPanelNodes(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet ||
			r.URL.Path != "/api/nodes" ||
			r.URL.RawQuery != "key=test" {
			t.Errorf("неожиданный запрос: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{
			"response": [{
				"uuid": "node-1",
				"name": "Austria",
				"address": "10.0.0.1",
				"isConnected": true,
				"isDisabled": false,
				"isConnecting": false,
				"configProfile": {"activeConfigProfileUuid": "profile-1"}
			}]
		}`))
	}))
	defer server.Close()

	client := platformremnawave.New(server.URL, "token", zap.NewNop())
	nodes, err := NewPanel(client, "key=test").Nodes(t.Context())
	if err != nil {
		t.Fatalf("Nodes: %v", err)
	}

	want := []hostmanager.Node{{
		UUID:         "node-1",
		Name:         "Austria",
		Address:      "10.0.0.1",
		IsConnected:  true,
		ProfileUUID:  "profile-1",
		IsDisabled:   false,
		IsConnecting: false,
	}}
	if !reflect.DeepEqual(nodes, want) {
		t.Fatalf("получили %+v, ожидали %+v", nodes, want)
	}
}

func TestPanelHosts(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet ||
			r.URL.Path != "/api/hosts" ||
			r.URL.RawQuery != "key=test" {
			t.Errorf("неожиданный запрос: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{
			"response": [{
				"uuid": "host-1",
				"remark": "RU",
				"address": "10.0.0.1",
				"isDisabled": false,
				"inbound": {"configProfileUuid": "profile-1"}
			}]
		}`))
	}))
	defer server.Close()

	client := platformremnawave.New(server.URL, "token", zap.NewNop())
	hosts, err := NewPanel(client, "key=test").Hosts(t.Context())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}

	want := []hostmanager.Host{{
		UUID:        "host-1",
		Remark:      "RU",
		Address:     "10.0.0.1",
		ProfileUUID: "profile-1",
		IsDisabled:  false,
	}}
	if !reflect.DeepEqual(hosts, want) {
		t.Fatalf("получили %+v, ожидали %+v", hosts, want)
	}
}

func TestPanelDisableHosts(t *testing.T) {
	t.Parallel()

	testBulkAction(
		t,
		"/api/hosts/bulk/disable",
		func(p *Panel, ctx context.Context, ids []string) error {
			return p.DisableHosts(ctx, ids)
		},
	)
}

func TestPanelEnableHosts(t *testing.T) {
	t.Parallel()

	testBulkAction(
		t,
		"/api/hosts/bulk/enable",
		func(p *Panel, ctx context.Context, ids []string) error {
			return p.EnableHosts(ctx, ids)
		},
	)
}

func testBulkAction(
	t *testing.T,
	wantPath string,
	call func(*Panel, context.Context, []string) error,
) {
	t.Helper()

	bodyCh := make(chan []string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != wantPath || r.URL.RawQuery != "key=test" {
			t.Errorf("неожиданный запрос: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		var body struct {
			UUIDs []string `json:"uuids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("декодировать тело: %v", err)
			http.Error(w, "bad body", http.StatusBadRequest)

			return
		}
		bodyCh <- body.UUIDs
		// Панель отвечает на bulk-действия 200 с пустым телом.
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := platformremnawave.New(server.URL, "token", zap.NewNop())
	err := call(
		NewPanel(client, "key=test"),
		t.Context(),
		[]string{"host-1", "host-2"},
	)
	if err != nil {
		t.Fatalf("bulk: %v", err)
	}
	gotBody := <-bodyCh
	if want := []string{"host-1", "host-2"}; !reflect.DeepEqual(gotBody, want) {
		t.Fatalf("uuids = %v, ожидали %v", gotBody, want)
	}
}

func TestPanelBulkSkipsEmptyList(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"response":[]}`))
	}))
	defer server.Close()

	client := platformremnawave.New(server.URL, "token", zap.NewNop())
	panel := NewPanel(client, "")
	if err := panel.DisableHosts(t.Context(), nil); err != nil {
		t.Fatalf("DisableHosts: %v", err)
	}
	if err := panel.EnableHosts(t.Context(), []string{}); err != nil {
		t.Fatalf("EnableHosts: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("сделано запросов %d, ожидали 0", got)
	}
}

func TestPanelDisableHostsError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "panel unavailable", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := platformremnawave.New(server.URL, "token", zap.NewNop())
	if err := NewPanel(client, "").DisableHosts(t.Context(), []string{"host-1"}); err == nil {
		t.Fatal("ожидалась ошибка панели")
	}
}
