package torobpay

import (
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the production TorobPay CPG API base URL.
	DefaultBaseURL = "https://cpg.torobpay.com"

	// DefaultTimeout is the default HTTP client timeout.
	DefaultTimeout = 30 * time.Second

	// DefaultTokenTTL is how long a cached JWT access token is considered valid.
	// TorobPay tokens expire after 1 hour; 55 minutes gives a 5-minute safety margin.
	DefaultTokenTTL = 55 * time.Minute

	pathOAuthToken   = "/api/online/v1/oauth/token"
	pathEligible     = "/api/online/offer/v1/eligible"
	pathPaymentToken = "/api/online/payment/v1/token"
	pathVerify       = "/api/online/payment/v1/verify"
	pathSettle       = "/api/online/payment/v1/settle"
	pathRevert       = "/api/online/payment/v1/revert"
	pathStatus       = "/api/online/payment/v1/status"
	pathCancel       = "/api/online/payment/v1/cancel"
	pathUpdate       = "/api/online/payment/v1/update"
)

// ConfigOption customizes a TorobPay client configuration.
type ConfigOption func(*clientConfig)

type clientConfig struct {
	username     string
	password     string
	clientID     string
	clientSecret string
	returnURL    string
	baseURL      string

	jwtURL          string
	eligibleURL     string
	paymentTokenURL string
	verifyURL       string
	settleURL       string
	revertURL       string
	statusURL       string
	cancelURL       string
	updateURL       string

	httpClient *http.Client
	timeout    time.Duration
	tokenTTL   time.Duration
}

func (c *clientConfig) endpointURL(override, path string) string {
	if override != "" {
		return override
	}
	return strings.TrimRight(c.baseURL, "/") + path
}

// WithUsername overrides the merchant username.
func WithUsername(username string) ConfigOption {
	return func(c *clientConfig) {
		c.username = username
	}
}

// WithPassword overrides the merchant password.
func WithPassword(password string) ConfigOption {
	return func(c *clientConfig) {
		c.password = password
	}
}

// WithClientID overrides the OAuth client ID.
func WithClientID(clientID string) ConfigOption {
	return func(c *clientConfig) {
		c.clientID = clientID
	}
}

// WithClientSecret overrides the OAuth client secret.
func WithClientSecret(clientSecret string) ConfigOption {
	return func(c *clientConfig) {
		c.clientSecret = clientSecret
	}
}

// WithReturnURL sets the default callback URL used when PaymentTokenRequest.ReturnURL is empty.
func WithReturnURL(returnURL string) ConfigOption {
	return func(c *clientConfig) {
		c.returnURL = returnURL
	}
}

// WithBaseURL overrides the API base URL (default: https://cpg.torobpay.com).
func WithBaseURL(baseURL string) ConfigOption {
	return func(c *clientConfig) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithJWTURL overrides the full OAuth token endpoint URL.
func WithJWTURL(jwtURL string) ConfigOption {
	return func(c *clientConfig) {
		c.jwtURL = jwtURL
	}
}

// WithEligibleURL overrides the full eligibility endpoint URL.
func WithEligibleURL(eligibleURL string) ConfigOption {
	return func(c *clientConfig) {
		c.eligibleURL = eligibleURL
	}
}

// WithPaymentTokenURL overrides the full payment token endpoint URL.
func WithPaymentTokenURL(paymentTokenURL string) ConfigOption {
	return func(c *clientConfig) {
		c.paymentTokenURL = paymentTokenURL
	}
}

// WithVerifyURL overrides the full payment verify endpoint URL.
func WithVerifyURL(verifyURL string) ConfigOption {
	return func(c *clientConfig) {
		c.verifyURL = verifyURL
	}
}

// WithSettleURL overrides the full payment settle endpoint URL.
func WithSettleURL(settleURL string) ConfigOption {
	return func(c *clientConfig) {
		c.settleURL = settleURL
	}
}

// WithRevertURL overrides the full payment revert endpoint URL.
func WithRevertURL(revertURL string) ConfigOption {
	return func(c *clientConfig) {
		c.revertURL = revertURL
	}
}

// WithStatusURL overrides the full payment status endpoint URL.
func WithStatusURL(statusURL string) ConfigOption {
	return func(c *clientConfig) {
		c.statusURL = statusURL
	}
}

// WithCancelURL overrides the full payment cancel endpoint URL.
func WithCancelURL(cancelURL string) ConfigOption {
	return func(c *clientConfig) {
		c.cancelURL = cancelURL
	}
}

// WithUpdateURL overrides the full order update endpoint URL.
func WithUpdateURL(updateURL string) ConfigOption {
	return func(c *clientConfig) {
		c.updateURL = updateURL
	}
}

// WithHTTPClient sets a custom *http.Client for all API requests.
func WithHTTPClient(httpClient *http.Client) ConfigOption {
	return func(c *clientConfig) {
		c.httpClient = httpClient
	}
}

// WithTimeout sets the timeout for the default HTTP client (ignored if WithHTTPClient is provided).
func WithTimeout(timeout time.Duration) ConfigOption {
	return func(c *clientConfig) {
		c.timeout = timeout
	}
}

// WithTokenTTL sets how long the cached JWT access token is reused before refreshing.
func WithTokenTTL(ttl time.Duration) ConfigOption {
	return func(c *clientConfig) {
		c.tokenTTL = ttl
	}
}
