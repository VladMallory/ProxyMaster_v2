package hostmanager

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.uber.org/zap"
)

type fakePanel struct {
	nodes        []Node
	hosts        []Host
	nodesErr     error
	hostsErr     error
	disableErr   error
	enableErr    error
	disabled     [][]string
	enabled      [][]string
	hostRequests int
}

func (p *fakePanel) Nodes(context.Context) ([]Node, error) {
	if p.nodesErr != nil {
		return nil, p.nodesErr
	}

	return append([]Node(nil), p.nodes...), nil
}

func (p *fakePanel) Hosts(context.Context) ([]Host, error) {
	p.hostRequests++
	if p.hostsErr != nil {
		return nil, p.hostsErr
	}

	return append([]Host(nil), p.hosts...), nil
}

func (p *fakePanel) DisableHosts(_ context.Context, hostUUIDs []string) error {
	p.disabled = append(p.disabled, append([]string(nil), hostUUIDs...))
	if p.disableErr != nil {
		return p.disableErr
	}

	return nil
}

func (p *fakePanel) EnableHosts(_ context.Context, hostUUIDs []string) error {
	p.enabled = append(p.enabled, append([]string(nil), hostUUIDs...))
	if p.enableErr != nil {
		return p.enableErr
	}

	return nil
}

type fakeStore struct {
	records     []DisabledHost
	listErr     error
	addErr      error
	removeErr   error
	addCalls    int
	removeCalls int
}

func (s *fakeStore) List(context.Context) ([]DisabledHost, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}

	return append([]DisabledHost(nil), s.records...), nil
}

func (s *fakeStore) Add(_ context.Context, profileUUID string, hostUUIDs []string) error {
	s.addCalls++
	if s.addErr != nil {
		return s.addErr
	}

	for _, hostUUID := range hostUUIDs {
		replaced := false
		for i := range s.records {
			if s.records[i].HostUUID == hostUUID {
				s.records[i].ProfileUUID = profileUUID
				replaced = true

				break
			}
		}
		if !replaced {
			s.records = append(
				s.records,
				DisabledHost{HostUUID: hostUUID, ProfileUUID: profileUUID},
			)
		}
	}

	return nil
}

func (s *fakeStore) Remove(_ context.Context, hostUUIDs []string) error {
	s.removeCalls++
	if s.removeErr != nil {
		return s.removeErr
	}

	kept := s.records[:0]
	for _, record := range s.records {
		if !slices.Contains(hostUUIDs, record.HostUUID) {
			kept = append(kept, record)
		}
	}
	s.records = kept

	return nil
}

func TestServiceDisablesMatchingHostsAfterThreeChecks(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{
			{
				UUID:        "node-1",
				Name:        "RU",
				Address:     "10.0.0.1",
				ProfileUUID: "profile-1",
			},
			{
				UUID:        "node-2",
				Name:        "DE",
				Address:     "10.0.0.2",
				IsConnected: true,
				ProfileUUID: "profile-2",
			},
		},
		hosts: []Host{
			{UUID: "host-1", Remark: "RU", Address: "10.0.0.1", ProfileUUID: "profile-1"},
			{UUID: "host-2", Remark: "DE", Address: "10.0.0.2", ProfileUUID: "profile-2"},
			{
				UUID:        "host-3",
				Remark:      "old RU",
				Address:     "10.0.0.3",
				ProfileUUID: "profile-1",
				IsDisabled:  true,
			},
		},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	service.check(t.Context())
	if len(panel.disabled) != 0 {
		t.Fatalf("до трёх проверок выключать нельзя: %v", panel.disabled)
	}

	service.check(t.Context())
	wantDisabled := [][]string{{"host-1"}}
	if !reflect.DeepEqual(panel.disabled, wantDisabled) {
		t.Fatalf("выключили %v, ожидали %v", panel.disabled, wantDisabled)
	}
	wantRecords := []DisabledHost{{HostUUID: "host-1", ProfileUUID: "profile-1"}}
	if !reflect.DeepEqual(store.records, wantRecords) {
		t.Fatalf("запомнили %v, ожидали %v", store.records, wantRecords)
	}

	service.check(t.Context())
	if len(panel.disabled) != 1 {
		t.Fatalf("повторно выключать уже выключенный хост нельзя: %v", panel.disabled)
	}
}

func TestServiceEnablesSavedHostsOnRecovery(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{{UUID: "node-1", IsConnected: true, ProfileUUID: "profile-1"}},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1", IsDisabled: true}},
	}
	store := &fakeStore{records: []DisabledHost{{HostUUID: "host-1", ProfileUUID: "profile-1"}}}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	if want := [][]string{{"host-1"}}; !reflect.DeepEqual(panel.enabled, want) {
		t.Fatalf("включили %v, ожидали %v", panel.enabled, want)
	}
	if len(store.records) != 0 {
		t.Fatalf("после включения записи должны удалиться: %v", store.records)
	}

	service.check(t.Context())
	if len(panel.enabled) != 1 {
		t.Fatalf("повторно включать нельзя: %v", panel.enabled)
	}
}

func TestServiceCounterResetsAndSkipsSpecialNodes(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{
			{UUID: "node-1", ProfileUUID: "profile-1"},
			{UUID: "node-2", IsDisabled: true, ProfileUUID: "profile-2"},
			{UUID: "node-3", IsConnecting: true, ProfileUUID: "profile-3"},
			{UUID: "node-4"},
		},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	service.check(t.Context())
	panel.nodes[0].IsConnected = true
	service.check(t.Context())
	panel.nodes[0].IsConnected = false
	service.check(t.Context())
	service.check(t.Context())
	if len(panel.disabled) != 0 {
		t.Fatalf("после восстановления счётчик должен сброситься: %v", panel.disabled)
	}

	service.check(t.Context())
	if want := [][]string{{"host-1"}}; !reflect.DeepEqual(panel.disabled, want) {
		t.Fatalf("выключили %v, ожидали %v", panel.disabled, want)
	}
}

