package torobpay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newMockServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *Client) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client := New(
		"myuser",
		"mypassword",
		"client_id",
		"client_secret",
		"https://merchant.example.com/callback",
		WithBaseURL(srv.URL),
		WithHTTPClient(srv.Client()),
	)
	return srv, client
}

func TestGetJWT_Success(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != pathOAuthToken {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != expectedBasicAuth("client_id", "client_secret") {
			t.Errorf("Authorization header = %q, want %q", got, expectedBasicAuth("client_id", "client_secret"))
		}
		var body JWTRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Username != "myuser" || body.Password != "mypassword" {
			t.Errorf("unexpected credentials: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"jwt-token-123"}`))
	})

	res, err := client.GetJWT(context.Background())
	if err != nil {
		t.Fatalf("GetJWT() error = %v", err)
	}
	if res.AccessToken != "jwt-token-123" {
		t.Errorf("AccessToken = %q, want %q", res.AccessToken, "jwt-token-123")
	}
}

func TestGetJWT_APIError(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"successful":false,"error":{"code":1099,"message":"merchant inactive","data":null,"user_message":""}}`))
	})

	_, err := client.GetJWT(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != http.StatusForbidden || apiErr.Code != ErrCodeMerchantInactive {
		t.Errorf("unexpected apiErr: %+v", apiErr)
	}
}

func TestTokenCachingAnd401Retry(t *testing.T) {
	var oauthCalls atomic.Int32
	var statusCalls atomic.Int32

	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathOAuthToken:
			n := oauthCalls.Add(1)
			tok := "token-1"
			if n > 1 {
				tok = "token-2"
			}
			_, _ = w.Write([]byte(`{"access_token":"` + tok + `"}`))
		case pathStatus:
			call := statusCalls.Add(1)
			auth := r.Header.Get("Authorization")
			if call == 3 && auth == "Bearer token-1" {
				// Simulate expired token on 3rd status call -> should trigger refresh and retry
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"successful":false,"error":{"code":1000,"message":"Merchant is not authenticated"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"successful":true,"response":{"status":"SETTLE","amount":500000,"transactionId":"txn-1"}}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	})

	ctx := context.Background()

	// Call 1 & 2 should share token-1 (only 1 OAuth call)
	if _, err := client.Status(ctx, "pt-1"); err != nil {
		t.Fatalf("Status 1 error = %v", err)
	}
	if _, err := client.Status(ctx, "pt-1"); err != nil {
		t.Fatalf("Status 2 error = %v", err)
	}
	if got := oauthCalls.Load(); got != 1 {
		t.Fatalf("oauthCalls = %d, want 1", got)
	}

	// Call 3 gets 401 -> client refreshes token -> retries and succeeds
	res, err := client.Status(ctx, "pt-1")
	if err != nil {
		t.Fatalf("Status 3 error = %v", err)
	}
	if res.Status != StatusSettle || res.Amount != 500000 || res.TransactionID != "txn-1" {
		t.Errorf("unexpected StatusResponse: %+v", res)
	}
	if got := oauthCalls.Load(); got != 2 {
		t.Fatalf("oauthCalls after 401 retry = %d, want 2", got)
	}
}

func TestTokenExpiryRefresh(t *testing.T) {
	var oauthCalls atomic.Int32
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathOAuthToken:
			oauthCalls.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
		case pathEligible:
			_, _ = w.Write([]byte(`{"successful":true,"response":{"eligible":true,"title_message":"ok","description":"desc"}}`))
		}
	})
	client.now = func() time.Time { return now }

	ctx := context.Background()
	if _, err := client.CheckEligibility(ctx, 500_000); err != nil {
		t.Fatalf("CheckEligibility 1 error = %v", err)
	}
	// Advance time past DefaultTokenTTL (55m)
	now = now.Add(56 * time.Minute)
	if _, err := client.CheckEligibility(ctx, 500_000); err != nil {
		t.Fatalf("CheckEligibility 2 error = %v", err)
	}
	if got := oauthCalls.Load(); got != 2 {
		t.Errorf("oauthCalls = %d, want 2", got)
	}
}

func TestCheckEligibility(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathOAuthToken {
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != pathEligible {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("amount"); got != "250000" {
			t.Errorf("amount query = %q, want 250000", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q, want Bearer tok", got)
		}
		_, _ = w.Write([]byte(`{"successful":true,"response":{"eligible":true,"title_message":"پرداخت اقساطی با ترب پی","description":"در ۴ قسط"}}`))
	})

	res, err := client.CheckEligibility(context.Background(), 250_000)
	if err != nil {
		t.Fatalf("CheckEligibility() error = %v", err)
	}
	if !res.Eligible || res.TitleMessage != "پرداخت اقساطی با ترب پی" || res.Description != "در ۴ قسط" {
		t.Errorf("unexpected response: %+v", res)
	}

	if _, err := client.CheckEligibility(context.Background(), 0); err == nil {
		t.Error("expected validation error for amount=0")
	}
}

func TestGetPaymentToken(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathOAuthToken {
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != pathPaymentToken {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body PaymentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.PaymentMethodTypeDto != PaymentMethodOnlineCredit {
			t.Errorf("PaymentMethodTypeDto = %q, want %q", body.PaymentMethodTypeDto, PaymentMethodOnlineCredit)
		}
		if body.ReturnURL != "https://merchant.example.com/callback" {
			t.Errorf("ReturnURL = %q, want default client returnURL", body.ReturnURL)
		}
		if len(body.CartList) != 1 || len(body.CartList[0].CartItems) != 1 {
			t.Fatalf("unexpected CartList: %+v", body.CartList)
		}
		if body.CartList[0].CartItems[0].CommissionType == nil || *body.CartList[0].CartItems[0].CommissionType != 0 {
			t.Errorf("CommissionType = %v, want 0", body.CartList[0].CartItems[0].CommissionType)
		}
		_, _ = w.Write([]byte(`{"successful":true,"response":{"paymentToken":"abc123xyz","paymentPageUrl":"https://cpg.torobpay.com/payment/brief-details?payment_token=abc123xyz"}}`))
	})

	res, err := client.GetPaymentToken(context.Background(), PaymentTokenRequest{
		Amount:        1_200_000,
		TransactionID: "txn-001",
		CartList: []Cart{
			{
				CartID:      "cart-1",
				TotalAmount: 1_200_000,
				CartItems: []CartItem{
					{
						ID:             "item-1",
						Name:           "Headphones",
						Count:          1,
						Amount:         1_200_000,
						Category:       "Electronics",
						CommissionType: IntPtr(0),
					},
				},
			},
		},
		Address:                 "Tehran, Valiasr St",
		PostalCode:              "1234567890",
		CustomerFullName:        "Ali Rezaei",
		City:                    "Tehran",
		Province:                "Tehran",
		RegistrationPhoneNumber: "09123456789",
	})
	if err != nil {
		t.Fatalf("GetPaymentToken() error = %v", err)
	}
	if res.PaymentToken != "abc123xyz" {
		t.Errorf("PaymentToken = %q, want abc123xyz", res.PaymentToken)
	}
	if !strings.Contains(res.PaymentPageURL, "abc123xyz") {
		t.Errorf("PaymentPageURL = %q", res.PaymentPageURL)
	}
}

func TestVerifySettleRevertCancel(t *testing.T) {
	tests := []struct {
		name     string
		wantPath string
		call     func(c *Client) (*TransactionResponse, error)
	}{
		{
			name:     "Verify",
			wantPath: pathVerify,
			call:     func(c *Client) (*TransactionResponse, error) { return c.Verify(context.Background(), "pt-123") },
		},
		{
			name:     "Settle",
			wantPath: pathSettle,
			call:     func(c *Client) (*TransactionResponse, error) { return c.Settle(context.Background(), "pt-123") },
		},
		{
			name:     "Revert",
			wantPath: pathRevert,
			call:     func(c *Client) (*TransactionResponse, error) { return c.Revert(context.Background(), "pt-123") },
		},
		{
			name:     "Cancel",
			wantPath: pathCancel,
			call:     func(c *Client) (*TransactionResponse, error) { return c.Cancel(context.Background(), "pt-123") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == pathOAuthToken {
					_, _ = w.Write([]byte(`{"access_token":"tok"}`))
					return
				}
				if r.Method != http.MethodPost || r.URL.Path != tt.wantPath {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				var body paymentTokenBody
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body.PaymentToken != "pt-123" {
					t.Errorf("paymentToken = %q, want pt-123", body.PaymentToken)
				}
				_, _ = w.Write([]byte(`{"successful":true,"response":{"transactionId":"txn-001"}}`))
			})

			res, err := tt.call(client)
			if err != nil {
				t.Fatalf("%s() error = %v", tt.name, err)
			}
			if res.TransactionID != "txn-001" {
				t.Errorf("TransactionID = %q, want txn-001", res.TransactionID)
			}
		})
	}
}

func TestUpdateOrder(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathOAuthToken {
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != pathUpdate {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body UpdateOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.PaymentToken != "pt-123" || body.Amount != 900_000 || body.PaymentMethodTypeDto != PaymentMethodOnlineCredit {
			t.Errorf("unexpected update payload: %+v", body)
		}
		_, _ = w.Write([]byte(`{"successful":true,"response":{"transactionId":"txn-001"}}`))
	})

	res, err := client.Update(context.Background(), UpdateOrderRequest{
		PaymentToken: "pt-123",
		Amount:       900_000,
		CartList: []Cart{
			{
				CartID:      "cart-1",
				TotalAmount: 900_000,
				CartItems: []CartItem{
					{ID: "item-1", Name: "Headphones", Count: 1, Amount: 900_000, Category: "Electronics"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if res.TransactionID != "txn-001" {
		t.Errorf("TransactionID = %q, want txn-001", res.TransactionID)
	}
}

func TestParseCallback(t *testing.T) {
	form := url.Values{}
	form.Set("transactionId", "12345")
	form.Set("state", "OK")
	form.Set("amount", "10000")

	req := httptest.NewRequest(http.MethodPost, "/callback", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	cb, err := ParseCallback(req)
	if err != nil {
		t.Fatalf("ParseCallback() error = %v", err)
	}
	if !cb.IsOK() || cb.TransactionID != "12345" || cb.Amount != 10000 {
		t.Errorf("unexpected callback: %+v", cb)
	}

	// FAILED callback
	form.Set("state", "FAILED")
	reqFail := httptest.NewRequest(http.MethodPost, "/callback", strings.NewReader(form.Encode()))
	reqFail.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	cbFail, err := ParseCallback(reqFail)
	if err != nil {
		t.Fatalf("ParseCallback(FAILED) error = %v", err)
	}
	if cbFail.IsOK() || cbFail.State != CallbackStateFailed {
		t.Errorf("expected FAILED callback, got %+v", cbFail)
	}

	// Missing transactionId
	reqBad := httptest.NewRequest(http.MethodPost, "/callback", strings.NewReader("state=OK&amount=1000"))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := ParseCallback(reqBad); err == nil {
		t.Error("expected error for missing transactionId")
	}
}

func TestConcurrentCalls(t *testing.T) {
	var oauthCalls atomic.Int32
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathOAuthToken:
			oauthCalls.Add(1)
			time.Sleep(10 * time.Millisecond)
			_, _ = w.Write([]byte(`{"access_token":"concurrent-tok"}`))
		case pathStatus:
			_, _ = w.Write([]byte(`{"successful":true,"response":{"status":"PENDING","amount":200000,"transactionId":"txn-c"}}`))
		}
	})

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.Status(context.Background(), "pt-c"); err != nil {
				t.Errorf("concurrent Status() error = %v", err)
			}
		}()
	}
	wg.Wait()

	if got := oauthCalls.Load(); got != 1 {
		t.Errorf("oauthCalls under cold concurrency = %d, want 1", got)
	}
}

func TestAPIError_ErrorFormatting(t *testing.T) {
	tests := []struct {
		name string
		err  *APIError
		want string
	}{
		{
			name: "with message",
			err:  &APIError{HTTPStatus: 400, Code: 1065, Message: "too late for revert"},
			want: "torobpay: http 400 (code 1065): too late for revert",
		},
		{
			name: "with user_message fallback",
			err:  &APIError{HTTPStatus: 400, Code: 1011, UserMessage: "مبلغ نامعتبر است"},
			want: "torobpay: http 400 (code 1011): مبلغ نامعتبر است",
		},
		{
			name: "no messages",
			err:  &APIError{HTTPStatus: 500, Code: 0},
			want: "torobpay: http 500 (code 0)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantAPI    bool
		wantCode   int
	}{
		{
			name:       "non-JSON 502 HTML",
			statusCode: http.StatusBadGateway,
			body:       "<html>Bad Gateway</html>",
			wantAPI:    true,
		},
		{
			name:       "empty 503 body",
			statusCode: http.StatusServiceUnavailable,
			body:       "",
			wantAPI:    true,
		},
		{
			name:       "200 with malformed JSON",
			statusCode: http.StatusOK,
			body:       "{not-json",
			wantAPI:    false,
		},
		{
			name:       "200 with successful=false and error",
			statusCode: http.StatusOK,
			body:       `{"successful":false,"error":{"code":1053,"message":"invalid order state"}}`,
			wantAPI:    true,
			wantCode:   ErrCodeInvalidOrderState,
		},
		{
			name:       "400 with successful=false and nil error",
			statusCode: http.StatusBadRequest,
			body:       `{"successful":false}`,
			wantAPI:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == pathOAuthToken {
					_, _ = w.Write([]byte(`{"access_token":"tok"}`))
					return
				}
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			})

			_, err := client.Verify(context.Background(), "pt-1")
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			var apiErr *APIError
			isAPI := errors.As(err, &apiErr)
			if isAPI != tt.wantAPI {
				t.Fatalf("errors.As(*APIError) = %v, want %v (err=%v)", isAPI, tt.wantAPI, err)
			}
			if isAPI {
				if apiErr.HTTPStatus != tt.statusCode {
					t.Errorf("HTTPStatus = %d, want %d", apiErr.HTTPStatus, tt.statusCode)
				}
				if tt.wantCode != 0 && apiErr.Code != tt.wantCode {
					t.Errorf("Code = %d, want %d", apiErr.Code, tt.wantCode)
				}
			}
		})
	}
}

func TestGetJWT_EdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantAPI    bool
	}{
		{"non-JSON 502", http.StatusBadGateway, "Bad Gateway", true},
		{"empty 503", http.StatusServiceUnavailable, "", true},
		{"200 empty access_token", http.StatusOK, `{"access_token":""}`, true},
		{"200 malformed JSON", http.StatusOK, `{bad`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			})

			_, err := client.GetJWT(context.Background())
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			var apiErr *APIError
			if got := errors.As(err, &apiErr); got != tt.wantAPI {
				t.Errorf("errors.As(*APIError) = %v, want %v (err=%v)", got, tt.wantAPI, err)
			}
		})
	}
}

func TestContextCancellation(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"tok"}`))
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client.GetJWT(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	c := New("u", "p", "cid", "csec", "")
	ctx := context.Background()

	validCart := []Cart{{CartID: "c1", TotalAmount: 1000, CartItems: []CartItem{{ID: "i1", Name: "n", Count: 1, Amount: 1000, Category: "cat"}}}}

	if _, err := c.CheckEligibility(ctx, -100); err == nil {
		t.Error("expected error for negative amount")
	}
	if _, err := c.GetPaymentToken(ctx, PaymentTokenRequest{}); err == nil {
		t.Error("expected error for zero amount")
	}
	if _, err := c.GetPaymentToken(ctx, PaymentTokenRequest{Amount: 1000}); err == nil {
		t.Error("expected error for empty transactionId")
	}
	if _, err := c.GetPaymentToken(ctx, PaymentTokenRequest{Amount: 1000, TransactionID: "t1"}); err == nil {
		t.Error("expected error for empty cartList")
	}
	if _, err := c.GetPaymentToken(ctx, PaymentTokenRequest{Amount: 1000, TransactionID: "t1", CartList: validCart}); err == nil {
		t.Error("expected error for empty returnURL")
	}
	if _, err := c.Verify(ctx, ""); err == nil {
		t.Error("expected error for empty paymentToken in Verify")
	}
	if _, err := c.Settle(ctx, ""); err == nil {
		t.Error("expected error for empty paymentToken in Settle")
	}
	if _, err := c.Revert(ctx, ""); err == nil {
		t.Error("expected error for empty paymentToken in Revert")
	}
	if _, err := c.Status(ctx, ""); err == nil {
		t.Error("expected error for empty paymentToken in Status")
	}
	if _, err := c.Cancel(ctx, ""); err == nil {
		t.Error("expected error for empty paymentToken in Cancel")
	}
	if _, err := c.Update(ctx, UpdateOrderRequest{}); err == nil {
		t.Error("expected error for empty paymentToken in Update")
	}
	if _, err := c.Update(ctx, UpdateOrderRequest{PaymentToken: "pt"}); err == nil {
		t.Error("expected error for zero amount in Update")
	}
	if _, err := c.Update(ctx, UpdateOrderRequest{PaymentToken: "pt", Amount: 500}); err == nil {
		t.Error("expected error for empty cartList in Update")
	}
}

