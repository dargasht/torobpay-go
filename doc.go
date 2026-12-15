// Package torobpay provides a zero-dependency, thread-safe Go SDK for the
// TorobPay Credit Payment Gateway (CPG) API (درگاه خرید اعتباری و پرداخت اقساطی ترب‌پی).
//
// It implements all TorobPay CPG v1 endpoints:
//   - GetJWT (POST /api/online/v1/oauth/token)
//   - CheckEligibility (GET /api/online/offer/v1/eligible)
//   - GetPaymentToken (POST /api/online/payment/v1/token)
//   - Verify (POST /api/online/payment/v1/verify)
//   - Settle (POST /api/online/payment/v1/settle)
//   - Revert (POST /api/online/payment/v1/revert)
//   - Status (GET /api/online/payment/v1/status)
//   - Cancel (POST /api/online/payment/v1/cancel)
//   - Update (POST /api/online/payment/v1/update)
//
// The Client automatically acquires, caches, and refreshes OAuth JWT tokens
// (with singleflight locking and automatic single retry on HTTP 401), and
// provides ParseCallback for handling form-urlencoded POST redirects sent to
// the merchant's returnURL.
//
// All monetary amounts are denominated in Iranian Rials (ریال).
package torobpay
