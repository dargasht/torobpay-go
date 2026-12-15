package torobpay

import (
	"net/http"
	"testing"
	"time"
)

func TestConfigOptions(t *testing.T) {
	customHTTP := &http.Client{Timeout: 5 * time.Second}

	c := NewTorobpay(
		"u1", "p1", "cid1", "csec1", "https://ret1.example.com",
		nil, // nil option should be safely ignored
		WithUsername("u2"),
		WithPassword("p2"),
		WithClientID("cid2"),
		WithClientSecret("csec2"),
		WithReturnURL("https://ret2.example.com"),
		WithBaseURL("https://sandbox.torobpay.com/"),
		WithBaseURL("   "), // blank should not overwrite
		WithJWTURL("https://custom/jwt"),
		WithEligibleURL("https://custom/eligible"),
		WithPaymentTokenURL("https://custom/token"),
		WithVerifyURL("https://custom/verify"),
		WithSettleURL("https://custom/settle"),
		WithRevertURL("https://custom/revert"),
		WithStatusURL("https://custom/status"),
		WithCancelURL("https://custom/cancel"),
		WithUpdateURL("https://custom/update"),
		WithHTTPClient(customHTTP),
		WithTimeout(99*time.Second),
		WithTokenTTL(10*time.Minute),
	)

	if c.config.username != "u2" || c.config.password != "p2" {
		t.Errorf("credentials not overridden: %q / %q", c.config.username, c.config.password)
	}
	if c.basicAuthHeaderValue != expectedBasicAuth("cid2", "csec2") {
		t.Errorf("basicAuthHeaderValue = %q, want %q", c.basicAuthHeaderValue, expectedBasicAuth("cid2", "csec2"))
	}
	if c.config.returnURL != "https://ret2.example.com" {
		t.Errorf("returnURL = %q", c.config.returnURL)
	}
	if c.config.baseURL != "https://sandbox.torobpay.com" {
		t.Errorf("baseURL = %q, want trimmed url", c.config.baseURL)
	}
	if c.httpClient != customHTTP {
		t.Error("expected custom httpClient to be used")
	}
	if c.config.tokenTTL != 10*time.Minute {
		t.Errorf("tokenTTL = %v, want 10m", c.config.tokenTTL)
	}

	urlChecks := []struct {
		got, want string
	}{
		{c.config.endpointURL(c.config.jwtURL, pathOAuthToken), "https://custom/jwt"},
		{c.config.endpointURL(c.config.eligibleURL, pathEligible), "https://custom/eligible"},
		{c.config.endpointURL(c.config.paymentTokenURL, pathPaymentToken), "https://custom/token"},
		{c.config.endpointURL(c.config.verifyURL, pathVerify), "https://custom/verify"},
		{c.config.endpointURL(c.config.settleURL, pathSettle), "https://custom/settle"},
		{c.config.endpointURL(c.config.revertURL, pathRevert), "https://custom/revert"},
		{c.config.endpointURL(c.config.statusURL, pathStatus), "https://custom/status"},
		{c.config.endpointURL(c.config.cancelURL, pathCancel), "https://custom/cancel"},
		{c.config.endpointURL(c.config.updateURL, pathUpdate), "https://custom/update"},
	}
	for _, tc := range urlChecks {
		if tc.got != tc.want {
			t.Errorf("endpointURL = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestDefaultConfigValues(t *testing.T) {
	c := New("u", "p", "cid", "csec", "https://ret.example.com", WithTimeout(0), WithTokenTTL(-1))

	if c.config.baseURL != DefaultBaseURL {
		t.Errorf("baseURL = %q, want %q", c.config.baseURL, DefaultBaseURL)
	}
	if c.httpClient.Timeout != DefaultTimeout {
		t.Errorf("httpClient.Timeout = %v, want %v", c.httpClient.Timeout, DefaultTimeout)
	}
	if c.config.tokenTTL != DefaultTokenTTL {
		t.Errorf("tokenTTL = %v, want %v", c.config.tokenTTL, DefaultTokenTTL)
	}
	if got := c.config.endpointURL(c.config.eligibleURL, pathEligible); got != DefaultBaseURL+pathEligible {
		t.Errorf("default eligible URL = %q", got)
	}
}
