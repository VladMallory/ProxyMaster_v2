// Package hostmanager выключает хосты Remnawave по недоступной ноде и включает их обратно.
package hostmanager

import (
	"context"
	"sort"
	"time"

	"go.uber.org/zap"
)

const (
	failureThreshold = 3
	pollInterval     = time.Minute
)

// Node состояние ноды и её профиль в панели Remnawave.
type Node struct {
	UUID         string
	Name         string
	Address      string
	IsConnected  bool
	IsDisabled   bool
	IsConnecting bool
	ProfileUUID  string
}

// Host хост Remnawave, привязанный к профилю через inbound.
type Host struct {
	UUID        string
	Remark      string
	Address     string
	IsDisabled  bool
	ProfileUUID string
}

// DisabledHost запись о хосте, который выключил менеджер.
type DisabledHost struct {
	HostUUID    string
	ProfileUUID string
}

// Panel порт к API панели Remnawave.
type Panel interface {
	Nodes(ctx context.Context) ([]Node, error)
	Hosts(ctx context.Context) ([]Host, error)
	DisableHosts(ctx context.Context, hostUUIDs []string) error
	EnableHosts(ctx context.Context, hostUUIDs []string) error
}

// StateStore хранит список хостов, выключенных менеджером.
type StateStore interface {
	List(ctx context.Context) ([]DisabledHost, error)
	Add(ctx context.Context, profileUUID string, hostUUIDs []string) error
	Remove(ctx context.Context, hostUUIDs []string) error
}

// Service следит за нодами и управляет хостами по общему профилю.
type Service struct {
	panel      Panel
	store      StateStore
	logger     *zap.Logger
	downChecks map[string]int
	audited    bool
}

func NewService(panel Panel, store StateStore, logger *zap.Logger) *Service {
	return &Service{
		panel:      panel,
		store:      store,
		logger:     logger,
		downChecks: make(map[string]int),
	}
}

// Run проверяет ноды при старте и каждую минуту до отмены контекста.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for ctx.Err() == nil {
		s.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) check(ctx context.Context) {
	nodes, err := s.panel.Nodes(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn("host manager: panel nodes request failed", zap.Error(err))
		}

		return
	}

	records, err := s.store.List(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Error("host manager: load disabled hosts failed", zap.Error(err))
		}

		return
	}

	s.auditUnmanagedHosts(ctx, nodes, records)
	s.updateNodeStates(nodes)
	s.reconcileProfiles(ctx, nodes, records)
}

// auditUnmanagedHosts один раз при старте предупреждает о выключенных хостах
// на профилях с доступной нодой, которых нет среди записей менеджера.
// Такие хосты он не включает: они могли быть выключены админом вручную.
func (s *Service) auditUnmanagedHosts(ctx context.Context, nodes []Node, records []DisabledHost) {
	if s.audited {
		return
	}

	hosts, err := s.panel.Hosts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn("host manager: panel hosts request failed", zap.Error(err))
		}

		return
	}
	s.audited = true

	connectedProfiles := make(map[string]bool)
	for _, n := range nodes {
		if n.ProfileUUID != "" && n.IsConnected {
			connectedProfiles[n.ProfileUUID] = true
		}
	}

	savedHosts := make(map[string]bool, len(records))
	for _, record := range records {
		savedHosts[record.HostUUID] = true
	}

	for _, h := range hosts {
		if !h.IsDisabled || savedHosts[h.UUID] || !connectedProfiles[h.ProfileUUID] {
			continue
		}

		s.logger.Warn(
			"host manager: disabled host is not managed",
			zap.String("host_uuid", h.UUID),
			zap.String("remark", h.Remark),
			zap.String("address", h.Address),
			zap.String("profile_uuid", h.ProfileUUID),
		)
	}
}

