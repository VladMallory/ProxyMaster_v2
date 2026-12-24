package referralremnawave

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
)

type userResponse struct {
	Response struct {
		ID       int    `json:"id"`
		ExpireAt string `json:"expireAt"`
		Traffic  struct {
			UsedTrafficBytes         int64 `json:"usedTrafficBytes"`
			LifetimeUsedTrafficBytes int64 `json:"lifetimeUsedTrafficBytes"`
		} `json:"userTraffic"`
	} `json:"response"`
}

// Panel читает трафик и срок подписки и выставляет абсолютную дату окончания.
type Panel struct {
	client *platformremnawave.Client
	apiKey string
}

func NewPanel(client *platformremnawave.Client, apiKey string) *Panel {
	return &Panel{client: client, apiKey: apiKey}
}

func (p *Panel) User(
	ctx context.Context,
	username string,
) (referral.PanelUser, error) {
	path := "/api/users/by-username/" + url.PathEscape(username) + "?" + p.apiKey

	resp, err := platformremnawave.Do[userResponse](
		ctx,
		p.client,
		http.MethodGet,
		path,
		nil,
	)
	if errors.Is(err, platformremnawave.ErrNotFound) {
		return referral.PanelUser{}, referral.ErrUserNotFound
	}
	if err != nil {
		return referral.PanelUser{}, fmt.Errorf("рефералка: пользователь панели: %w", err)
	}

	expireAt, err := time.Parse(time.RFC3339, resp.Response.ExpireAt)
	if err != nil {
		return referral.PanelUser{}, fmt.Errorf("рефералка: expireAt: %w", err)
	}

	// lifetime не сбрасывается по стратегии MONTH. Если панель его не отдала,
	// берём текущий период: для разовой проверки это лучше, чем ноль.
	traffic := resp.Response.Traffic.LifetimeUsedTrafficBytes
	if resp.Response.Traffic.UsedTrafficBytes > traffic {
		traffic = resp.Response.Traffic.UsedTrafficBytes
	}

	return referral.PanelUser{
		ID:                   resp.Response.ID,
		ExpireAt:             expireAt,
		LifetimeTrafficBytes: traffic,
	}, nil
}

// ExtendTo выставляет срок подписки в target. Повторный вызов с тем же target
// безопасен: это абсолютная дата, а не прибавление дней.
func (p *Panel) ExtendTo(
	ctx context.Context,
	userID int,
	target time.Time,
) error {
	body := map[string]any{
		"id":       userID,
		"expireAt": target.UTC().Format(time.RFC3339),
	}

	if err := platformremnawave.DoNoContent(
		ctx,
		p.client,
		http.MethodPatch,
		"/api/users/?"+p.apiKey,
		body,
	); err != nil {
		return fmt.Errorf("рефералка: продлить подписку: %w", err)
	}

	return nil
}

var _ referral.Panel = (*Panel)(nil)
