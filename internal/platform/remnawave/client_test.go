package platformremnawave

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"
)

func TestDoRejectsEmptyBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := New(server.URL, "token", zap.NewNop())
	if _, err := Do[map[string]string](
		t.Context(),
		client,
		http.MethodGet,
		"/api/nodes",
		nil,
	); err == nil {
		t.Fatal("ожидалась ошибка разбора пустого тела")
	}
}

func TestDoNoContent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		status       int
		body         string
		wantErr      bool
		wantNotFound bool
	}{
		{name: "пустой ответ 200", status: http.StatusOK},
		{name: "ответ 204", status: http.StatusNoContent},
		{name: "тело не разбирается", status: http.StatusOK, body: "not json"},
		{
			name:         "404",
			status:       http.StatusNotFound,
			wantErr:      true,
			wantNotFound: true,
		},
		{name: "500", status: http.StatusInternalServerError, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tt.status)
					if tt.body != "" {
						_, _ = w.Write([]byte(tt.body))
					}
				}),
			)
			defer server.Close()

			client := New(server.URL, "token", zap.NewNop())
			err := DoNoContent(
				t.Context(),
				client,
				http.MethodPost,
				"/api/hosts/bulk/disable",
				nil,
			)
			if tt.wantErr && err == nil {
				t.Fatal("ожидалась ошибка")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if tt.wantNotFound && !errors.Is(err, ErrNotFound) {
				t.Fatalf("ожидалась ErrNotFound, получили %v", err)
			}
		})
	}
}