func (s *Service) updateNodeStates(nodes []Node) {
	for _, n := range nodes {
		if n.IsDisabled || n.IsConnecting || n.ProfileUUID == "" {
			delete(s.downChecks, n.UUID)

			continue
		}
		if n.IsConnected {
			delete(s.downChecks, n.UUID)

			continue
		}
		s.downChecks[n.UUID]++
	}
}

func (s *Service) reconcileProfiles(ctx context.Context, nodes []Node, records []DisabledHost) {
	profiles := groupNodesByProfile(nodes)
	saved := groupRecordsByProfile(records)

	keys := make([]string, 0, len(profiles))
	for profileUUID := range profiles {
		keys = append(keys, profileUUID)
	}
	sort.Strings(keys)

	for _, profileUUID := range keys {
		group := profiles[profileUUID]
		profileRecords := saved[profileUUID]

		if anyConnected(group) {
			if len(profileRecords) > 0 {
				s.enableProfileHosts(ctx, profileUUID, profileRecords)
			}

			continue
		}
		if len(profileRecords) > 0 || !allDownThreshold(group, s.downChecks) {
			continue
		}

		s.disableProfileHosts(ctx, profileUUID, group)
	}
}

func (s *Service) disableProfileHosts(ctx context.Context, profileUUID string, group []Node) {
	hosts, err := s.panel.Hosts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn(
				"host manager: panel hosts request failed",
				zap.String("profile_uuid", profileUUID),
				zap.Error(err),
			)
		}

		return
	}

	hostUUIDs, addresses, ok := s.selectProfileHosts(profileUUID, hosts)
	if !ok {
		return
	}

	if err := s.store.Add(ctx, profileUUID, hostUUIDs); err != nil {
		if ctx.Err() == nil {
			s.logger.Error(
				"host manager: save disabled hosts failed",
				zap.String("profile_uuid", profileUUID),
				zap.Strings("host_uuids", hostUUIDs),
				zap.Error(err),
			)
		}

		return
	}

	if err := s.panel.DisableHosts(ctx, hostUUIDs); err != nil {
		if ctx.Err() == nil {
			s.logger.Warn(
				"host manager: disable hosts failed",
				zap.String("profile_uuid", profileUUID),
				zap.Strings("host_uuids", hostUUIDs),
				zap.Error(err),
			)
		}
		s.resolveFailedDisable(ctx, profileUUID, hostUUIDs)

		return
	}

	s.logger.Info(
		"host manager: hosts disabled",
		zap.String("profile_uuid", profileUUID),
		zap.Strings("node_uuids", nodeUUIDs(group)),
		zap.Strings("host_uuids", hostUUIDs),
		zap.Strings("host_addresses", addresses),
	)
}

// resolveFailedDisable сверяет с панелью хосты после ошибки выключения.
// Запись остаётся для реально выключенных хостов: запрос мог примениться,
// несмотря на ошибку, и без записи такой хост навсегда остался бы выключенным.
// Для всё ещё включённых запись снимается, чтобы следующая проверка повторила попытку.
func (s *Service) resolveFailedDisable(ctx context.Context, profileUUID string, hostUUIDs []string) {
	if ctx.Err() != nil {
		return
	}

	hosts, err := s.panel.Hosts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn(
				"host manager: panel hosts request failed",
				zap.String("profile_uuid", profileUUID),
				zap.Error(err),
			)
		}

		return
	}

	disabled := make(map[string]bool, len(hosts))
	for _, h := range hosts {
		if h.IsDisabled {
			disabled[h.UUID] = true
		}
	}

	stillEnabled := make([]string, 0, len(hostUUIDs))
	for _, hostUUID := range hostUUIDs {
		if !disabled[hostUUID] {
			stillEnabled = append(stillEnabled, hostUUID)
		}
	}
	if len(stillEnabled) == 0 {
		return
	}

	if err := s.store.Remove(ctx, stillEnabled); err != nil {
		if ctx.Err() == nil {
			s.logger.Error(
				"host manager: forget disabled hosts failed",
				zap.String("profile_uuid", profileUUID),
				zap.Strings("host_uuids", stillEnabled),
				zap.Error(err),
			)
		}
	}
}

