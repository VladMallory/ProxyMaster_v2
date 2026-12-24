package referralremnawave

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const testAPIKey = "token=secret"

func newTestPanel(t *testing.T, handler http.HandlerFunc) *Panel {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := platformremnawave.New(server.URL, "jwt", zap.NewNop())

	return NewPanel(client, testAPIKey)
}

//nolint:funlen
func TestPanelUser(t *testing.T) {
	t.Parallel()

	t.Run("читает id, срок и lifetime-трафик", func(t *testing.T) {
		t.Parallel()

		panel := newTestPanel(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodGet, r.Method)
			require.Equal(t, "/api/users/by-username/200", r.URL.Path)
			require.Equal(t, testAPIKey, r.URL.RawQuery)
			require.Equal(t, "Bearer jwt", r.Header.Get("Authorization"))

			_, _ = w.Write([]byte(`{
				"response": {
					"id": 55,
					"expireAt": "2026-02-09T12:00:00Z",
					"userTraffic": {
						"usedTrafficBytes": 100,
						"lifetimeUsedTrafficBytes": 2147483648
					}
				}
			}`))
		})

		got, err := panel.User(context.Background(), "200")
		require.NoError(t, err)

		require.Equal(t, 55, got.ID)
		require.Equal(t, time.Date(2026, 2, 9, 12, 0, 0, 0, time.UTC), got.ExpireAt)
		require.Equal(t, int64(2147483648), got.LifetimeTrafficBytes)
	})

	t.Run("если lifetime не отдан, берём текущий период", func(t *testing.T) {
		t.Parallel()

		panel := newTestPanel(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{
				"response": {
					"id": 55,
					"expireAt": "2026-02-09T12:00:00Z",
					"userTraffic": {
						"usedTrafficBytes": 104857600,
						"lifetimeUsedTrafficBytes": 0
					}
				}
			}`))
		})

		got, err := panel.User(context.Background(), "200")
		require.NoError(t, err)
		require.Equal(t, int64(104857600), got.LifetimeTrafficBytes)
	})

	t.Run("404 — пользователя нет", func(t *testing.T) {
		t.Parallel()

		panel := newTestPanel(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

		_, err := panel.User(context.Background(), "200")
		require.ErrorIs(t, err, referral.ErrUserNotFound)
	})

	t.Run("500 — обычная ошибка панели", func(t *testing.T) {
		t.Parallel()

		panel := newTestPanel(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
		})

		_, err := panel.User(context.Background(), "200")
		require.Error(t, err)
		require.False(t, errors.Is(err, referral.ErrUserNotFound))
	})
}

func TestPanelExtendTo(t *testing.T) {
	t.Parallel()

	target := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)

	t.Run("передаёт точную абсолютную дату", func(t *testing.T) {
		t.Parallel()

		var gotID float64
		var gotExpire string

		panel := newTestPanel(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPatch, r.Method)
			require.Equal(t, "/api/users/", r.URL.Path)
			require.Equal(t, testAPIKey, r.URL.RawQuery)

			var body struct {
				ID       int    `json:"id"`
				ExpireAt string `json:"expireAt"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			gotID = float64(body.ID)
			gotExpire = body.ExpireAt

			w.WriteHeader(http.StatusOK)
		})

		err := panel.ExtendTo(context.Background(), 55, target)
		require.NoError(t, err)
		require.Equal(t, float64(55), gotID)
		require.Equal(t, "2026-04-10T12:00:00Z", gotExpire)
	})

	t.Run("ошибка панели возвращается", func(t *testing.T) {
		t.Parallel()

		panel := newTestPanel(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad expire"}`))
		})

		err := panel.ExtendTo(context.Background(), 55, target)
		require.Error(t, err)
	})
}
