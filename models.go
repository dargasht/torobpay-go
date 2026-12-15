package torobpay

// PaymentMethodType identifies the TorobPay payment method.
type PaymentMethodType string

const (
	// PaymentMethodOnlineCredit is the standard online credit installment payment method.
	PaymentMethodOnlineCredit PaymentMethodType = "ONLINE_CREDIT"
)

// PaymentStatus represents the high-level status returned by the status endpoint.
type PaymentStatus string

const (
	StatusPending PaymentStatus = "PENDING" // Maps to NEW, IPG, W_FOR_VERIFY
	StatusVerify  PaymentStatus = "VERIFY"  // Maps to W_FOR_SETTLE
	StatusSettle  PaymentStatus = "SETTLE"  // Maps to ONGOING, PAID, UPDATED
	StatusRevert  PaymentStatus = "REVERT"  // Maps to FAILED, CANCELED
)

// CallbackState represents the state posted by TorobPay to the merchant's returnURL.
type CallbackState string

const (
	CallbackStateOK     CallbackState = "OK"
	CallbackStateFailed CallbackState = "FAILED"
)

// Documented eligibility amount bounds in Rials.
const (
	MinEligibleAmount int64 = 200_000
	MaxEligibleAmount int64 = 1_000_000_000
)

// apiEnvelope is the standard TorobPay API response wrapper.
type apiEnvelope[T any] struct {
	Successful bool      `json:"successful"`
	Response   T         `json:"response"`
	Error      *APIError `json:"error,omitempty"`
}

// JWTRequest is the request payload for POST /api/online/v1/oauth/token.
type JWTRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// JWTResponse is the response from POST /api/online/v1/oauth/token.
type JWTResponse struct {
	AccessToken string    `json:"access_token"`
	Successful  bool      `json:"successful,omitempty"`
	Error       *APIError `json:"error,omitempty"`
}

// EligibilityResponse is the response payload from GET /api/online/offer/v1/eligible.
type EligibilityResponse struct {
	Eligible     bool   `json:"eligible"`
	TitleMessage string `json:"title_message"`
	Description  string `json:"description"`
}

// CartItem represents a single item inside a Cart.
type CartItem struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Count          int    `json:"count"`
	Amount         int64  `json:"amount"`
	Category       string `json:"category"`
	CommissionType *int   `json:"commissionType,omitempty"`
}

// Cart represents a shopping cart in PaymentTokenRequest or UpdateOrderRequest.
// Note: TorobPay currently accepts a single cart inside CartList.
type Cart struct {
	CartID             string     `json:"cartId"`
	TotalAmount        int64      `json:"totalAmount"`
	TaxAmount          int64      `json:"taxAmount,omitempty"`
	ShippingAmount     int64      `json:"shippingAmount,omitempty"`
	IsTaxIncluded      bool       `json:"isTaxIncluded,omitempty"`
	IsShipmentIncluded bool       `json:"isShipmentIncluded,omitempty"`
	CartItems          []CartItem `json:"cartItems"`
}

// PaymentTokenRequest is the request payload for POST /api/online/payment/v1/token.
// All monetary amounts are in Rials.
type PaymentTokenRequest struct {
	Amount                  int64             `json:"amount"`
	DiscountAmount          int64             `json:"discountAmount,omitempty"`
	ExternalSourceAmount    int64             `json:"externalSourceAmount,omitempty"`
	Mobile                  string            `json:"mobile,omitempty"`
	PaymentMethodTypeDto    PaymentMethodType `json:"paymentMethodTypeDto"`
	ReturnURL               string            `json:"returnURL"`
	TransactionID           string            `json:"transactionId"`
	CartList                []Cart            `json:"cartList"`
	Address                 string            `json:"address"`
	PostalCode              string            `json:"postalCode"`
	CustomerFullName        string            `json:"customer_full_name"`
	City                    string            `json:"city"`
	Province                string            `json:"province"`
	RegistrationPhoneNumber string            `json:"registration_phone_number"`
}

// PaymentTokenResponse is the response payload from POST /api/online/payment/v1/token.
type PaymentTokenResponse struct {
	PaymentToken   string `json:"paymentToken"`
	PaymentPageURL string `json:"paymentPageUrl"`
}

// paymentTokenBody is used by verify, settle, revert, and cancel endpoints.
type paymentTokenBody struct {
	PaymentToken string `json:"paymentToken"`
}

// TransactionResponse is returned by verify, settle, revert, cancel, and update endpoints.
type TransactionResponse struct {
	TransactionID string `json:"transactionId"`
}

// StatusResponse is returned by GET /api/online/payment/v1/status.
type StatusResponse struct {
	Status        PaymentStatus `json:"status"`
	Amount        int64         `json:"amount"`
	TransactionID string        `json:"transactionId"`
}

// UpdateOrderRequest is the request payload for POST /api/online/payment/v1/update.
// The new Amount must be strictly less than the previous order amount,
// and orders with discount codes cannot be updated.
type UpdateOrderRequest struct {
	PaymentToken            string            `json:"paymentToken"`
	Amount                  int64             `json:"amount"`
	DiscountAmount          int64             `json:"discountAmount,omitempty"`
	ExternalSourceAmount    int64             `json:"externalSourceAmount,omitempty"`
	PaymentMethodTypeDto    PaymentMethodType `json:"paymentMethodTypeDto"`
	CartList                []Cart            `json:"cartList"`
	Address                 string            `json:"address,omitempty"`
	PostalCode              string            `json:"postalCode,omitempty"`
	CustomerFullName        string            `json:"customer_full_name,omitempty"`
	City                    string            `json:"city,omitempty"`
	Province                string            `json:"province,omitempty"`
	RegistrationPhoneNumber string            `json:"registration_phone_number,omitempty"`
}

// CallbackPayload represents the form-urlencoded POST sent by TorobPay to the merchant's returnURL.
type CallbackPayload struct {
	TransactionID string
	State         CallbackState
	Amount        int64
}

// IsOK reports whether the payment callback indicates a successful payment.
func (c *CallbackPayload) IsOK() bool {
	return c != nil && c.State == CallbackStateOK
}