func TestEndpointSpecificErrorsAndPersistent401(t *testing.T) {
	t.Run("revert too late 1065", func(t *testing.T) {
		_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == pathOAuthToken {
				_, _ = w.Write([]byte(`{"access_token":"tok"}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"successful":false,"error":{"code":1065,"message":"too late for revert"}}`))
		})
		_, err := client.Revert(context.Background(), "pt-1")
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeTooLateForRevert {
			t.Fatalf("expected ErrCodeTooLateForRevert, got %v", err)
		}
	})

	t.Run("update discounted order 1016", func(t *testing.T) {
		_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == pathOAuthToken {
				_, _ = w.Write([]byte(`{"access_token":"tok"}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"successful":false,"error":{"code":1016,"message":"orders with discounts cannot be updated"}}`))
		})
		_, err := client.Update(context.Background(), UpdateOrderRequest{
			PaymentToken: "pt-1",
			Amount:       500_000,
			CartList:     []Cart{{CartID: "c1", TotalAmount: 500_000}},
		})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeOrderHasDiscount {
			t.Fatalf("expected ErrCodeOrderHasDiscount, got %v", err)
		}
	})

	t.Run("persistent 401 stops after single retry", func(t *testing.T) {
		var oauthCalls atomic.Int32
		_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == pathOAuthToken {
				oauthCalls.Add(1)
				_, _ = w.Write([]byte(`{"access_token":"bad-tok"}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"successful":false,"error":{"code":1000,"message":"Merchant is not authenticated"}}`))
		})
		_, err := client.Status(context.Background(), "pt-1")
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusUnauthorized {
			t.Fatalf("expected 401 APIError, got %v", err)
		}
		if got := oauthCalls.Load(); got != 2 {
			t.Errorf("oauthCalls = %d, want 2 (initial + 1 retry)", got)
		}
	})
}