func TestServicePanelErrorKeepsCounter(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{{UUID: "node-1", ProfileUUID: "profile-1"}},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	service.check(t.Context())
	panel.nodesErr = errors.New("panel unavailable")
	service.check(t.Context())
	panel.nodesErr = nil
	service.check(t.Context())

	if want := [][]string{{"host-1"}}; !reflect.DeepEqual(panel.disabled, want) {
		t.Fatalf("ошибка панели не должна сбрасывать счётчик: %v", panel.disabled)
	}
}

func TestServiceRetriesDisableAndRollback(t *testing.T) {
	t.Parallel()

	t.Run("ошибка выключения повторяется", func(t *testing.T) {
		t.Parallel()

		panel := &fakePanel{
			nodes:      []Node{{UUID: "node-1", ProfileUUID: "profile-1"}},
			hosts:      []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
			disableErr: errors.New("disable failed"),
		}
		store := &fakeStore{}
		service := NewService(panel, store, zap.NewNop())
		service.check(t.Context())
		service.check(t.Context())
		service.check(t.Context())
		if len(panel.disabled) != 1 || len(store.records) != 0 {
			t.Fatalf(
				"после ошибки не должно быть записи: disabled=%v records=%v",
				panel.disabled,
				store.records,
			)
		}

		panel.disableErr = nil
		service.check(t.Context())
		if len(panel.disabled) != 2 || len(store.records) != 1 {
			t.Fatalf(
				"должна быть повторная попытка: disabled=%v records=%v",
				panel.disabled,
				store.records,
			)
		}
	})

	t.Run("ошибка сохранения откатывает выключение", func(t *testing.T) {
		t.Parallel()

		panel := &fakePanel{
			nodes: []Node{{UUID: "node-1", ProfileUUID: "profile-1"}},
			hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
		}
		store := &fakeStore{addErr: errors.New("db unavailable")}
		service := NewService(panel, store, zap.NewNop())
		service.check(t.Context())
		service.check(t.Context())
		service.check(t.Context())
		if want := [][]string{{"host-1"}}; !reflect.DeepEqual(panel.enabled, want) {
			t.Fatalf("после ошибки сохранения должно быть включение назад: %v", panel.enabled)
		}

		store.addErr = nil
		service.check(t.Context())
		if len(panel.disabled) != 2 || len(store.records) != 1 {
			t.Fatalf(
				"после исправления БД должно повториться: disabled=%v records=%v",
				panel.disabled,
				store.records,
			)
		}
	})
}

func TestServiceEnableFailureRetries(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes:     []Node{{UUID: "node-1", IsConnected: true, ProfileUUID: "profile-1"}},
		enableErr: errors.New("enable failed"),
	}
	store := &fakeStore{records: []DisabledHost{{HostUUID: "host-1", ProfileUUID: "profile-1"}}}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	if len(store.records) != 1 {
		t.Fatalf("при ошибке включения запись должна остаться: %v", store.records)
	}

	panel.enableErr = nil
	service.check(t.Context())
	if len(store.records) != 0 {
		t.Fatalf("после успешного включения запись должна удалиться: %v", store.records)
	}
}

func TestServiceStoreListErrorSkipsCheck(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{{UUID: "node-1", ProfileUUID: "profile-1"}},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	service.check(t.Context())
	service.check(t.Context())
	store.listErr = errors.New("db unavailable")
	service.check(t.Context())
	if len(panel.disabled) != 0 {
		t.Fatalf("при ошибке БД не должны трогать хосты: %v", panel.disabled)
	}

	store.listErr = nil
	service.check(t.Context())
	if len(panel.disabled) != 1 {
		t.Fatalf("после восстановления БД счётчик должен сохраниться: %v", panel.disabled)
	}
}

func TestServiceSharedProfileWaitsForAllNodes(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{
			{UUID: "node-1", ProfileUUID: "profile-1"},
			{UUID: "node-2", IsConnected: true, ProfileUUID: "profile-1"},
		},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "profile-1"}},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	for range 3 {
		service.check(t.Context())
	}
	if len(panel.disabled) != 0 {
		t.Fatalf("пока одна нода профиля жива, хост трогать нельзя: %v", panel.disabled)
	}

	panel.nodes[1].IsConnected = false
	service.check(t.Context())
	service.check(t.Context())
	if len(panel.disabled) != 0 {
		t.Fatalf("второй ноде ещё не пришло три проверки: %v", panel.disabled)
	}

	service.check(t.Context())
	if want := [][]string{{"host-1"}}; !reflect.DeepEqual(panel.disabled, want) {
		t.Fatalf("выключили %v, ожидали %v", panel.disabled, want)
	}
}

func TestServiceNoHostForProfileDoesNothing(t *testing.T) {
	t.Parallel()

	panel := &fakePanel{
		nodes: []Node{{UUID: "node-1", ProfileUUID: "profile-1"}},
		hosts: []Host{{UUID: "host-1", ProfileUUID: "other-profile"}},
	}
	store := &fakeStore{}
	service := NewService(panel, store, zap.NewNop())

	for range 3 {
		service.check(t.Context())
	}
	if len(panel.disabled) != 0 || len(store.records) != 0 {
		t.Fatalf("не должно быть действий: disabled=%v records=%v", panel.disabled, store.records)
	}
}
