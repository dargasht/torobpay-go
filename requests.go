package torobpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body any, headers map[string]string) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("torobpay: marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("torobpay: create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("torobpay: send request: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, res.StatusCode, fmt.Errorf("torobpay: read response body: %w", err)
	}

	return raw, res.StatusCode, nil
}

func decodeAPIEnvelope[T any](raw []byte, statusCode int) (*T, error) {
	var env apiEnvelope[T]
	if err := json.Unmarshal(raw, &env); err != nil {
		if statusCode >= http.StatusBadRequest {
			msg := strings.TrimSpace(string(raw))
			if msg == "" {
				msg = http.StatusText(statusCode)
			}
			return nil, &APIError{
				HTTPStatus: statusCode,
				Message:    msg,
			}
		}
		return nil, fmt.Errorf("torobpay: decode response (http %d): %w", statusCode, err)
	}

	if statusCode >= http.StatusBadRequest || !env.Successful {
		if env.Error != nil {
			env.Error.HTTPStatus = statusCode
			return nil, env.Error
		}
		return nil, &APIError{
			HTTPStatus: statusCode,
			Message:    http.StatusText(statusCode),
		}
	}

	return &env.Response, nil
}

// doAuthenticated executes an API call with a Bearer JWT token, automatically
// fetching/caching the token and retrying once on HTTP 401.
func doAuthenticated[T any](c *Client, ctx context.Context, method, endpoint string, body any) (*T, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}

	raw, statusCode, err := c.doJSON(ctx, method, endpoint, body, map[string]string{
		"Authorization": "Bearer " + token,
	})
	if err != nil {
		return nil, err
	}

	if statusCode == http.StatusUnauthorized {
		c.invalidateToken(token)
		token, err = c.accessToken(ctx)
		if err != nil {
			return nil, err
		}

		raw, statusCode, err = c.doJSON(ctx, method, endpoint, body, map[string]string{
			"Authorization": "Bearer " + token,
		})
		if err != nil {
			return nil, err
		}
	}

	return decodeAPIEnvelope[T](raw, statusCode)
}
