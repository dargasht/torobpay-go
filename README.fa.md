<div dir="rtl">

# torobpay-go — پکیج و کتابخانه Go برای درگاه پرداخت اقساطی و خرید اعتباری ترب‌پی (TorobPay CPG)

[![Go Reference](https://pkg.go.dev/badge/github.com/dargasht/torobpay-go.svg)](https://pkg.go.dev/github.com/dargasht/torobpay-go)

[English Documentation (README.md)](./README.md)

کتابخانه کامل، بدون وابستگی خارجی (Zero-Dependency) و ایمن در برابر همزمانی (Thread-Safe) برای اتصال به **درگاه خرید اعتباری و پرداخت اقساطی ترب‌پی (TorobPay CPG API)** به زبان **Go (گولنگ)**.

این پکیج تمامی متدها و اندپوینت‌های نسخه ۱ مستندات رسمی درگاه اعتباری ترب‌پی (`cpg.torobpay.com`) را به‌طور کامل پیاده‌سازی می‌کند و مدیریت خودکار توکن JWT، کشینگ و تمدید خودکار در خطای `401` را به‌صورت داخلی انجام می‌دهد.

---

## ویژگی‌های کلیدی

- **پشتیبانی کامل از تمام اندپوینت‌های درگاه ترب‌پی (TorobPay CPG v1):**
  - دریافت توکن احراز هویت JWT (`GetJWT` — `POST /api/online/v1/oauth/token`)
  - بررسی صلاحیت مرچنت برای نمایش درگاه اقساطی (`CheckEligibility` — `GET /api/online/offer/v1/eligible`)
  - ایجاد سفارش و دریافت توکن پرداخت و لینک انتقال کاربر (`GetPaymentToken` — `POST /api/online/payment/v1/token`)
  - تأیید پرداخت (`Verify` — `POST /api/online/payment/v1/verify`)
  - تسویه و نهایی‌سازی سفارش (`Settle` — `POST /api/online/payment/v1/settle`)
  - بازگشت وجه فوری پیش از تأیید (`Revert` — `POST /api/online/payment/v1/revert`)
  - استعلام وضعیت سفارش (`Status` — `GET /api/online/payment/v1/status`)
  - لغو سفارش و بازپرداخت (شاپرک یا پایا) (`Cancel` — `POST /api/online/payment/v1/cancel`)
  - به‌روزرسانی مبلغ و سبد خرید سفارش فعال (`Update` — `POST /api/online/payment/v1/update`)
- **مدیریت خودکار توکن JWT:** توکن دریافتی تا ۵۵ دقیقه به‌صورت ایمن در حافظه کش می‌شود (اعتبار توکن ترب‌پی ۱ ساعت است)، با قفل دومرحله‌ای از درخواست‌های تکراری همزمان جلوگیری می‌کند و در صورت دریافت خطای HTTP `401` یک‌بار به‌طور خودکار توکن را تمدید و درخواست را مجدداً ارسال می‌کند.
- **پارسر آماده برای Callback بازگشت از درگاه:** تابع `ParseCallback(r *http.Request)` برای خواندن فرم `application/x-www-form-urlencoded` ارسالی به `returnURL`.
- **مدیریت خطای تایپ‌شده (`*torobpay.APIError`):** شامل کد وضعیت HTTP، کد خطای منطقی ترب‌پی، پیام فنی و `user_message` برای نمایش به کاربر.
- **بدون هیچ وابستگی خارجی (Zero Dependencies):** فقط با کتابخانه استاندارد Go.

---

## نصب

</div>

```bash
go get github.com/dargasht/torobpay-go
```

<div dir="rtl">

---

## چرخه کامل پرداخت اقساطی در درگاه ترب‌پی

۱. **بررسی صلاحیت (`CheckEligibility`):** پیش از نمایش گزینه «پرداخت اقساطی با ترب‌پی» در صفحه Checkout، باید با مبلغ سبد خرید (به **ریال**) بررسی کنید که آیا مرچنت و مبلغ مجاز هستند یا خیر (حداقل ۲۰۰٬۰۰۰ ریال و حداکثر ۱ میلیارد ریال).
۲. **صدور توکن پرداخت (`GetPaymentToken`):** هنگام کلیک کاربر روی دکمه پرداخت، سفارش در ترب‌پی ثبت می‌شود و `paymentToken` و `paymentPageUrl` دریافت می‌گردد. کاربر را به `paymentPageUrl` هدایت (Redirect) کنید. (اگر کاربر تا ۱۵ دقیقه وارد درگاه نشود، سفارش خودکار `FAILED` می‌شود.)
۳. **بازگشت به سایت فروشگاه (`ParseCallback`):** پس از پرداخت، ترب‌پی کاربر را با درخواست `POST` و بدنه `application/x-www-form-urlencoded` شامل `transactionId`، `state` (`OK` یا `FAILED`) و `amount` به `returnURL` هدایت می‌کند.
۴. **تأیید یا بازگشت وجه (`Verify` / `Revert`):** بلافاصله پس از دریافت `state=OK`، متد `Verify` را فراخوانی کنید (مهلت حداکثر ۱۰ دقیقه). در صورت بروز مشکل در سایت فروشگاه، متد `Revert` را فراخوانی کنید تا وجه کاربر فوری بازگردد.
۵. **نهایی‌سازی (`Settle`):** پس از `Verify` و اطمینان از آماده بودن کالا/خدمت، متد `Settle` را فراخوانی کنید تا سفارش وارد وضعیت `ONGOING` شود.

---

## نمونه کد شروع سریع (Quick Start)

</div>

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

	// ساخت کلاینت ترب‌پی (مدیریت توکن JWT به‌صورت خودکار انجام می‌شود)
	client := torobpay.New(
		"YOUR_USERNAME",
		"YOUR_PASSWORD",
		"YOUR_CLIENT_ID",
		"YOUR_CLIENT_SECRET",
		"https://shop.example.com/payment/torobpay/callback",
		torobpay.WithTimeout(15*time.Second),
	)

	// ۱. بررسی صلاحیت پیش از نمایش درگاه در صفحه پرداخت (مبلغ به ریال)
	elig, err := client.CheckEligibility(ctx, 3_000_000)
	if err != nil {
		log.Fatal(err)
	}
	if !elig.Eligible {
		fmt.Println("درگاه ترب‌پی برای این مبلغ فعال نیست")
		return
	}
	fmt.Println("عنوان نمایشی:", elig.TitleMessage, "-", elig.Description)

	// ۲. دریافت توکن پرداخت و لینک انتقال به صفحه ترب‌پی
	payRes, err := client.GetPaymentToken(ctx, torobpay.PaymentTokenRequest{
		Amount:        3_000_000, // مبلغ کل به ریال
		TransactionID: "order-1405-1001",
		CartList: []torobpay.Cart{
			{
				CartID:      "cart-1001",
				TotalAmount: 3_000_000,
				CartItems: []torobpay.CartItem{
					{
						ID:             "sku-101",
						Name:           "هدفون بی‌سیم",
						Count:          1,
						Amount:         3_000_000,
						Category:       "لوازم جانبی",
						CommissionType: torobpay.IntPtr(0),
					},
				},
			},
		},
		Address:                 "تهران، خیابان ولیعصر",
		PostalCode:              "1234567890",
		CustomerFullName:        "علی رضایی",
		City:                    "تهران",
		Province:                "تهران",
		RegistrationPhoneNumber: "09123456789",
	})
	if err != nil {
		var apiErr *torobpay.APIError
		if errors.As(err, &apiErr) {
			log.Fatalf("خطای ترب‌پی (HTTP %d, کد %d): %s", apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
		}
		log.Fatal(err)
	}

	// ذخیره payRes.PaymentToken در دیتابیس کنار order-1405-1001
	// و هدایت کاربر به payRes.PaymentPageURL
	fmt.Println("لینک درگاه:", payRes.PaymentPageURL)
}

// ۳. هندلر بازگشت کاربر از درگاه (returnURL)
func callbackHandler(client *torobpay.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cb, err := torobpay.ParseCallback(r)
		if err != nil {
			http.Error(w, "پارامترهای بازگشتی نامعتبر است", http.StatusBadRequest)
			return
		}

		if !cb.IsOK() {
			http.Error(w, "پرداخت ناموفق بود", http.StatusOK)
			return
		}

		// paymentToken را با استفاده از cb.TransactionID از دیتابیس خود بخوانید
		paymentToken := lookupPaymentTokenByTxID(cb.TransactionID)

		// ۴. تأیید پرداخت (Verify)
		if _, err := client.Verify(r.Context(), paymentToken); err != nil {
			// در صورت خطا، در صورت نیاز Revert صدا زده شود
			http.Error(w, "خطا در تأیید پرداخت", http.StatusInternalServerError)
			return
		}

		// ۵. تسویه نهایی (Settle)
		if _, err := client.Settle(r.Context(), paymentToken); err != nil {
			http.Error(w, "خطا در نهایی‌سازی سفارش", http.StatusInternalServerError)
			return
		}

		fmt.Fprintln(w, "پرداخت با موفقیت انجام شد")
	}
}

func lookupPaymentTokenByTxID(txID string) string { return "" }
```

<div dir="rtl">

---

## راهنمای تمامی متدها

### ۱. استعلام وضعیت سفارش (`Status`)

</div>

```go
status, err := client.Status(ctx, paymentToken)
if err != nil {
	log.Fatal(err)
}
fmt.Printf("وضعیت: %s | مبلغ: %d | شناسه تراکنش: %s\n", status.Status, status.Amount, status.TransactionID)
```

<div dir="rtl">

**نگاشت وضعیت‌های بازگشتی `Status`:**

| خروجی API (`PaymentStatus`) | وضعیت‌های داخلی سفارش در ترب‌پی | توضیح |
|---|---|---|
| `torobpay.StatusPending` (`PENDING`) | `NEW`, `IPG`, `W_FOR_VERIFY` | در انتظار پرداخت یا تأیید |
| `torobpay.StatusVerify` (`VERIFY`) | `W_FOR_SETTLE` | تأیید شده، در انتظار تسویه |
| `torobpay.StatusSettle` (`SETTLE`) | `ONGOING`, `PAID`, `UPDATED` | تسویه شده / سفارش فعال |
| `torobpay.StatusRevert` (`REVERT`) | `FAILED`, `CANCELED` | ناموفق یا لغو شده |

### ۲. بازگشت وجه فوری (`Revert`) و لغو سفارش (`Cancel`)

- **`Revert`**: فقط برای سفارش‌های در وضعیت `W_FOR_VERIFY` و در صورتی که کمتر از **۳۰ دقیقه** از پرداخت گذشته باشد. هزینه کاربر بلافاصله از طریق درگاه بازگردانده می‌شود.
- **`Cancel`**: برای لغو سفارش‌های در وضعیت `W_FOR_VERIFY`، `W_FOR_SETTLE` یا `ONGOING` (حتی پس از گذشت ۳۰ دقیقه؛ در این حالت بازپرداخت از طریق تراکنش پایا انجام می‌شود).

</div>

```go
// بازگشت وجه فوری (کمتر از ۳۰ دقیقه و پیش از Verify)
_, err := client.Revert(ctx, paymentToken)

// لغو سفارش و بازپرداخت (شاپرک زیر ۳۰ دقیقه، پایا بالای ۳۰ دقیقه)
_, err = client.Cancel(ctx, paymentToken)
```

<div dir="rtl">

### ۳. به‌روزرسانی سفارش فعال (`Update`)

فقط برای سفارش‌های در وضعیت `ONGOING` که **کد تخفیف ندارند** قابل استفاده است. مبلغ جدید **حتماً باید کمتر از مبلغ قبلی** باشد (برای حذف بخشی از سبد خرید و بازگشت مابه‌التفاوت به کاربر).

</div>

```go
res, err := client.Update(ctx, torobpay.UpdateOrderRequest{
	PaymentToken: paymentToken,
	Amount:       2_000_000, // باید کمتر از مبلغ قبلی باشد
	CartList: []torobpay.Cart{
		{
			CartID:      "cart-1001",
			TotalAmount: 2_000_000,
			CartItems: []torobpay.CartItem{
				{
					ID:       "sku-101",
					Name:     "هدفون بی‌سیم",
					Count:    1,
					Amount:   2_000_000,
					Category: "لوازم جانبی",
				},
			},
		},
	},
})
```

<div dir="rtl">

---

## تنظیمات پیشرفته کلاینت (`ConfigOption`)

| گزینه | توضیح |
|---|---|
| `WithBaseURL(url)` | تغییر آدرس پایه API (پیش‌فرض: `https://cpg.torobpay.com`) — مناسب برای محیط تست/سندباکس |
| `WithHTTPClient(client)` | استفاده از `*http.Client` سفارشی (پروکسی، TLS، ریترای و...) |
| `WithTimeout(duration)` | تنظیم تایم‌اوت درخواست‌ها (پیش‌فرض: `30s`) |
| `WithTokenTTL(duration)` | مدت زمان کش توکن JWT در حافظه (پیش‌فرض: `55m`) |
| `WithReturnURL(url)` | آدرس بازگشت پیش‌فرض زمانی که `PaymentTokenRequest.ReturnURL` خالی باشد |
| `WithJWTURL` / `WithEligibleURL` / `WithPaymentTokenURL` / `WithVerifyURL` / `WithSettleURL` / `WithRevertURL` / `WithStatusURL` / `WithCancelURL` / `WithUpdateURL` | بازنویسی مستقیم URL هر اندپوینت به‌صورت مجزا |

---

## کدهای خطای ترب‌پی (`*torobpay.APIError`)

تمامی خطاهای API در قالب `*torobpay.APIError` برگردانده می‌شوند و با `errors.As` قابل بررسی هستند:

| ثابت Go | کد خطا | توضیح |
|---|---|---|
| `ErrCodeAuthOrMissingParam` | `1000` | هدر Basic/Bearer نامعتبر یا نبود پارامتر الزامی |
| `ErrCodeInvalidInput` | `1003` | داده‌های ورودی نامعتبر هستند |
| `ErrCodeInvalidToken` | `1005` | توکن پرداخت نامعتبر است |
| `ErrCodeOrderNotFound` | `1007` | سفارشی با این توکن یافت نشد |
| `ErrCodeInvalidFormat` | `1011` | فرمت هدر نامعتبر، مبلغ خارج از بازه مجاز، یا خطا در ثبت سفارش |
| `ErrCodeOrderHasDiscount` | `1016` | سفارش‌های دارای کد تخفیف قابل ویرایش (`Update`) نیستند |
| `ErrCodeMerchantNotFound` | `1017` | مرچنتی با این `client_id` و `client_secret` یافت نشد |
| `ErrCodeMissingCredentials` | `1023` | فیلدهای `username` یا `password` ارسال نشده‌اند |
| `ErrCodeTokenOrderMismatch` | `1048` | توکن متعلق به مرچنت دیگری است |
| `ErrCodeInvalidOrderState` | `1053` | وضعیت فعلی سفارش اجازه انجام این عملیات را نمی‌دهد |
| `ErrCodeTooLateForRevert` | `1065` | بیش از ۳۰ دقیقه از زمان پرداخت گذشته است (از `Cancel` استفاده کنید) |
| `ErrCodeMerchantInactive` | `1099` | مرچنت غیرفعال یا حذف شده است |

---

## پرسش‌های متداول (FAQ)

- **واحد مبلغ در تمام متدها چیست؟**
  تمامی مبالغ (`amount`, `totalAmount`, `taxAmount`, `shippingAmount`, `discountAmount`) بر حسب **ریال** هستند.
- **آیا نیاز است هر بار `GetJWT` را دستی صدا بزنم؟**
  خیر. کلاینت به‌صورت خودکار توکن JWT را دریافت و تا ۵۵ دقیقه کش می‌کند و در صورت منقضی شدن یا دریافت خطای `401`، خودش توکن جدید می‌گیرد و درخواست را تکرار می‌کند. در صورت نیاز می‌توانید `client.GetJWT(ctx)` را مستقیماً هم فراخوانی کنید.
- **آیا کلاینت برای استفاده در سرورهای وب با ترافیک بالا (Goroutineهای همزمان) ایمن است؟**
  بله. یک نمونه واحد از `*torobpay.Client` را می‌توانید بین تمام HTTP handlerها به اشتراک بگذارید.

</div>
