package torobpay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Provider defines the full TorobPay CPG API client interface.
type Provider interface {
	GetJWT(ctx context.Context) (*JWTResponse, error)
	CheckEligibility(ctx context.Context, amount int64) (*EligibilityResponse, error)
	GetPaymentToken(ctx context.Context, req PaymentTokenRequest) (*PaymentTokenResponse, error)
	Verify(ctx context.Context, paymentToken string) (*TransactionResponse, error)
	Settle(ctx context.Context, paymentToken string) (*TransactionResponse, error)
	Revert(ctx context.Context, paymentToken string) (*TransactionResponse, error)
	Status(ctx context.Context, paymentToken string) (*StatusResponse, error)
	Cancel(ctx context.Context, paymentToken string) (*TransactionResponse, error)
	Update(ctx context.Context, req UpdateOrderRequest) (*TransactionResponse, error)
}

// Client is a thread-safe TorobPay CPG API client with automatic JWT caching and refresh.
type Client struct {
	config               clientConfig
	httpClient           *http.Client
	basicAuthHeaderValue string

	tokenMu        sync.RWMutex
	refreshMu      sync.Mutex
	cachedToken    string
	tokenExpiresAt time.Time
	now            func() time.Time
}

var _ Provider = (*Client)(nil)

// New creates a new TorobPay CPG client.
func New(username, password, clientID, clientSecret, returnURL string, options ...ConfigOption) *Client {
	cfg := clientConfig{
		username:     username,
		password:     password,
		clientID:     clientID,
		clientSecret: clientSecret,
		returnURL:    returnURL,
		baseURL:      DefaultBaseURL,
		timeout:      DefaultTimeout,
		tokenTTL:     DefaultTokenTTL,
	}

	for _, opt := range options {
		if opt != nil {
			opt(&cfg)
		}
	}

	httpClient := cfg.httpClient
	if httpClient == nil {
		timeout := cfg.timeout
		if timeout <= 0 {
			timeout = DefaultTimeout
		}
		httpClient = &http.Client{Timeout: timeout}
	}

	if cfg.tokenTTL <= 0 {
		cfg.tokenTTL = DefaultTokenTTL
	}

	return &Client{
		config:               cfg,
		httpClient:           httpClient,
		basicAuthHeaderValue: generateBasicAuthHeaderValue(cfg.clientID, cfg.clientSecret),
		now:                  time.Now,
	}
}

// NewTorobpay is an alias for New.
func NewTorobpay(username, password, clientID, clientSecret, returnURL string, options ...ConfigOption) *Client {
	return New(username, password, clientID, clientSecret, returnURL, options...)
}

// GetJWT requests a fresh JWT access token from POST /api/online/v1/oauth/token
// and updates the client's cached token.
func (c *Client) GetJWT(ctx context.Context) (*JWTResponse, error) {
	endpoint := c.config.endpointURL(c.config.jwtURL, pathOAuthToken)

	raw, statusCode, err := c.doJSON(ctx, http.MethodPost, endpoint, JWTRequest{
		Username: c.config.username,
		Password: c.config.password,
	}, map[string]string{
		"Authorization": c.basicAuthHeaderValue,
	})
	if err != nil {
		return nil, err
	}

	var res JWTResponse
	if err := json.Unmarshal(raw, &res); err != nil {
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
		return nil, fmt.Errorf("torobpay: decode jwt response (http %d): %w", statusCode, err)
	}

	if statusCode >= http.StatusBadRequest || res.AccessToken == "" {
		if res.Error != nil {
			res.Error.HTTPStatus = statusCode
			return nil, res.Error
		}
		return nil, &APIError{
			HTTPStatus: statusCode,
			Message:    http.StatusText(statusCode),
		}
	}

	c.tokenMu.Lock()
	c.cachedToken = res.AccessToken
	c.tokenExpiresAt = c.now().Add(c.config.tokenTTL)
	c.tokenMu.Unlock()

	return &res, nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.tokenMu.RLock()
	if c.cachedToken != "" && c.now().Before(c.tokenExpiresAt) {
		tok := c.cachedToken
		c.tokenMu.RUnlock()
		return tok, nil
	}
	c.tokenMu.RUnlock()

	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	// Double-check after acquiring refreshMu to avoid thundering herd.
	c.tokenMu.RLock()
	if c.cachedToken != "" && c.now().Before(c.tokenExpiresAt) {
		tok := c.cachedToken
		c.tokenMu.RUnlock()
		return tok, nil
	}
	c.tokenMu.RUnlock()

	res, err := c.GetJWT(ctx)
	if err != nil {
		return "", err
	}
	return res.AccessToken, nil
}

