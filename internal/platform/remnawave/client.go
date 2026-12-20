package platformremnawave

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/platform/closer"
	"go.uber.org/zap"
)

var ErrNotFound = errors.New("страница не найдена")

type Client struct {
	baseURL,
	token string
	http *http.Client
}

func New(baseURL, token string, logger *zap.Logger) *Client {
	transport := chain(http.DefaultTransport, withLogging(logger))

	return &Client{
		baseURL: baseURL,
		token:   token,
		http: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}
}

func Do[T any](ctx context.Context, c *Client, method, path string, body any) (T, error) {
	var result T

	raw, err := c.send(ctx, method, path, body)
	if err != nil {
		return result, err
	}

	if err := json.Unmarshal(raw, &result); err != nil {
		return result, err
	}

	return result, nil
}

// DoNoContent выполняет запрос, успех которого определяется кодом ответа.
// Тело ответа не разбирается, панель может ответить 200 или 204 без тела.
func DoNoContent(ctx context.Context, c *Client, method, path string, body any) error {
	_, err := c.send(ctx, method, path, body)

	return err
}

// send отправляет http запрос в панель и возвращает тело ответа.
func (c *Client) send(ctx context.Context, method, path string, body any) ([]byte, error) {
	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}

		reader = bytes.NewReader(data)
	}

	fullURL := strings.TrimRight(c.baseURL, "/") + path

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { closer.HelpClose(resp.Body, &err) }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ошибка запроса: %d: %s", resp.StatusCode, raw)
	}

	return raw, nil
}