func TestStatus_QueryEncoding(t *testing.T) {
	specialToken := "tok+with/chars=1&2"
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathOAuthToken {
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		if got := r.URL.Query().Get("paymentToken"); got != specialToken {
			t.Errorf("paymentToken query = %q, want %q", got, specialToken)
		}
		_, _ = w.Write([]byte(`{"successful":true,"response":{"status":"VERIFY","amount":300000,"transactionId":"txn-q"}}`))
	})

	res, err := client.Status(context.Background(), specialToken)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if res.Status != StatusVerify {
		t.Errorf("Status = %q, want %q", res.Status, StatusVerify)
	}
}

func TestGetPaymentToken_CustomOverridesPreserved(t *testing.T) {
	_, client := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathOAuthToken {
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		var body PaymentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.ReturnURL != "https://custom.example.com/cb" {
			t.Errorf("ReturnURL = %q, want custom override", body.ReturnURL)
		}
		if body.PaymentMethodTypeDto != "CUSTOM_METHOD" {
			t.Errorf("PaymentMethodTypeDto = %q, want CUSTOM_METHOD", body.PaymentMethodTypeDto)
		}
		_, _ = w.Write([]byte(`{"successful":true,"response":{"paymentToken":"pt","paymentPageUrl":"https://pay"}}`))
	})

	_, err := client.GetPaymentToken(context.Background(), PaymentTokenRequest{
		Amount:               500_000,
		TransactionID:        "tx-override",
		ReturnURL:            "https://custom.example.com/cb",
		PaymentMethodTypeDto: "CUSTOM_METHOD",
		CartList:             []Cart{{CartID: "c1", TotalAmount: 500_000}},
	})
	if err != nil {
		t.Fatalf("GetPaymentToken() error = %v", err)
	}
}

func TestParseCallback_EdgeCases(t *testing.T) {
	var nilCB *CallbackPayload
	if nilCB.IsOK() {
		t.Error("nil CallbackPayload.IsOK() should be false")
	}

	if _, err := ParseCallback(nil); err == nil {
		t.Error("expected error for nil request")
	}

	cases := []struct {
		name string
		body string
	}{
		{"invalid state", "transactionId=1&state=UNKNOWN&amount=100"},
		{"non-numeric amount", "transactionId=1&state=OK&amount=abc"},
		{"negative amount", "transactionId=1&state=OK&amount=-50"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/cb", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if _, err := ParseCallback(req); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}
