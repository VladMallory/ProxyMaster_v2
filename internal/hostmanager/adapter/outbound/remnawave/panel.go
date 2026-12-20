// Package remnawave адаптер hostManager к API панели Remnawave.
package remnawave

import (
	"context"
	"fmt"
	"net/http"

	"github.com/VladMallory/ProxyMaster_v2/internal/hostmanager"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
)

type Panel struct {
	client *platformremnawave.Client
	apiKey string
}

func NewPanel(client *platformremnawave.Client, apiKey string) *Panel {
	return &Panel{client: client, apiKey: apiKey}
}

type nodeDTO struct {
	UUID          string `json:"uuid"`
	Name          string `json:"name"`
	Address       string `json:"address"`
	IsConnected   bool   `json:"isConnected"`
	IsDisabled    bool   `json:"isDisabled"`
	IsConnecting  bool   `json:"isConnecting"`
	ConfigProfile struct {
		ActiveConfigProfileUUID string `json:"activeConfigProfileUuid"`
	} `json:"configProfile"`
}

type nodesResponse struct {
	Response []nodeDTO `json:"response"`
}

type hostDTO struct {
	UUID       string `json:"uuid"`
	Remark     string `json:"remark"`
	Address    string `json:"address"`
	IsDisabled bool   `json:"isDisabled"`
	Inbound    struct {
		ConfigProfileUUID string `json:"configProfileUuid"`
	} `json:"inbound"`
}

type hostsResponse struct {
	Response []hostDTO `json:"response"`
}

// Nodes получает информацию о нодах remnawave.
func (p *Panel) Nodes(ctx context.Context) ([]hostmanager.Node, error) {
	response, err := platformremnawave.Do[nodesResponse](
		ctx,
		p.client,
		http.MethodGet,
		p.path("/api/nodes"),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("запрос нод: %w", err)
	}

	nodes := make([]hostmanager.Node, 0, len(response.Response))
	for _, n := range response.Response {
		nodes = append(nodes, hostmanager.Node{
			UUID:         n.UUID,
			Name:         n.Name,
			Address:      n.Address,
			IsConnected:  n.IsConnected,
			IsDisabled:   n.IsDisabled,
			IsConnecting: n.IsConnecting,
			ProfileUUID:  n.ConfigProfile.ActiveConfigProfileUUID,
		})
	}

	return nodes, nil
}

// Hosts получает информацию о хостах remnawave.
func (p *Panel) Hosts(ctx context.Context) ([]hostmanager.Host, error) {
	response, err := platformremnawave.Do[hostsResponse](
		ctx,
		p.client,
		http.MethodGet,
		p.path("/api/hosts"),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("запрос хостов: %w", err)
	}

	hosts := make([]hostmanager.Host, 0, len(response.Response))
	for _, h := range response.Response {
		hosts = append(hosts, hostmanager.Host{
			UUID:        h.UUID,
			Remark:      h.Remark,
			Address:     h.Address,
			IsDisabled:  h.IsDisabled,
			ProfileUUID: h.Inbound.ConfigProfileUUID,
		})
	}

	return hosts, nil
}

func (p *Panel) DisableHosts(ctx context.Context, hostUUIDs []string) error {
	return p.bulk(ctx, "/api/hosts/bulk/disable", hostUUIDs)
}

func (p *Panel) EnableHosts(ctx context.Context, hostUUIDs []string) error {
	return p.bulk(ctx, "/api/hosts/bulk/enable", hostUUIDs)
}

func (p *Panel) bulk(ctx context.Context, path string, hostUUIDs []string) error {
	if len(hostUUIDs) == 0 {
		return nil
	}

	body := struct {
		UUIDs []string `json:"uuids"`
	}{UUIDs: hostUUIDs}
	if err := platformremnawave.DoNoContent(
		ctx,
		p.client,
		http.MethodPost,
		p.path(path),
		body,
	); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return nil
}

func (p *Panel) path(path string) string {
	if p.apiKey == "" {
		return path
	}

	return path + "?" + p.apiKey
}
