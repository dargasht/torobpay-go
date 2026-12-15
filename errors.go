package torobpay

import (
	"encoding/json"
	"fmt"
)

// Documented TorobPay logical error codes.
const (
	ErrCodeAuthOrMissingParam = 1000 // invalid Basic header / Merchant is not authenticated / missing query param
	ErrCodeInvalidInput       = 1003 // invalid input
	ErrCodeInvalidToken       = 1005 // invalid token
	ErrCodeOrderNotFound      = 1007 // no order
	ErrCodeInvalidFormat      = 1011 // invalid Basic header Format / Invalid amount / can't create order
	ErrCodeOrderHasDiscount   = 1016 // orders with discounts cannot be updated
	ErrCodeMerchantNotFound   = 1017 // invalid Basic header, No merchant
	ErrCodeMissingCredentials = 1023 // no username or password
	ErrCodeTokenOrderMismatch = 1048 // not matching token and order
	ErrCodeInvalidOrderState  = 1053 // invalid order state
	ErrCodeTooLateForRevert   = 1065 // too late for revert (> 30 minutes)
	ErrCodeMerchantInactive   = 1099 // merchant inactive
)

// APIError represents an error returned by the TorobPay CPG API.
type APIError struct {
	HTTPStatus  int             `json:"-"`
	Code        int             `json:"code"`
	Message     string          `json:"message"`
	Data        json.RawMessage `json:"data,omitempty"`
	UserMessage string          `json:"user_message,omitempty"`
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("torobpay: http %d (code %d): %s", e.HTTPStatus, e.Code, e.Message)
	}
	if e.UserMessage != "" {
		return fmt.Sprintf("torobpay: http %d (code %d): %s", e.HTTPStatus, e.Code, e.UserMessage)
	}
	return fmt.Sprintf("torobpay: http %d (code %d)", e.HTTPStatus, e.Code)
}