func (c *Client) invalidateToken(failedToken string) {
	c.tokenMu.Lock()
	if c.cachedToken == failedToken {
		c.cachedToken = ""
		c.tokenExpiresAt = time.Time{}
	}
	c.tokenMu.Unlock()
}

// CheckEligibility checks whether the merchant is eligible to offer TorobPay credit
// for the given amount (in Rials). Calls GET /api/online/offer/v1/eligible?amount=...
func (c *Client) CheckEligibility(ctx context.Context, amount int64) (*EligibilityResponse, error) {
	if amount <= 0 {
		return nil, errors.New("torobpay: amount must be positive")
	}

	endpoint, err := appendQueryParam(
		c.config.endpointURL(c.config.eligibleURL, pathEligible),
		"amount",
		strconv.FormatInt(amount, 10),
	)
	if err != nil {
		return nil, err
	}

	return doAuthenticated[EligibilityResponse](c, ctx, http.MethodGet, endpoint, nil)
}

// GetPaymentToken creates a new TorobPay order and returns a payment token and redirect URL.
// Calls POST /api/online/payment/v1/token.
// If req.PaymentMethodTypeDto is empty, it defaults to PaymentMethodOnlineCredit.
// If req.ReturnURL is empty, it defaults to the client's configured returnURL.
func (c *Client) GetPaymentToken(ctx context.Context, req PaymentTokenRequest) (*PaymentTokenResponse, error) {
	if req.Amount <= 0 {
		return nil, errors.New("torobpay: amount must be positive")
	}
	if req.TransactionID == "" {
		return nil, errors.New("torobpay: transactionId is required")
	}
	if len(req.CartList) == 0 {
		return nil, errors.New("torobpay: cartList must contain at least one cart")
	}
	if req.PaymentMethodTypeDto == "" {
		req.PaymentMethodTypeDto = PaymentMethodOnlineCredit
	}
	if req.ReturnURL == "" {
		req.ReturnURL = c.config.returnURL
	}
	if req.ReturnURL == "" {
		return nil, errors.New("torobpay: returnURL is required")
	}

	endpoint := c.config.endpointURL(c.config.paymentTokenURL, pathPaymentToken)
	return doAuthenticated[PaymentTokenResponse](c, ctx, http.MethodPost, endpoint, req)
}

// Verify verifies a completed payment (moves order from W_FOR_VERIFY to W_FOR_SETTLE).
// Calls POST /api/online/payment/v1/verify.
func (c *Client) Verify(ctx context.Context, paymentToken string) (*TransactionResponse, error) {
	if paymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}

	endpoint := c.config.endpointURL(c.config.verifyURL, pathVerify)
	return doAuthenticated[TransactionResponse](c, ctx, http.MethodPost, endpoint, paymentTokenBody{
		PaymentToken: paymentToken,
	})
}

// Settle finalizes a verified payment (moves order from W_FOR_SETTLE to ONGOING).
// Calls POST /api/online/payment/v1/settle.
func (c *Client) Settle(ctx context.Context, paymentToken string) (*TransactionResponse, error) {
	if paymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}

	endpoint := c.config.endpointURL(c.config.settleURL, pathSettle)
	return doAuthenticated[TransactionResponse](c, ctx, http.MethodPost, endpoint, paymentTokenBody{
		PaymentToken: paymentToken,
	})
}

