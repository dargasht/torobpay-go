# torobpay-go

Zero-dependency Go SDK for the [TorobPay Credit Payment Gateway (CPG)](https://storage.torobpay.com/backend/cpg_documents/TorobPayCPG.pdf) API.

## Features

- All TorobPay CPG v1 endpoints:
  - `GetJWT` — `POST /api/online/v1/oauth/token`
  - `CheckEligibility` — `GET /api/online/offer/v1/eligible`
  - `GetPaymentToken` — `POST /api/online/payment/v1/token`
  - `Verify` — `POST /api/online/payment/v1/verify`
  - `Settle` — `POST /api/online/payment/v1/settle`
  - `Revert` — `POST /api/online/payment/v1/revert`
  - `Status` — `GET /api/online/payment/v1/status`
  - `Cancel` — `POST /api/online/payment/v1/cancel`
  - `Update` — `POST /api/online/payment/v1/update`
- Thread-safe automatic JWT caching (55m TTL) with automatic refresh & single retry on HTTP 401
- `ParseCallback(r *http.Request)` helper for `returnURL` form callbacks
- Typed `*torobpay.APIError` with documented error codes

## Installation

```bash
go get github.com/dargasht/torobpay-go
```

## Quick Start

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	torobpay "github.com/dargasht/torobpay-go"
)

func main() {
	ctx := context.Background()

	client := torobpay.New(
		"username",
		"password",
		"client_id",
		"client_secret",
		"https://merchant.example.com/torobpay/callback",
		torobpay.WithTimeout(15*time.Second),
	)

	// 1. Check eligibility (amount in Rials)
	elig, err := client.CheckEligibility(ctx, 1_200_000)
	if err != nil {
		log.Fatal(err)
	}
	if !elig.Eligible {
		log.Println("TorobPay not eligible for this amount")
		return
	}

	// 2. Create payment token and redirect user to payRes.PaymentPageURL
	payRes, err := client.GetPaymentToken(ctx, torobpay.PaymentTokenRequest{
		Amount:        1_200_000,
		TransactionID: "order-1001",
		CartList: []torobpay.Cart{
			{
				CartID:      "cart-1001",
				TotalAmount: 1_200_000,
				CartItems: []torobpay.CartItem{
					{
						ID:       "sku-1",
						Name:     "Wireless Headphones",
						Count:    1,
						Amount:   1_200_000,
						Category: "Electronics",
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
		var apiErr *torobpay.APIError
		if errors.As(err, &apiErr) {
			log.Fatalf("API error %d (http %d): %s", apiErr.Code, apiErr.HTTPStatus, apiErr.Message)
		}
		log.Fatal(err)
	}

	fmt.Println("Redirect user to:", payRes.PaymentPageURL)

	// 3. After callback, verify then settle
	if _, err := client.Verify(ctx, payRes.PaymentToken); err != nil {
		log.Fatal(err)
	}
	if _, err := client.Settle(ctx, payRes.PaymentToken); err != nil {
		log.Fatal(err)
	}
}

// Handling the returnURL callback:
func callbackHandler(w http.ResponseWriter, r *http.Request) {
	cb, err := torobpay.ParseCallback(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if cb.IsOK() {
		// Look up paymentToken by cb.TransactionID, then call client.Verify + client.Settle
	}
}
```
