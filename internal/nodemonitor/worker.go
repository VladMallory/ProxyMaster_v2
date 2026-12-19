package nodemonitor

import (
	"context"
	"net/http"
	"time"

	panel "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"go.uber.org/zap"
)

// Sender delivers a message to the admin chat.
type Sender interface {
	Send(ctx context.Context, chatID int64, text string) error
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
		if skipNode(n) {
			continue
		}

		if processNode(ctx, sender, adminIDs, logger, n, alerted) {
			return
		}
	}
}

func skipNode(n node) bool {
	return n.UUID == "" || n.IsDisabled || n.IsConnecting
}

// processNode обновляет состояние ноды и сообщает о смене статуса.
// Возвращает true, если контекст отменён во время отправки.
func processNode(
	ctx context.Context,
	sender Sender,
	adminIDs []int64,
	logger *zap.Logger,
	n node,
	alerted map[string]bool,
) bool {
	down := !n.IsConnected
	if alerted[n.UUID] == down {
		return false
	}

	message := "🔴 Нода " + n.Name + " недоступна"
	if !down {
		message = "🟢 Нода " + n.Name + " снова доступна"
	}

	delivered, canceled := notifyAdmins(ctx, sender, adminIDs, logger, n.UUID, message)
	if canceled {
		return true
	}
	if !delivered {
		return false
	}

	if down {
		alerted[n.UUID] = true
	} else {
		delete(alerted, n.UUID)
	}

	return false
}

func notifyAdmins(
	ctx context.Context,
	sender Sender,
	adminIDs []int64,
	logger *zap.Logger,
	nodeUUID string,
	message string,
) (delivered, canceled bool) {
	for _, adminID := range adminIDs {
		if err := sender.Send(ctx, adminID, message); err != nil {
			if ctx.Err() != nil {
				return false, true
			}

			logger.Warn(
				"node monitor: notification failed",
				zap.String("node_uuid", nodeUUID),
				zap.Int64("admin_id", adminID),
				zap.Error(err),
			)

			continue
		}
		delivered = true
	}

	return delivered, false
}