// Revert reverses an unverified payment (within 30 minutes of payment).
// Calls POST /api/online/payment/v1/revert.
func (c *Client) Revert(ctx context.Context, paymentToken string) (*TransactionResponse, error) {
	if paymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}

	endpoint := c.config.endpointURL(c.config.revertURL, pathRevert)
	return doAuthenticated[TransactionResponse](c, ctx, http.MethodPost, endpoint, paymentTokenBody{
		PaymentToken: paymentToken,
	})
}

// Status returns the current status, amount, and transaction ID of an order.
// Calls GET /api/online/payment/v1/status?paymentToken=...
func (c *Client) Status(ctx context.Context, paymentToken string) (*StatusResponse, error) {
	if paymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}

	endpoint, err := appendQueryParam(
		c.config.endpointURL(c.config.statusURL, pathStatus),
		"paymentToken",
		paymentToken,
	)
	if err != nil {
		return nil, err
	}

	return doAuthenticated[StatusResponse](c, ctx, http.MethodGet, endpoint, nil)
}

// Cancel cancels an order (W_FOR_VERIFY, W_FOR_SETTLE, or ONGOING) and triggers refund if needed.
// Calls POST /api/online/payment/v1/cancel.
func (c *Client) Cancel(ctx context.Context, paymentToken string) (*TransactionResponse, error) {
	if paymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}

	endpoint := c.config.endpointURL(c.config.cancelURL, pathCancel)
	return doAuthenticated[TransactionResponse](c, ctx, http.MethodPost, endpoint, paymentTokenBody{
		PaymentToken: paymentToken,
	})
}

// Update updates an ONGOING order's amount and cart items (new amount must be strictly less than previous).
// Calls POST /api/online/payment/v1/update.
// If req.PaymentMethodTypeDto is empty, it defaults to PaymentMethodOnlineCredit.
func (c *Client) Update(ctx context.Context, req UpdateOrderRequest) (*TransactionResponse, error) {
	if req.PaymentToken == "" {
		return nil, errors.New("torobpay: paymentToken is required")
	}
	if req.Amount <= 0 {
		return nil, errors.New("torobpay: amount must be positive")
	}
	if len(req.CartList) == 0 {
		return nil, errors.New("torobpay: cartList must contain at least one cart")
	}
	if req.PaymentMethodTypeDto == "" {
		req.PaymentMethodTypeDto = PaymentMethodOnlineCredit
	}

	endpoint := c.config.endpointURL(c.config.updateURL, pathUpdate)
	return doAuthenticated[TransactionResponse](c, ctx, http.MethodPost, endpoint, req)
}

// ParseCallback parses the form-urlencoded POST callback sent by TorobPay to the merchant's returnURL.
func ParseCallback(r *http.Request) (*CallbackPayload, error) {
	if r == nil {
		return nil, errors.New("torobpay: request is nil")
	}
	if err := r.ParseForm(); err != nil {
		return nil, fmt.Errorf("torobpay: parse callback form: %w", err)
	}

	txID := r.FormValue("transactionId")
	state := CallbackState(r.FormValue("state"))
	amountStr := r.FormValue("amount")

	if txID == "" {
		return nil, errors.New("torobpay: missing transactionId in callback")
	}
	if state != CallbackStateOK && state != CallbackStateFailed {
		return nil, fmt.Errorf("torobpay: unexpected callback state %q", state)
	}

	amount, err := strconv.ParseInt(amountStr, 10, 64)
	if err != nil || amount < 0 {
		return nil, fmt.Errorf("torobpay: invalid callback amount %q", amountStr)
	}

	return &CallbackPayload{
		TransactionID: txID,
		State:         state,
		Amount:        amount,
	}, nil
}

func appendQueryParam(rawURL, key, value string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("torobpay: parse endpoint url: %w", err)
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
