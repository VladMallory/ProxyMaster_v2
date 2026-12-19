package nodemonitor

import (
	"context"
	"fmt"
	"net/http"
	"time"

	panel "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"go.uber.org/zap"
)

// Sender delivers a message to the admin chat.
type Sender interface {
	Send(context.Context, int64, string) error
}

type node struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	IsConnected  bool   `json:"isConnected"`
	IsDisabled   bool   `json:"isDisabled"`
	IsConnecting bool   `json:"isConnecting"`
}

type nodesResponse struct {
	Response []node `json:"response"`
}

// Run checks node status at startup and every minute until cancellation.
func Run(
	ctx context.Context,
	client *panel.Client,
	key string,
	sender Sender,
	adminIDs []int64,
	logger *zap.Logger,
) {
	if len(adminIDs) == 0 {
		return
	}

	path := "/api/nodes"
	if key != "" {
		path += "?" + key
	}

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	// Entries represent outages that the admin has been told about.
	alerted := make(map[string]bool)
	for ctx.Err() == nil {
		check(ctx, client, path, sender, adminIDs, logger, alerted)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// check updates the notification state from a successful panel response.
func check(
	ctx context.Context,
	client *panel.Client,
	path string,
	sender Sender,
	adminIDs []int64,
	logger *zap.Logger,
	alerted map[string]bool,
) {
	result, err := panel.Do[nodesResponse](ctx, client, http.MethodGet, path, nil)
	if err != nil {
		if ctx.Err() == nil {
			logger.Warn("node monitor: panel request failed", zap.Error(err))
		}
		return
	}
	if result.Response == nil {
		logger.Warn("node monitor: missing nodes in panel response")
		return
	}

	for _, n := range result.Response {
		if n.UUID == "" || n.IsDisabled || n.IsConnecting {
			continue
		}

		down := !n.IsConnected
		if alerted[n.UUID] == down {
			continue
		}

		message := fmt.Sprintf("🔴 Нода %s недоступна", n.Name)
		if !down {
			message = fmt.Sprintf("🟢 Нода %s снова доступна", n.Name)
		}

		delivered := false
		for _, adminID := range adminIDs {
			if err := sender.Send(ctx, adminID, message); err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.Warn(
					"node monitor: notification failed",
					zap.String("node_uuid", n.UUID),
					zap.Int64("admin_id", adminID),
					zap.Error(err),
				)
				continue
			}
			delivered = true
		}

		if !delivered {
			continue
		}

		if down {
			alerted[n.UUID] = true
		} else {
			delete(alerted, n.UUID)
		}
	}
}
