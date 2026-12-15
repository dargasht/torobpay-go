# torobpay-go — Go SDK for TorobPay Credit Payment Gateway (CPG)

[![Go Reference](https://pkg.go.dev/badge/github.com/dargasht/torobpay-go.svg)](https://pkg.go.dev/github.com/dargasht/torobpay-go)

[مستندات فارسی (README.fa.md)](./README.fa.md)

Zero-dependency, thread-safe Go (Golang) client library for the **TorobPay Credit Payment Gateway (CPG) API** (`https://cpg.torobpay.com`) — Iran's installment / BNPL payment gateway (**درگاه خرید اعتباری و پرداخت اقساطی ترب‌پی**).

Implements every endpoint from the official [TorobPay CPG documentation](https://storage.torobpay.com/backend/cpg_documents/TorobPayCPG.pdf) (v1.3.31) with automatic OAuth JWT caching, 401 refresh-and-retry, typed API errors, and a `returnURL` callback parser.

## Features

- **Complete TorobPay CPG v1 coverage:**
  - `GetJWT` — `POST /api/online/v1/oauth/token`
  - `CheckEligibility` — `GET /api/online/offer/v1/eligible`
  - `GetPaymentToken` — `POST /api/online/payment/v1/token`
  - `Verify` — `POST /api/online/payment/v1/verify`
  - `Settle` — `POST /api/online/payment/v1/settle`
  - `Revert` — `POST /api/online/payment/v1/revert`
  - `Status` — `GET /api/online/payment/v1/status`
  - `Cancel` — `POST /api/online/payment/v1/cancel`
  - `Update` — `POST /api/online/payment/v1/update`
- **Automatic JWT Token Management:** Thread-safe token caching (55-minute default TTL for 1-hour TorobPay tokens), double-checked locking to prevent thundering-herd OAuth requests under concurrency, and automatic single retry on HTTP `401`.
- **Callback Helper:** `ParseCallback(r *http.Request)` parses TorobPay's `application/x-www-form-urlencoded` POST redirect (`transactionId`, `state`, `amount`).
- **Typed Error Handling:** `*torobpay.APIError` with HTTP status, TorobPay logical error code constants (`1000`–`1099`), technical `Message`, and `UserMessage`.
- **Zero External Dependencies:** Pure Go standard library.

## Installation

```bash
go get github.com/dargasht/torobpay-go
```

## Payment Lifecycle Overview

All monetary amounts in TorobPay CPG are in **Iranian Rials**.

1. **Check Eligibility (`CheckEligibility`):** Before showing TorobPay on your checkout page, check whether the order amount (200,000 – 1,000,000,000 Rials) and merchant are eligible.
2. **Create Payment Token (`GetPaymentToken`):** Creates an order (`NEW`) and returns `PaymentToken` + `PaymentPageURL`. Redirect the customer to `PaymentPageURL` (expires after 15 minutes if unopened).
3. **Handle Callback (`ParseCallback`):** TorobPay redirects the user via `POST <returnURL>` (`application/x-www-form-urlencoded`) with `transactionId`, `state` (`OK` or `FAILED`), and `amount`.
4. **Verify or Revert (`Verify` / `Revert`):** Call `Verify` immediately on `OK` (within 10 minutes; moves `W_FOR_VERIFY` → `W_FOR_SETTLE`), or call `Revert` (within 30 minutes) to refund immediately.
5. **Settle (`Settle`):** Finalizes the verified order (`W_FOR_SETTLE` → `ONGOING`).
6. **Post-Payment Operations:** Use `Status` to poll order state, `Cancel` to cancel/refund (`W_FOR_VERIFY`, `W_FOR_SETTLE`, or `ONGOING`), or `Update` to reduce an `ONGOING` order's amount (non-discounted orders only).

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
						ID:             "sku-1",
						Name:           "Wireless Headphones",
						Count:          1,
						Amount:         1_200_000,
						Category:       "Electronics",
						CommissionType: torobpay.IntPtr(0),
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

## Status Mapping

| `StatusResponse.Status` | Underlying Order States |
|---|---|
| `torobpay.StatusPending` (`PENDING`) | `NEW`, `IPG`, `W_FOR_VERIFY` |
| `torobpay.StatusVerify` (`VERIFY`) | `W_FOR_SETTLE` |
| `torobpay.StatusSettle` (`SETTLE`) | `ONGOING`, `PAID`, `UPDATED` |
| `torobpay.StatusRevert` (`REVERT`) | `FAILED`, `CANCELED` |

## Configuration Options

- `WithBaseURL(url)` — Override API base URL (default `https://cpg.torobpay.com`)
- `WithHTTPClient(client)` — Provide a custom `*http.Client`
- `WithTimeout(d)` — Default HTTP client timeout (default `30s`)
- `WithTokenTTL(d)` — Cached JWT TTL before refresh (default `55m`)
- `WithReturnURL(url)` — Default `returnURL` when omitted on `PaymentTokenRequest`
- Per-endpoint URL overrides: `WithJWTURL`, `WithEligibleURL`, `WithPaymentTokenURL`, `WithVerifyURL`, `WithSettleURL`, `WithRevertURL`, `WithStatusURL`, `WithCancelURL`, `WithUpdateURL`

## Error Codes

Inspect API errors with `errors.As(err, &apiErr)`:

| Constant | Code | Meaning |
|---|---|---|
| `ErrCodeAuthOrMissingParam` | `1000` | Invalid Basic/Bearer auth or missing query param |
| `ErrCodeInvalidInput` | `1003` | Invalid request input |
| `ErrCodeInvalidToken` | `1005` | Invalid `paymentToken` |
| `ErrCodeOrderNotFound` | `1007` | Order not found |
| `ErrCodeInvalidFormat` | `1011` | Invalid header format / amount out of bounds / cannot create order |
| `ErrCodeOrderHasDiscount` | `1016` | Orders with discount codes cannot be updated |
| `ErrCodeMerchantNotFound` | `1017` | No merchant matching `client_id` / `client_secret` |
| `ErrCodeMissingCredentials` | `1023` | Missing `username` or `password` |
| `ErrCodeTokenOrderMismatch` | `1048` | Token does not belong to this merchant |
| `ErrCodeInvalidOrderState` | `1053` | Order state does not permit this operation |
| `ErrCodeTooLateForRevert` | `1065` | Over 30 minutes elapsed (use `Cancel` instead) |
| `ErrCodeMerchantInactive` | `1099` | Merchant is inactive or deleted |