func (s *Service) selectProfileHosts(profileUUID string, hosts []Host) ([]string, []string, bool) {
	found, matched := enabledHostsForProfile(hosts, profileUUID)
	if !found {
		s.logger.Warn(
			"host manager: no hosts found for profile",
			zap.String("profile_uuid", profileUUID),
		)

		return nil, nil, false
	}
	if len(matched) == 0 {
		s.logger.Debug(
			"host manager: hosts for profile already disabled",
			zap.String("profile_uuid", profileUUID),
		)

		return nil, nil, false
	}

	hostUUIDs := make([]string, 0, len(matched))
	addresses := make([]string, 0, len(matched))
	for _, h := range matched {
		hostUUIDs = append(hostUUIDs, h.UUID)
		addresses = append(addresses, h.Address)
	}
	sort.Strings(hostUUIDs)

	return hostUUIDs, addresses, true
}

func (s *Service) enableProfileHosts(
	ctx context.Context,
	profileUUID string,
	records []DisabledHost,
) {
	hostUUIDs := make([]string, 0, len(records))
	for _, record := range records {
		hostUUIDs = append(hostUUIDs, record.HostUUID)
	}
	sort.Strings(hostUUIDs)

	if err := s.panel.EnableHosts(ctx, hostUUIDs); err != nil {
		if ctx.Err() == nil {
			s.logger.Warn(
				"host manager: enable hosts failed",
				zap.String("profile_uuid", profileUUID),
				zap.Strings("host_uuids", hostUUIDs),
				zap.Error(err),
			)
		}

		return
	}

	if err := s.store.Remove(ctx, hostUUIDs); err != nil {
		if ctx.Err() == nil {
			s.logger.Error(
				"host manager: forget enabled hosts failed",
				zap.String("profile_uuid", profileUUID),
				zap.Strings("host_uuids", hostUUIDs),
				zap.Error(err),
			)
		}

		return
	}

	s.logger.Info(
		"host manager: hosts enabled",
		zap.String("profile_uuid", profileUUID),
		zap.Strings("host_uuids", hostUUIDs),
	)
}

func groupNodesByProfile(nodes []Node) map[string][]Node {
	result := make(map[string][]Node)
	for _, n := range nodes {
		if n.ProfileUUID == "" {
			continue
		}
		result[n.ProfileUUID] = append(result[n.ProfileUUID], n)
	}

	return result
}

func groupRecordsByProfile(records []DisabledHost) map[string][]DisabledHost {
	result := make(map[string][]DisabledHost)
	for _, record := range records {
		if record.ProfileUUID == "" || record.HostUUID == "" {
			continue
		}
		result[record.ProfileUUID] = append(result[record.ProfileUUID], record)
	}

	return result
}

func anyConnected(nodes []Node) bool {
	for _, n := range nodes {
		if n.IsConnected {
			return true
		}
	}

	return false
}

func allDownThreshold(nodes []Node, downChecks map[string]int) bool {
	if len(nodes) == 0 {
		return false
	}
	for _, n := range nodes {
		if n.IsDisabled || n.IsConnecting || n.IsConnected ||
			downChecks[n.UUID] < failureThreshold {
			return false
		}
	}

	return true
}

func enabledHostsForProfile(hosts []Host, profileUUID string) (bool, []Host) {
	found := false
	enabled := make([]Host, 0)
	for _, h := range hosts {
		if h.ProfileUUID != profileUUID {
			continue
		}
		found = true
		if !h.IsDisabled {
			enabled = append(enabled, h)
		}
	}

	return found, enabled
}

func nodeUUIDs(nodes []Node) []string {
	result := make([]string, 0, len(nodes))
	for _, n := range nodes {
		result = append(result, n.UUID)
	}
	sort.Strings(result)

	return result
}
