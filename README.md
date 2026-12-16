<p align="center">
  <a href="https://lunixi.com"><picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/lunixi-logo-dark.svg">
    <img src=".github/assets/lunixi-logo.svg" alt="Lunixi" height="64">
  </picture></a>
</p>

# Lunixi Go SDK

**Version 1.0.0 uses canonical minor-unit strings for money.** This is a breaking change from 0.x; update request and response handling together. See [migration](MIGRATION-1.0.md).

Version 1.0.0 includes a concrete merchant-site presentation example. **Embedded checkout is the default**: load only the official Lunixi bundle and mount the existing form; methods and multi-card choices stay in the Lunixi panel. Optional hosted mode uses the backend `paymentPageUrl` after exact HTTPS `pay.lunixi.com/payment/` validation. Its token may differ from the embedded token. Missing URLs keep embedded available and hosted on hold/reconciliation with the original attempt/key. Never derive a URL from the browser token. Authorize the customer/order and native browser CSRF before rendering, send `Cache-Control: private, no-store`, preserve the merchant CSP nonce and keep tokens/HTML/redirect URLs out of logs. Generic response data preserves `paymentPageUrl` (every product now has a typed client).

[![CI](https://github.com/Lunixi-Payment/lunixi-go/actions/workflows/ci.yml/badge.svg)](https://github.com/Lunixi-Payment/lunixi-go/actions/workflows/ci.yml)
[![Go reference](https://pkg.go.dev/badge/github.com/Lunixi-Payment/lunixi-go/v2.svg)](https://pkg.go.dev/github.com/Lunixi-Payment/lunixi-go/v2)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**[Documentation](https://docs.lunixi.com/sdks/go) · [Türkçe](docs/README.tr.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)**

Server-side Go client for Lunixi payments. Works with `net/http`, Gin, Echo, Fiber and other Go frameworks without a framework dependency. The SDK uses the Go standard library only. Go 1.26 or newer is required.

## Installation

Install the published immutable [v2.0.0 module](https://github.com/Lunixi-Payment/lunixi-go/tree/v2.0.0):

```sh
go get github.com/Lunixi-Payment/lunixi-go/v2@v2.0.0
```

Keep `go.sum` and verify the module through the Go proxy and checksum database. Version 2 requires the order details on payment endpoints; its import path ends in `/v2`. The 0.x versions use the previous money contract.

## Create one client per merchant

```go
import (
    "os"
    "time"
    lunixi "github.com/Lunixi-Payment/lunixi-go/v2"
)

client, err := lunixi.New(lunixi.Config{
    BaseURL:    "https://api-gateway.lunixi.com",
    KeyID:      os.Getenv("LUNIXI_KEY_ID"),
    PrivateKey: os.Getenv("LUNIXI_PRIVATE_KEY_PEM"),
    Timeout:    30 * time.Second,
    MaxRetries: 2,
})
if err != nil { return err }
```

Register the public key in your Lunixi dashboard. Keep its Ed25519 private key on your server or secret manager. PKCS8 PEM, base64 PKCS8 DER, base64 32-byte seed and a validated base64 64-byte Ed25519 private key are accepted. The merchant key selects TEST/LIVE; there is no client-side environment switch. Never put a LIVE key in a sample application.

The client is safe to share between goroutines. Token acquisition is lazy, cached with an expiry margin and coalesced during concurrent refresh. Merchant requests are signed, including GET requests. The subscription, KYC, identity and marketplace dealer routes are sent with the access token only, as the gateway authenticates them; the marketplace split charges stay signed. Canonicalization matches the gateway's JSON.stringify numeric-key order, compact UTF-8 and number format; unsafe JSON integers and duplicate keys are rejected.

| Setting | Default | Bounds / behavior |
|---|---|---|
| `Timeout` | 30 seconds | Up to 2 minutes per HTTP request; pass an overall context deadline |
| `MaxRetries` | 0 | 0–5; GET or a supplied stable idempotency key only |
| `MaxResponseBytes` | 8 MiB | Up to 32 MiB; request JSON is limited to 8 MiB |
| `HTTPClient` | Standard client | Copied; redirects always disabled; never use insecure TLS in production |
| `AllowInsecureLocalhost` | false | HTTP allowed only for explicit localhost / literal loopback testing |

`BaseURL` must be a trusted HTTPS origin, without credentials, path or query. Merchant API paths cannot change origin, traverse directories or call the token endpoint through `Do`.

## Start checkout

Load the basket and order from your server-side records. Persist the attempt key before calling, then reuse that key and body after a timeout.

```go
ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
defer cancel()

response, err := client.Payments.CreateIntent(ctx, lunixi.IntentRequest{
    Amount:      "10050", // 100.50 TRY, canonical minor-unit strings
    Currency:    "TRY",
    OrderID:     "ORD-1001",
    CallbackURL: "https://merchant.example/payment/return",
    // Buyer, billing address and basket are required; a PHYSICAL item also needs
    // the shipping address. Take them from your order, never a placeholder.
    // The buyer IP is optional on an intent: the Lunixi form takes it from the browser.
    Buyer: &lunixi.Buyer{
        Name: "Ada", Surname: "Yilmaz", IdentityNumber: "11111111111",
        Email: "ada@example.com", GSMNumber: "+905000000000",
        City: "Istanbul", Country: "Turkey", ZipCode: "34732",
    },
    BillingAddress: &lunixi.Address{
        ContactName: "Ada Yilmaz", Address: "Example Street 1",
        City: "Istanbul", Country: "Turkey", ZipCode: "34662",
    },
    BasketItems: []lunixi.BasketItem{
        {ID: "line-1", Name: "Consulting service", Category1: "Services", ItemType: "VIRTUAL", Price: "10050"},
    },
}, persistedAttemptKey)
if err != nil { return err }

var checkout struct { Token string `json:"token"` }
if err := response.DecodeData(&checkout); err != nil { return err }
if checkout.Token == "" { return errors.New("missing checkout token") }
// Send Token only to this order's authenticated customer, with
// Cache-Control: no-store. Initialize the existing Lunixi checkout form.
```

Amounts are `string` minor units, positive and no greater than `9223372036854775807`. Basket `Price` is the line total; line totals must equal `Amount`. Do not send the removed root fields `price`, `paidPrice`, `autoCapture`. Installment selection and fees belong to the Lunixi form; `EnabledInstallments` can only narrow the counts the form offers for this payment (for example `[]int{1, 2, 3}` for at most 3, `[]int{1}` for a single payment only). The form shows only the counts your panel settings, the card and the platform maximum also allow; nil means no restriction. Counts are 1–36, distinct and include 1, otherwise `CreateIntent` returns `ErrConfiguration` before any request; the list is sent in ascending order. Documented insurance basket details can be supplied on `IntentRequest`; optional method restrictions can narrow the methods already enabled in the Lunixi panel. `BasketItem.ProductCategory` (`productCategory`) is the optional Lunixi product category, used by payment methods with legal installment limits (e.g. shopping loan) and other platform features; use a `ProductCategory*` constant (`ProductCategories()` lists the codes known to this version). Empty omits the field and keeps today's behaviour; an unknown code is rejected by the API with HTTP 400. The dictionary only grows, so the field stays a plain string.

Every payment body carries the order details: `Buyer` (`Name`, `Surname`, `IdentityNumber` — Turkish ID or passport number, `Email` — ASCII, `GSMNumber`, `City`, `Country`, `ZipCode`, `IP` — the buyer's browser IP), `BillingAddress` (`ContactName`, `Address`, `City`, `Country`, `ZipCode`) and at least one `BasketItems` entry (`ID`, `Name`, `Category1`, `ItemType`, `Price`; the prices add up to the amount); a `PHYSICAL` item also needs `ShippingAddress`. On `CreateIntent` and the marketplace intents `IP` may be left out: the Lunixi form takes it from the buyer's browser. `CreateIntent`, `CreateMarketplaceIntent`, `Marketplace.CreateCheckoutIntent`, `DirectMethodPayment`, `Split`, the marketplace card charges, `StoreCard` (buyer and billing address only) and `Wallet.Topups.StartCard` (buyer and billing address, shipping address optional) return `ErrConfiguration` naming the missing paths before sending (`buyer.email`, `basketItems.0.category1`, `shippingAddress`); raw `Client.Do` bodies to these routes are checked the same way. `MissingOrderDetails(body, OrderDetailsOptions{})` returns the same list; the field lists are `OrderDetailsRequiredFields()`, `BuyerRequiredFields()`, `CheckoutIntentBuyerOptionalFields()`, `AddressRequiredFields()` and `BasketItemRequiredFields()`. The gateway answers a missing field with 400 `OrderFieldErrorCodeFieldRequired` (`payment.order.field_required`) and an invalid one with `OrderFieldErrorCodeFieldInvalid` (`payment.order.field_invalid`); `details.reason` is an `OrderFieldReason*` value.

The existing Lunixi form handles cards and enabled alternative methods; this SDK does not build another form or collect PAN/CVV. **A checkout token, a browser return, HTTP 200 or an authorization is not proof of capture.** Finalize only from an authenticated gateway result after checking your stored order ID, merchant, payment ID, expected amount/currency and final capture/reconciliation state. Apply corresponding refund, void and dispute transitions separately.

## Payment lifecycle

```go
payment, err := client.Payments.Get(ctx, paymentID)
partial := int64(2500)
refund, err := client.Payments.Refund(ctx, paymentID, &partial, "Customer return", persistedRefundKey)
// nil amount requests the full capture/refund; Void releases an authorization.
```

| Helper | Coverage |
|---|---|
| `Payments` | `CreateIntent`, `Get`, `List`, `Methods`, `ListPaymentMethods`, `Capture`, `Refund`, `Void` |
| `Payments` refund to wallet | `RefundToWallet` (`POST /api/v1/payments/{id}/refund-to-wallet`, `payment:refund-to-wallet`, signed, key required; only `amount`, `reason`, `programId`, `customerId`; a captured LIVE payment to the buyer's wallet, `customerId` = STRONG match else the order's phone = WEAK, no wallet user → card, marketplace / split refused), `RefundToWalletEligibility` (`…/eligibility`, read-only, no key; `customerId`, `programId` → `eligible`, `matchedBy`, `matchStrength`, `maskedTarget`, `defaultDestination` `CARD`, `reason`) |
| `Payments` methods | `DirectMethodPayment`, `ConfirmPaymentAction`, `ResendPaymentAction` |
| `Payments` promissory notes | `GetPromissoryNotes`, `CancelPromissoryNotes`, `DownloadPromissoryNoteDocument` |
| `Payments` bank transfer | `ListBankTransferExceptions`, `AcceptBankTransferException`, `MarkBankTransferExceptionRefunded` |
| `Payments` split | `Split`, `GetSplit`, `ListSplits`, `RefundSplit` |
| `Payments` cards | `BinInfo`, `InstallmentOptions`, `CardTaxonomy`, `StoreCard`, `ListStoredCards`, `GetStoredCard`, `DeactivateStoredCard` |
| `Payments` marketplace and reporting | `CreateMarketplaceIntent`, `FailoverRecoveryAnalytics`, `ProviderCredentialAnalytics` |
| `PaymentLinks` | `Create`, `List`, `Get`, `Update`, `Pause`, `Resume`, `Deactivate`, `Action`, `Send`, `QR`, `ListAttempts`, `ListPayments`, `CreateImageUpload`, `ConfirmImageUpload`, `UploadImage` |
| `Reference` | `ListProvinces`, `ListDistricts`, `ListNeighborhoods` |
| `Fraud` | `Evaluate`, `RecordEvent`, `RecordBatch`, `Decisions`, `Decision`, `LatestForPayment` |
| `Client.Do` | Signed requests to other documented `/api/v1/` merchant endpoints |
| `WebhookVerifier`, `SQLInbox` | Raw v2 verification and durable transactional deduplication |

`Split` accepts the documented gateway map (`SplitPaymentFields()`: the amounts, legs and the order details `buyer`, `billingAddress`, `shippingAddress`, `basketItems`) and locally checks safe total/leg amounts, 1–5 legs, the leg sum and the order details. A card leg (`paymentMethod` empty or `CARD`) carries no method block; a non-card leg is a `MOBILE_BILLING`, `WALLET` or `PROMISSORY_NOTE` method with exactly its own block (`SplitLegBlockFields()`), including `providerCode`, and no card fields; a promissory-note leg gives `noteCount`, not a schedule. `MEAL_CARD`, `OPEN_BANKING`, `SHOPPING_LOAN` and `BANK_TRANSFER` cannot be legs. Other method-specific fields remain governed by the API schema. `ListSplits` takes `SplitListFilters` (status and currency lists, created range, order, owner, limit 1–100, `After` cursor). A pending split may return a `Response` with HTTP 400; inspect `StatusCode` and signed gateway status. `AUTHORIZED`, `AWAITING_*`, `COMPENSATING`, partial refunds and reconciliation-required states do not imply a fulfilled order. Root SDK responses preserve the original envelope, `Data`, `PageInfo` and binary `Bytes`; `DecodeData` uses `json.Number` for interface values.

Every product has a typed client (see the sections below). `Client.Do` remains for any other documented `/api/v1/` endpoint, with the same signed transport. For example:

```go
response, err := client.Do(ctx, lunixi.Request{
    Method: "GET",
    Path: "/api/v1/payments",
    Query: url.Values{"limit": {"20"}},
})
```

Retries keep the exact body and idempotency key and use a new signature nonce. Mutation helpers require 16–128 non-space printable ASCII characters as the key (8–200 for payment links). GET and keyed calls can retry transient network failures / 429 / 500 / 502 / 503 / 504 within the configured bound, with capped exponential delay; safe operations can refresh a rejected token once. Unkeyed mutations never automatically retry. Reconcile an unknown payment outcome before creating another attempt.

`APIError` provides `StatusCode`, `Code` and `RequestID`. Error strings omit upstream messages and request/response bodies. Responses can contain customer data or tokens; do not log `Response`, headers, raw webhook bytes or credentials.

## Cards, installments and marketplace intents

```go
quote, err := client.Payments.InstallmentOptions(ctx, lunixi.InstallmentOptionsRequest{
    Amount: "120000", Currency: "TRY", BinOrPan: bin, Installment: 3,
    EnabledInstallments: []int{1, 2, 3},
})
stored, err := client.Payments.StoreCard(ctx, lunixi.StoreCardRequest{
    Card: cardFields, CardUserKey: buyerKey, CallbackURL: "https://merchant.example/cards/return",
    Buyer: &buyer, BillingAddress: &billingAddress, // required; no basket
}, persistedStoreKey)
```

`BinInfo` takes a 6 or 8 digit BIN or a card number prefix (digits only); the SDK never puts card numbers or security codes in error messages, and you must not log card fields either. `InstallmentOptions` needs `Amount` (with `Currency`) or `IntentID`; `EnabledInstallments` follows the `IntentRequest` rule and is sent in ascending order. With `Installment` greater than 1 and a BIN the answer carries the `quoteToken` for `DirectMethodPaymentRequest.WithInstallment`. `StoreCard` and `DeactivateStoredCard` require an idempotency key; `ListStoredCards(cardUserKey)` and `GetStoredCard(token)` read stored cards.

`CreateMarketplaceIntent` takes a `MarketplaceIntentRequest`: the `IntentRequest` fields plus `Sellers` (`SubDealerID`, `AmountMinor` as positive minor-unit text, optional `Scenario` object) and `MultiSellerPolicy`. The sellers' amounts must add up to `Amount`; any other total is refused before sending. The key is optional; pass a stable one per attempt to make retries safe. `FailoverRecoveryAnalytics` and `ProviderCredentialAnalytics(credentialID, filters)` read merchant reporting.

## Payment links

```go
link, err := client.PaymentLinks.Create(ctx, lunixi.PaymentLinkRequest{
    Usage: lunixi.PaymentLinkUsageSingleUse, AmountMode: lunixi.PaymentLinkAmountModeFixed,
    Currency: "TRY", AmountMinor: "150000", Title: "Invoice 42",
    Recipient: &lunixi.PaymentLinkRecipient{Email: "buyer@example.com"},
}, persistedLinkKey)
image, err := client.PaymentLinks.UploadImage(ctx, "logo.png", lunixi.PaymentLinkImageContentTypePNG, pngBytes)
```

Every payment-link call is signed, reads included; the signing key decides the environment, so a TEST key sees only TEST links. `Create` and `Send` require an idempotency key (8–200 printable ASCII characters); `Update`, `Pause`, `Resume` and `Deactivate` accept one. Usage, amount mode and currency are fixed at creation: `Update(ctx, linkID, expectedRowVersion, changes, key)` takes only `PaymentLinkSpecFields()` names, refuses `PaymentLinkImmutableFields()`, clears a field given `nil` and sends a `time.Time` as RFC 3339 UTC. Value sets are the `PaymentLink*`, `BuyerFieldRequirementRequired` (the only buyer field value: the link page always asks all five buyer fields) and `CustomFieldType*` constants; unknown values are refused before sending, and business rules are left to the API (422 `payment_link.validation.invalid`). `List`, `ListAttempts` and `ListPayments` return `Data.items` with `PageInfo`; pass `pageInfo.nextCursor` as `Cursor`. `QR` returns the SVG or PNG image in `Response.Bytes`.

A link image takes three steps: `CreateImageUpload` returns the upload target, the file is PUT to `UploadURL` with exactly `UploadHeaders`, and `ConfirmImageUpload` publishes it (PNG, JPEG or WebP, at most 2 MiB). `UploadImage` runs all three. The PUT goes to the storage host through your configured HTTP client but not through the signed transport: no access token, signature, digest or idempotency header is sent there. A failed PUT returns an `APIError` with the storage status and code (for example `AccessDenied` after the URL expires) and is not retried; call `UploadImage` again.

## Payment methods from the server

`ListPaymentMethods` lists the methods open for your account with each method's `blockName`, `providerSelection`, `providerSelectionMode` and the providers' `inputFields`; pass a code (`lunixi.PaymentMethodMobileBilling`) to list one method, or `""` for all. Always read provider codes from this answer.

```go
request := lunixi.NewDirectMethodPaymentRequest("10000", "TRY", "ORD-1001").
    WithMethodFields(lunixi.PaymentMethodMobileBilling, providerCode, map[string]any{
        "gsmNumber": "+905321234567",
    }).
    WithBuyer(buyer). // including IP, the buyer's browser IP
    WithBillingAddress(billingAddress).
    WithBasketItems(basketItems)
response, err := client.Payments.DirectMethodPayment(ctx, request, persistedAttemptKey)
if err != nil { return err }
// HTTP 202 with data.action when the buyer must act (PaymentActionType*).
accepted := true
_, err = client.Payments.ConfirmPaymentAction(ctx, paymentID, actionID, lunixi.PaymentActionConfirmRequest{
    OTP: "123456", ConsentAccepted: &accepted,
})
```

`DirectMethodPayment` requires the idempotency key. Before sending, it checks (also for raw `Client.Do` bodies to `/api/v1/payments/direct/payment`): known fields only; `paymentMethod`, `amount`, `currency`, `orderId`; the order details (`WithBuyer`, `WithBillingAddress`, `WithBasketItems`, `WithShippingAddress` for a `PHYSICAL` item); card fields (`CardOnlyFields()`) only with `CARD`; exactly the block of the chosen method (`BlockNameOf`, `MethodBlockFields()`); a block of at most 32 fields whose values are text (at most 1024 characters), numbers, booleans, `ADDRESS` objects or `GROUP` lists of at most 10 objects; 1–100 basket items for `SHOPPING_LOAN`. A method without a block cannot be paid this way yet. Cards use `WithCard` (and `WithForce3D(true)` for 3D Secure). `ConfirmPaymentAction` sends only `otp` (digits), `consentAccepted` and `fields`; `ResendPaymentAction` asks for a new code and closes the previous action.

### Promissory notes

Give the plan either as a schedule or as a note count, never both:

```go
request := lunixi.NewDirectMethodPaymentRequest("120000", "TRY", "ORD-1002").
    WithMethodFields(lunixi.PaymentMethodPromissoryNote, providerCode, debtorFields).
    WithPromissoryNoteSchedule([]lunixi.PromissoryNoteScheduleRow{
        {Amount: "60000", DueDate: "2027-01-15"},
        {Amount: "60000", DueDate: "2027-02-15"},
    })
// or .WithPromissoryNoteCount(3)
```

A schedule has 1–24 rows with positive minor-unit amounts that add up to the payment amount and `YYYY-MM-DD` calendar due dates in ascending order; that a date is in the future is checked by the API. `GetPromissoryNotes` returns the notes and their status, `CancelPromissoryNotes` cancels the listed serial numbers (nil cancels every open note) and `DownloadPromissoryNoteDocument` returns the printable PDF in `Response.Bytes` (locale `PromissoryNoteDocumentLocaleTR` or `PromissoryNoteDocumentLocaleEN`). The document is not stored; download it when needed. Note changes arrive as `PromissoryNoteEvent*` webhooks. `ADDRESS` fields take codes from `client.Reference.ListProvinces`, `ListDistricts(provinceCode)` and `ListNeighborhoods(districtCode)`.

### Para Transferi (bank transfer)

```go
request := lunixi.NewDirectMethodPaymentRequest("125000", "TRY", "ORD-1003").
    WithMethodFields(lunixi.PaymentMethodBankTransfer, "", map[string]any{"bankCode": buyerBankCode})
response, err := client.Payments.DirectMethodPayment(ctx, request, persistedAttemptKey)
if err != nil { return err }
if instruction := response.BankTransferInstruction(); instruction != nil {
    // Show IBAN, HolderName, AmountMinor, PaymentCode and ExpiresAt to the buyer.
}
```

The buyer sends the money from their own bank to your bank account; it does not pass through Lunixi. `bankCode` comes from the method's options in `ListPaymentMethods`; `BankTransferOtherBanksCode` (`"9999"`) means a bank that is not listed. The block takes no provider code. The instruction is display data; the payment is paid only when the gateway reports it captured. Late, short and excess transfers are listed by `ListBankTransferExceptions` (`BankTransferExceptionFilters`: `TEST` / `LIVE`, `BankTransferExceptionStatus*`, limit 1–200) and decided with `AcceptBankTransferException` or `MarkBankTransferExceptionRefunded` (after you refund the sender yourself). Related webhooks are `PaymentBankTransferEvent*`.

## Physical POS

`client.PhysicalPos` starts card payments on your own devices, reverses or cancels them, starts end-of-day and reads payments, transaction trees, sales and tax summaries and end-of-day results. `client.PhysicalPosManagement` manages stores, registers, logical terminals (bank rows, payment-provider rows, device links), devices and their identity keys, and the end-of-day policy at account, store and device level.

```go
key := lunixi.NewPhysicalPosIdempotencyKey()
// Store key with your order BEFORE the call.
result, err := client.PhysicalPos.CreatePayment(ctx, map[string]any{
    "operation":         lunixi.PhysicalPosOperationSale,
    "target":            map[string]any{"deviceId": deviceID},
    "amountMinor":       "4500",
    "currency":          "TRY",
    "merchantReference": orderID,
}, key)
var unknown *lunixi.PhysicalPosOutcomeUnknownError
if errors.As(err, &unknown) {
    // The payment may exist: call again later with the SAME key.
}
// result.StatusCode is 202 for a new payment, 200 with result.Replayed for a repeat.
```

Requests and filters are maps with the gateway's field names (`PhysicalPosRequestFields`, `PhysicalPosFilters`); an unknown field, a missing required field, a wrong type, a numeric amount or a page `limit` outside 1–100 returns `ErrConfiguration` before sending. Amounts are canonical minor-unit text; counts, line numbers, quantities and `rowVersion` are integers. `nil` clears a nullable field (for example `city` in `UpdateStore`); `""` leaves an optional field out. A `time.Time` filter is sent as UTC ISO-8601, and `dateFrom` / `dateTo` as its own calendar day.

Card data never goes to this API: the card is read on the device. A card-data field name (`pan`, `cardNumber`, `cvv`, `expiry`, `track2` …) anywhere in a request, or a card number in `merchantReference`, an item name or tax group code, or the `merchantReference` / `q` filters, returns `*PhysicalPosCardDataRejectedError` with the field path, never the value, and nothing is sent.

A payment write is accepted, not paid: follow it with the `PhysicalPosEvent*` webhooks or `GetPayment`. `CreatePayment` and `CreateReversal` require the key and send it exactly as given (8–200 printable ASCII characters); `CancelPayment`, `StartSettlement` and the management creates accept `""` and then send a new UUID, returned as `IdempotencyKey`. Payment writes retry themselves (`MaxRetries`) with the same key and body. When any attempt got no answer, a 2xx without the payment, or a 5xx that does not say nothing started, the call returns `*PhysicalPosOutcomeUnknownError`; never use a new key for that payment. A void after the device's end-of-day is `*PhysicalPosVoidAfterSettlementError` (refund instead), a 429 is `*PhysicalPosRateLimitError` with `RetryAfter`, and other errors of a keyed write are `*PhysicalPosWriteError` carrying the key. Lists return `PhysicalPosPage` (`Items`, `HasMore`, `NextCursor`, `TotalCount` with `includeTotal`); every list also has an `Iterate…` form that follows the cursor.

`verifier.VerifyPhysicalPos(rawBody, headers)` verifies a webhook and reads it as `PhysicalPosWebhookEvent`: `Category` (`payment`, `fiscal_document`, `settlement`, `other`), `HistorySeq` (nil for end-of-day events; deduplicate those by `ID`), `Original` for reversals, `Cashier` for payments started in a device cashier session, and `IsDeviceSale` for a sale made directly on the device. Amounts in the payload are checked after the signature.

## Wallet

`client.Wallet` is the merchant surface of the closed-loop wallet, grouped by area: `Programs`, `EndUsers`, `Wallets`, `Deposits`, `Corporate`, `Fees`, `Transfers` (wallet to wallet and to an IBAN), `Withdrawals`, `Operations`, `Topups`, `Payments`, `QR` and `BulkPayouts`. Every call is signed; the key needs the `WALLET_SERVICE` product and the wallet permission behind the route.

```go
quote, err := client.Wallet.Transfers.QuoteW2W(ctx, map[string]any{
    "endUserId": endUserID, "sourceWalletAccountId": accountID,
    "destinationWalletNo": walletNo, "amount": "12550", "currency": "TRY",
})
started, err := client.Wallet.Transfers.InitiateW2W(ctx, request, key)
// Commit with the integrityHash and nonce of the answer (and otpCode when otpRequired):
done, err := client.Wallet.Transfers.CompleteW2W(ctx, operationID, map[string]any{
    "endUserId": endUserID, "integrityHash": hash, "nonce": nonce, "otpCode": otp,
}, completeKey)
```

Requests and filters are maps checked against `WalletRoutes()` (the same route table as the other Lunixi SDKs) before sending: an unknown field, a missing required field, an amount that is not minor-unit digit text (`"12550"`), a bad row in `ImportEmployees` / `OffboardEmployees` / bulk payout `items`, or a missing `Idempotency-Key` on a route that requires it returns `ErrConfiguration`. Wallet keys are 1–128 printable ASCII characters. `Topups.StartCard` requires `buyer` and `billingAddress` with the order details fields (`shippingAddress` optional). `Complete…` calls put `operationId` into the body themselves. `QR.Image` returns the SVG or PNG in `Response.Bytes`. Lists return `CursorPage`; `Iterate` follows the cursor.

### Basket

`Payments.Request` and `Payments.Collect` require `basketItems`: what the buyer pays for, line by line. `QR.Create` requires it on a `MERCHANT_DYNAMIC` QR (kept with the QR and copied to the payment) and refuses it on the other QR types. An item is an object with the card basket item fields (`WalletBasketItemRequired()`: `id`, `name`, `price`, `category1`, `itemType`) and the optional ones (`WalletBasketItemOptional()`: `category2`, `productCategory`, `quantity`, `unit` (`WalletBasketUnit*`), `unitPrice`, `discountAmount`, `vatRate`, `vatAmount`, `sku`, `barcode`, `description`, `imageUrl`, `productUrl`). `price` is the line total in minor units, and the prices add up to `amount`; shipping is an item too. With `unitPrice`, `price` = `unitPrice` × `quantity` − `discountAmount`. At most 200 items. `orderDescription` (at most 140 characters) is the order title the buyer sees.

```go
_, err := client.Wallet.Payments.Request(ctx, map[string]any{
	"buyerWalletNo": buyerWalletNo, "amount": "9900", "currency": "TRY", "paymentPurpose": "ORDER",
	"orderRef": orderRef, "orderDescription": "2 items — Coffee, Shipping",
	"basketItems": []map[string]any{
		{"id": "COFFEE-250", "name": "Filter Coffee 250 g", "price": "8900", "category1": "Food", "itemType": "PHYSICAL", "quantity": "2", "unitPrice": "4450"},
		{"id": "SHIPPING", "name": "Shipping", "price": "1000", "category1": "Shipping", "itemType": "VIRTUAL", "unit": lunixi.WalletBasketUnitService},
	},
}, "wallet-pay-"+orderRef)
```

The client checks the fields, formats and total before sending (`ErrConfiguration`). The gateway answers a basket error with 400 and books nothing (`WalletBasketErrorRequired`, `…Invalid`, `…TotalMismatch`, `…TooLarge`). `Payments.Get` and `Operations.Get` return the basket on `operation`: `basketItems` (each with `lineNo`), `orderDescription`, `basketItemCount`, `basketDigest` (all null without a basket); lists carry `orderDescription` and `basketItemCount`. The `wallet.payment.*` webhooks carry the basket; above 32 KB only the summary with `basketTruncated: true`.

### Fee rules

Fee rules: quote with the customer (`endUserId`, and `rail` / `recipientType` / `merchantEndUserId` when the rule depends on them) and show the fee with its reason: `appliedRuleName` (the name you gave the rule in the panel, customer-facing), `resultKind` and the remaining free allowance (`allowance`: `unit`, `period`, `limit`, `remaining`). Send the quote's `feeQuoteToken` back when starting the operation: if the fee changed before the customer confirmed (a rule or schedule changed, the allowance was used, or the token is older than 10 minutes), the gateway refuses the start (400 `WALLET_VALIDATION` "… re-quote required", or `WALLET_INTEGRITY_INVALID` for an altered token) and no money moves. Quote again, show the new fee and ask the customer to confirm again with a new key; never retry silently. Operations carry `initiationChannel`, `feeRuleName` and `feeResultKind`. `APIError` still carries no gateway message: the SDK reads it only to set `Reason` to `fee_requote_required` for this refusal, and `IsWalletFeeRequoteError(err)` checks both codes. A 422 `WALLET_BULK_INSUFFICIENT_FUNDS` keeps its amounts in `APIError.Details`.

Card spending quote (`operationType` `CARD_AUTH`): send the optional `merchantCode` (the merchant's 4-digit category code), `spendRegion` (`DOMESTIC`, `INTERNATIONAL`) and `cardEntryMode` (`CONTACTLESS`, `CHIP`, `ECOMMERCE`, `OTHER`) to get the fee a real card spend would be charged. A field you leave out counts as not provided with the spend: a fee rule that looks at it does not apply. With any other `operationType` the gateway refuses these fields (400 `WALLET_VALIDATION`). Values: `WalletFeeSpendRegion…` (`WalletFeeSpendRegions()`), `WalletFeeCardEntryMode…` (`WalletFeeCardEntryModes()`).

Card top-up quote (`operationType` `TOPUP_CARD`): the card is charged the amount, and the fee and its tax come out of the money added to the wallet. When fee + tax is not less than the amount the quote carries `amountTooLow: true`, and starting that top-up is refused before the card is charged (422 `WALLET_TOPUP_AMOUNT_TOO_LOW`, `WalletFeeErrorTopupAmountTooLow`): ask the customer for a higher amount. `amountTooLow` is `false` for every other movement; a gateway that does not send it yet means `false`.

```go
quote, err := client.Wallet.Fees.Quote(ctx, map[string]any{
    "programId": programID, "operationType": lunixi.WalletFeeOperationTypeW2IBANWithdraw,
    "currency": "TRY", "amount": "50000", "endUserId": endUserID, "rail": lunixi.WalletFeeRailFast,
})
// show feeAmount + taxTotal, appliedRuleName, allowance; keep feeQuoteToken
request["feeQuoteToken"] = feeQuoteToken
_, err = client.Wallet.Transfers.InitiateW2Iban(ctx, request, initKey)
if lunixi.IsWalletFeeRequoteError(err) {
    // the fee changed: quote again, show the new fee, ask again (new key)
}

// what a card spend would cost (card spending only)
cardQuote, err := client.Wallet.Fees.Quote(ctx, map[string]any{
    "programId": programID, "operationType": lunixi.WalletFeeOperationTypeCardAuth,
    "currency": "TRY", "amount": "50000", "endUserId": endUserID,
    "merchantCode": "5411", "spendRegion": lunixi.WalletFeeSpendRegionInternational,
    "cardEntryMode": lunixi.WalletFeeCardEntryModeContactless,
})
```


### Wallet customer session and portal

An end user created with `customerContact: {email}` (with `externalCustomerId` and `accountType` PERSONAL) can be signed in by your server without a wallet password on first activation; the code goes to the pinned contact over the channel the platform picks.

```go
started, err := client.Wallet.CustomerSessions.Start(ctx, map[string]any{
    "programId": programID, "externalCustomerId": "customer-1", "clientInstanceId": installationID,
    "clientLabel": "Mağaza: example.com", "locale": "tr",
}, startKey, lunixi.WalletCustomerSessionOptions{EndUserIP: customerIP})
issued, err := client.Wallet.CustomerSessions.Complete(ctx, map[string]any{
    "programId": programID, "externalCustomerId": "customer-1", "clientInstanceId": installationID,
    "challengeId": challengeID, "code": code, "newPassword": newPassword,
}, "")

portal, err := client.Wallet.Portal(lunixi.WalletPortalConfig{CustomerKey: programID + ":customer-1", TokenStore: store}) // your encrypted store
_, err = portal.SaveSession(ctx, issued)
balances, err := portal.GetBalances(ctx)
```

The five customer session calls are sent once (no retry after a transport error or a 5xx; a 401 is never answered by sending again). Portal calls (`WalletPortalRoutes()`) carry `Authorization: Bearer <accessToken>` and the signature of the same key; the token is refreshed before it expires and after a 401 `AUTH_CUSTOMER_SESSION_INVALID`, one refresh at a time per customer (implement `WalletCustomerTokenLocker` when several processes share the store). A `*WalletCustomerSessionError` with `SessionEnded` means the stored tokens are deleted and the customer has to start a new session; `errors.Is(err, lunixi.ErrWalletCustomerSessionBinding)` keeps them. `Revoke` ends this installation's access (not on logout; use `ForgetSession` for that).

The customer can change the wallet's e-mail address (where the codes go) with the wallet password and a code to each address; completion ends the customer's sessions (the stored tokens are deleted, the customer signs in again). Set `EndUserIP` when you create the portal client for a request: it is sent on every portal call as `X-Lunixi-End-User-Ip` (a signal for 3-D Secure and fraud checks, not signed).

```go
portal, err := client.Wallet.Portal(lunixi.WalletPortalConfig{CustomerKey: customerKey, TokenStore: store, EndUserIP: clientIP})
change, err := portal.StartEmailChange(ctx, map[string]any{"newEmail": newEmail, "password": password, "locale": "tr"},
    "email-change-"+userID+"-"+attempt) // required, 16-64 of [A-Za-z0-9_-]
// changeID from change; a code went to the current address
_, err = portal.VerifyCurrentEmailChange(ctx, changeID, map[string]any{"code": currentCode})
done, err := portal.CompleteEmailChange(ctx, changeID, map[string]any{"code": newCode}) // code sent to the new address
// done.reauthRequired == true -> HasSession is false; start a new session
```

`ResendEmailChange(ctx, changeID, nil)` sends the current phase's code again and `GetEmailChange(ctx, changeID)` reads the request. Only the session that started the change can continue it.

## Bank accounts, transfers and currency exchange

`client.BankConnect` reads your connected bank accounts: `ListBanks`, `ListConnections` / `GetConnection`, `ListAccounts` / `GetAccount`, `ListBalances`, `ListTransactions` / `GetTransaction` (each list with an `Iterate…` form) and `RequestSync`. Connecting a bank happens in the Lunixi dashboard only. Filters are checked against `BankConnectFilters()` before sending: known filters only, values from their sets, `limit` 1–100, at most 100 account ids, minor-unit text amounts with `minAmountMinor` ≤ `maxAmountMinor`, `bookedTo` only with `bookedFrom`, and at most 92 days between them.

`client.BankConnect.PosAccounts` reads the bank's merchant (POS) records on connections with `BankCapabilityPosAcquiring`: `ListAccounts` / `GetAccount`, `ListTerminals`, `ListTransactions` (`from`/`to` at most 92 days apart), `ListStatement` (value dates `YYYY-MM-DD`), `GetDaySummary` and `RequestSync` (each list with an `Iterate…` form). Filters are checked against `BankPosFilters()`; `ParseBankPosDayClosed` reads the `BankPosEventDayClosed` webhook (`bank_pos.day_closed`).

A bank lists its providers (`providers[]`, recommended first; `BankProviderKind*`, `BankOnboardingMode*`) and a connection names its provider (`providerCode`, `providerDisplayName`) and the status of each capability (`capabilityStatus[]`, `BankCapabilityStatus*`, `BankCapabilityStatusReason*`); `capabilities` lists only the `ENABLED` ones. Choosing or changing the provider and turning capabilities on or off happen in the Lunixi dashboard. A turned-off capability answers 409 `BankConnectErrorCapabilityDisabled` on the transfer and exchange endpoints. `ParseBankConnectionProviderChanged` reads the `BankConnectionEventProviderChanged` webhook (`bank_connection.provider_changed`).

`client.BankConnect.Transfers` (`ListPurposes`, `Preview`, `Create`, `List` / `Iterate`, `Get`), `client.BankConnect.TransferRecipients` (`List` / `Iterate`, `Create`, `Update`, `Delete`) and `client.BankConnect.FX` (`ListRates`, `CreateQuote`, `CreateOrder`, `ListOrders` / `IterateOrders`, `GetOrder`) move money on connections that offer it; they need the `bank-connect:transfer` scope and a key with an IP allowlist. Bodies are checked against `BankTransferRoutes()`. A transfer or a preview names exactly one receiver: `receiverIban` (with `receiverName`), `recipientId` (a saved recipient) or `receiverAccountId` (your own account on the same connection).

```go
result, err := client.BankConnect.Transfers.Create(ctx, map[string]any{
    "accountId": accountID, "receiverIban": iban, "receiverName": "Ada Lovelace",
    "amountMinor": "150075", "paymentPurpose": purposeCode,
}, payoutID) // "" generates a UUID, returned as result.IdempotencyKey
```

`Create` and `CreateOrder` check your key (8–200 printable ASCII characters) or generate one, and retry a network error or a 5xx (`MaxRetries`) with the same key and body; the same key with the same body answers `Replayed`. A quote takes exactly one of `sourceAmountMinor` / `targetAmountMinor` and two different accounts. Webhooks: `ParseBankAccountTransactionReceived` reads `BankConnectEventTransactionReceived`, `ParseBankTransferWebhook` reads the `BankTransferEvent*` events (`bank_transfer.*`, not the `payment.bank_transfer.*` events of a bank transfer payment).

## Sanctions screening

`client.Sanction` screens names, wallets, accounts, transactions, public procurement bans and adverse media, evaluates behavioural alerts, registers ongoing monitoring and reads alerts, matches, monitored entities, dataset freshness, entity intelligence and your deny list. Bodies and filters are checked against `SanctionRoutes()`, `SanctionNestedFields()` and `SanctionValueSets()` before sending.

```go
result, err := client.Sanction.ScreenName(ctx, map[string]any{
    "name": "Ada Lovelace", "subjectType": lunixi.SanctionSubjectTypePerson,
    "riskDomains": []string{lunixi.SanctionRiskDomainSanctions, lunixi.SanctionRiskDomainPep},
})
if err == nil && lunixi.IsClearScreening(result) {
    // nothing found in a COMPLETE screening
}
```

Screening returns matches, not verdicts. `IsClearScreening` is true only without any match, hit or blocking flag and, where coverage is reported, with `coverageStatus` `COMPLETE`; `PARTIAL`, `DEGRADED` or missing coverage is never clear. A screening that could not run (HTTP 503, or a 2xx whose status is not `success`) is an `*APIError`, never an empty result.

Country risk: `ScreenName` also takes `nationality`, `residenceCountry` (a person) and `registrationCountry` (an organization), ISO 3166-1 alpha-2, compared only with the country risk lists and never read by name matching. The answer's `jurisdictionRisk` holds `ruleVersion`, `status` (`SanctionJurisdictionRiskStatus…`), `subjectCountries`, `matches`, `lists`, `effect` and `decisionRaised`. A country on the FATF call-for-action list turns an `allow` into a `review` (`REVIEW_HIGH_RISK_JURISDICTION`); the FATF increased-monitoring list and the EU high-risk third countries are information only; a country never blocks. A field that does not apply to the subject type, or an invalid code, is refused with 400 `sanction.screen_name.failed` (`details.issues[].code`: `FIELD_NOT_APPLICABLE_FOR_SUBJECT_TYPE`, `NATIONALITY_INVALID`, `RESIDENCE_COUNTRY_INVALID`, `REGISTRATION_COUNTRY_INVALID`). Bulk rows take the same three fields.

```go
site, err := client.Sanction.ScreenWebsite(ctx, map[string]any{"website": "https://www.example.com/path"},
    lunixi.SanctionScreeningOptions{IdempotencyKey: "site-check-cust-42"})
// domain: the compared host; hits[].matchType: lunixi.SanctionWebsiteMatchExactHost or SanctionWebsiteMatchParentDomain;
// decision: review or allow (never a block)
```

Webhook `SanctionEventMonitoringJurisdictionRiskFound` (`sanction.monitoring.jurisdiction_risk_found`): a monitored subject's country entered the FATF call-for-action list.

`ScreenName`, `ScreenWallet`, `ScreenWebsite`, `ScreenAccount`, `ScreenTransaction` and `ScreenPublicProcurementBan` take an optional `SanctionScreeningOptions{IdempotencyKey}`, sent as the `Idempotency-Key` header (8–120 printable ASCII characters without spaces; otherwise 400 `sanction.idempotency_key.invalid`); without it no header is sent. A bulk row read with `GetBatchResultRow` may carry `jurisdictionRisk[]` (`field`, `country`, `listCode`, `listName`, `effect`, `listDate`); the rows of `ListBatchResults` do not.

## Insurance

`client.Insurance` lists and searches insurance products for a basket, prices them (`CreateQuote`), turns a quote into an order (`CreateOrder`), binds or confirms the premium payment, issues and cancels policies, refunds the premium, submits leads for types sold by request only, downloads policy documents, receipts and certificates (`Response.Bytes`) and reads reconciliation (`ExportReconciliation` returns the CSV with `Truncated`, `NextCursor` and `Aborted`).

```go
quote, err := client.Insurance.CreateQuote(ctx, map[string]any{
    "insuranceType": "TICKET_CANCELLATION", "currency": "TRY", "paymentIntentId": intentID,
}, "")
consent, err := client.Insurance.ConsentFromQuote(option, acceptedAt)
order, err := client.Insurance.CreateOrder(ctx, map[string]any{"quoteId": quoteID, "consent": consent}, orderKey)
item, err := client.Insurance.PremiumBasketItem(order, "Ticket insurance", "Insurance", "")
```

Fields and filters are checked against `InsuranceQuoteFields()`, `InsuranceLeadFields()`, `InsuranceFilters()` and the other field lists before sending; the rules inside an insurance type's own object stay with the gateway (422 with every field error at once). A quote takes its basket from `paymentIntentId` or `context.items`, not both. `CreateOrder`, `ConfirmPayment`, `IssuePolicy`, `CancelOrder`, `RefundPremium` and `CreateLead` require an `Idempotency-Key` (8–200 printable ASCII characters); `CreateQuote` and `BindPayment` accept `""`. Webhooks: `ParseInsuranceWebhook` reads the order events, `ParseInsuranceLeadWebhook` the `InsuranceEventLeadSubmitted` event.

## Subscriptions

`client.Subscriptions` creates and manages subscriptions (`Create`, `Get`, `List` / `Iterate`, `Cancel`, `Pause`, `Resume`, `ChangePlan`, `AuditLogs`) and hangs the related resources off `Plans`, `Customers`, `Cards`, `Invoices`, `Portal`, `Products`, `Features`, `Addons` and `Usage`.

```go
customer, err := client.Subscriptions.Customers.Upsert(ctx, map[string]any{
    "externalId": userID, "name": "Ada", "surname": "Yilmaz", "email": email,
    "gsmNumber": "+905000000000", "identityNumber": "11111111111",
    "billingAddress": "Example Street 1", "billingCity": "Istanbul",
    "billingCountry": "Turkey", "billingZipCode": "34662",
}, "") // renewals take the buyer from this record
plan, err := client.Subscriptions.Plans.Create(ctx, map[string]any{
    "productId": productID, "code": "pro", "name": "Pro", "price": "9900", "currency": "TRY",
    "billing": map[string]any{"frequency": lunixi.SubscriptionBillingFrequencyMonthly},
}, "")
sub, err := client.Subscriptions.Create(ctx, map[string]any{
    "customerId": customerID, "planId": planID, "paymentCardId": cardID,
}, subscriptionKey) // required; sent in the header and the body
```

Requests and filters are maps checked against `SubscriptionRoutes()` (the same route table as the other Lunixi SDKs) before sending: an unknown field or filter, a missing required field, a value outside its set (collection method, billing frequency, card verification mode, plan-change behavior, portal SDK mode) or a missing key returns `ErrConfiguration`, naming the field and never its value. Money members are canonical minor-unit strings in bodies, filters and answers (`"0"` is a free plan). `Create` requires an `Idempotency-Key` (1–200 printable ASCII characters); plan, customer, card, plan-change and charge-retry writes accept one. `Customers.Upsert` requires `externalId`, `name`, `surname`, `email`, `gsmNumber`, `identityNumber`, `billingAddress`, `billingCity`, `billingCountry` and `billingZipCode` (`phone`, `locale` and `metadata` are not accepted); the gateway answers a missing or invalid customer field with `SubscriptionCustomerErrorCodeFieldRequired` / `SubscriptionCustomerErrorCodeFieldInvalid`. `Cards.Add` takes the checkout SDK's `paymentMethodToken`; a card number is refused. The subscription, plan, customer, card, invoice and audit-log lists return `CursorPage` with the `nextPageToken` in `NextCursor` (sent back as `pageToken` by `Iterate`) and `PageSize`. `Portal.CreateSdkSession` returns the session proof for the browser portal SDK; `Portal.CreatePortalLink` returns a hosted link (`SubscriptionPortalURL`). `IsSubscriptionActive`, `IsSubscriptionTerminal` and the `SubscriptionEvent*` webhook names come with it.

## KYC and identity signals

`client.Kyc` creates KYC, KYB and evidence sessions (`CreateSession`, `EvidenceRequest`), reads and lists them (`GetSession`, `ListSessions` / `IterateSessions`, `Timeline`), sets the jurisdiction and primary document, uploads a document from your server, submits, sends to manual review, and reads or updates your KYC policy, webhook deliveries and erasure requests. `person` or `company` is sent as `customer` with its `customerType`, `metadata` as `evidenceContextJson`; `ttlMinutes` is 1–1440. The `kyc.*` webhook (`KycEvent*`) is the authority for the result; `IsKycSessionTerminal` and `KycAssuranceMeets` read the decision.

`client.Identity` reads the device and account-linking signals of the browser fingerprint SDK: `AnalyzeSync` / `Analyze`, `AccountLinks`, `GetSession`, `RelatedSessions`, `Timeline`, `TopSources` and `ListSessions`. `IsIdentityDeviceShared(links, 2)` reports a device shared by two or more accounts; `IdentityLinkReasons` lists why. These are signals, not an allow / block verdict.

`AnalyzeSync` / `Analyze` send a replay-protection `requestNonce` (1-200 characters); the SDK generates one per call when you give none (the server refuses a synchronous analysis without it, `identity.analysis.nonce_required`). A repeated attempt of the same call carries the same nonce and gets the stored result; a nonce reused with a different body is refused (`identity.analysis.nonce_reuse`).

### Agents calling your API or MCP tools

When an AI agent calls your API or a tool of your own MCP server, there is no browser and no fingerprint. `client.Identity.Agents.Verify` checks the agent's HTTP message signature that reached your server and, optionally, an agent mandate: what the customer allowed the agent to do. The answer is evidence; Lunixi does not allow or deny anything, your rule decides.

```go
// Once: the customer allows an agent to pay up to TRY 500 per payment, TRY 2,000 in total.
mandate, err := client.Identity.AgentMandates.Create(ctx, lunixi.IdentityAgentMandateCreateRequest{
	Subject:    lunixi.IdentityAgentMandateSubject{ID: "customer-42"}, // your customer id, stored as a keyed hash
	Agent:      lunixi.IdentityAgentMandateAgent{IssuerID: "agent.example"}, // the publisher's agent the mandate is granted to
	Limits:     lunixi.IdentityAgentMandateLimits{PerTransactionMax: "50000", TotalMax: "200000", Currency: "TRY"},
	ValidUntil: time.Now().AddDate(0, 0, 30),
})

// Per call: forward the signature headers exactly as received.
consume := true
evidence, err := client.Identity.Agents.Verify(ctx, lunixi.IdentityAgentVerifyRequest{
	AgentProof: &lunixi.IdentityAgentProof{HTTPSignature: &lunixi.IdentityAgentHTTPSignature{
		Signature: r.Header.Get("Signature"), SignatureInput: r.Header.Get("Signature-Input"), SignatureAgent: r.Header.Get("Signature-Agent"),
		Method: r.Method, Authority: r.Host, Path: r.URL.Path, Query: r.URL.RawQuery,
	}},
	Surface:        "mcp",
	IdempotencyKey: "order-42-attempt-1",
	MandateID:      mandateID, Amount: "12500", Currency: "TRY", SubjectRef: "customer-42",
	Consume:        &consume,
})
// evidence: agent.classification is verified_agent, verification_failed, none, …
```

- Only an HTTP message signature is accepted as proof. An agent that cannot be verified is an answer (`verification_failed` or `none`), not an error.
- `Authority` must be one of the allowed origins of your active publishable key for identity; otherwise the signature is reported as failed.
- `Consume` debits the mandate only for a verified agent, with `SubjectRef`, and a signature with a nonce; otherwise `mandateConsumption.skippedReason` says why not. The same `IdempotencyKey` (a body field, not a header) returns the first answer (`replayed: true`) and never debits twice; the same key with another request is 409 `IdentityAgentErrorCodeVerifyIdempotencyConflict`.
- The signed evidence (`proof.token`) and the signed mandate (`documentJws`) come back only when signed with an asymmetric key (`proof.verifiable`, `documentVerifiable` true).
- Mandates: `Get(ctx, id)`, `List(ctx, IdentityAgentMandateListFilters{Status: "active", Limit: 50, Cursor: page.NextCursor})`, `Revoke(ctx, id, reason)`. A mandate that is not yours returns `*APIError` with `StatusCode` 404 and `Code` `IdentityAgentErrorCodeMandateNotFound`.
- Errors name the field, never its value: signature headers and customer references stay out of them.

#### Action scope and two-step reservation

A mandate can list the actions an agent may take (`Actions`, each with its own limits and a "user confirmation required" flag), the tools (`Tools`), the host (`Audience`), limits per time window (`Velocity`) and a confirmation threshold (`ConfirmationAbove`, a minor-unit string; `"0"` is valid). Action codes of catalog version 2 (`IdentityAgentActionCatalogVersion`) are in `IdentityAgentActions()` (`transfer.fast`, `account.transactions_read`, …); an unknown `<family>.<type>` code or `custom:<name>` is accepted too. Mandates without these fields behave as before.

With `Reserve`, `Verify` holds the amount (or count) instead of debiting it. Confirm the hold once your tool succeeded, give it back when it failed:

```go
args := map[string]any{"amount": "12500", "currency": "TRY", "iban": "TR000000000000000000000001"}
digest, err := lunixi.ArgumentsDigest(args) // "sha256:…"; integers only, pass amounts and decimals as strings
reserve := true
evidence, err := client.Identity.Agents.Verify(ctx, lunixi.IdentityAgentVerifyRequest{
	AgentProof: proof, Surface: "mcp", IdempotencyKey: "transfer-42-verify",
	MandateID: mandateID, Amount: "12500", Currency: "TRY", SubjectRef: "customer-42",
	Action: "transfer.fast", ArgumentsDigest: digest, Reserve: &reserve, ReserveTTLSeconds: 120,
})
var answer struct {
	MandateReservation *lunixi.IdentityAgentMandateReservation `json:"mandateReservation"`
}
_ = json.Unmarshal(evidence, &answer)
// Performed only says the mandate was asked: the amount is held when Outcome is "allowed".
if answer.MandateReservation == nil || !answer.MandateReservation.Performed || answer.MandateReservation.Outcome != "allowed" {
	return // not held: Outcome / SkippedReason say why
}
id := answer.MandateReservation.ReservationID
if toolErr := runTransfer(args); toolErr != nil {
	_, _ = client.Identity.Agents.ReleaseReservation(ctx, id, lunixi.IdentityAgentReleaseReservationRequest{IdempotencyKey: "transfer-42-release"})
	return
}
_, err = client.Identity.Agents.CommitReservation(ctx, id, lunixi.IdentityAgentCommitReservationRequest{
	Amount: "12500", ArgumentsDigest: digest, IdempotencyKey: "transfer-42-commit",
})
```

- `Reserve` and `Consume` cannot both be true; `ReserveTTLSeconds` (10-900, default 300) only with `Reserve`. A hold that is neither committed nor released is given back when it expires.
- `Amount` is not needed with `MandateID` when `Action` is given (actions that move no money). `Context` also takes `AccountRef`, `LookbackDays`, `InstrumentRef` and `InstitutionRef` for actions limited by data scope or an allow-list.
- Commit needs the same amount and digest as the hold. A hold that was not committed or released is an answer with `applied: false` and an `outcome` (`IdentityAgentReservationOutcomes()`; decode into `IdentityAgentReservationStep`), not an error. A reservation that does not exist returns `*APIError` with `StatusCode` 404 and `Code` `IdentityAgentErrorCodeReservationNotFound`.
- The action-scope fields of a mandate answer decode into `IdentityAgentMandateScopeView` (`actions`, `tools`, `audience`, `velocity`, `confirmationAbove`, `actionCatalogVersion`, `actionUsage`, `integrity`); they are present only on a mandate created with them.
- Integrity: `Integrity: &lunixi.IdentityAgentMandateIntegrity{RequireBodyBound: true}` makes the mandate refuse a call whose agent signature does not cover the request body (send `ContentDigest` and `BodyDigest`, see below): nothing is debited or held and the reason is `body_not_bound`. `RequireBodyBound` on an action (`*bool`) overrides the mandate's value for that action type. Without either, nothing changes.
- The mandate is evidence: it does not start or stop a payment. Your own rule decides.

#### User confirmation with a passkey

A mandate (or an action of it, or an amount above `ConfirmationAbove`) can ask for the user's own confirmation. The user confirms with a passkey on your domain; Lunixi verifies the assertion against the public key you registered.

```go
// Once per passkey: after your own registration ceremony, register its public key (JWK).
_, err := client.Identity.AgentConfirmationKeys.Register(ctx, lunixi.IdentityAgentConfirmationKeyRegisterRequest{
	Subject: lunixi.IdentityAgentMandateSubject{ID: "customer-42"}, CredentialID: credentialID,
	PublicKey: lunixi.IdentityAgentConfirmationPublicKey{Kty: "EC", Crv: "P-256", X: x, Y: y},
	Algorithm: "ES256", RPID: "shop.example.com",
})

agents := client.Identity.Agents // 1. Verify with Reserve held the amount (id = its reservationId)

// 2. The user confirms the held amount: get a single-use challenge (5 minutes), derived from this transaction.
raw, err := agents.CreateReservationConfirmationChallenge(ctx, id, lunixi.IdentityAgentReservationChallengeRequest{
	RecipientDisplay: "TR** **** **** **** **** **26", // masked by you (at most 6 digits); returned in the statement, not stored
})
if err != nil || !lunixi.VerifyConfirmationChallenge(raw) {
	return // the challenge is not bound to its context: do not prompt
}
var challenge lunixi.IdentityAgentConfirmationChallenge
_ = json.Unmarshal(raw, &challenge)
if challenge.Context.ReservationID != id || challenge.Context.Amount == nil || *challenge.Context.Amount != "12500" {
	return // not the transaction you are about to run
}
// ... your page first shows challenge.Statement exactly as returned (action, amount, currency, recipient,
// agentPublisher); only when the user accepts it does it run the passkey prompt with challenge.Challenge
// (navigator.credentials.get) and post the assertion back, base64url as the browser returned it.
raw, err = agents.ConfirmReservation(ctx, id, lunixi.IdentityAgentConfirmReservationRequest{
	IdempotencyKey: "transfer-42-confirm",
	Confirmation: &lunixi.IdentityAgentConfirmation{ChallengeID: challenge.ChallengeID, CredentialID: assertion.CredentialID,
		ClientDataJSON: assertion.ClientDataJSON, AuthenticatorData: assertion.AuthenticatorData, Signature: assertion.Signature},
})
var confirmed lunixi.IdentityAgentReservationStep
if err != nil || json.Unmarshal(raw, &confirmed) != nil || !confirmed.UserConfirmed {
	return // confirmation_invalid: ConfirmationReason says why; the hold stays open
}

// 3. Your tool runs; 4. commit without an assertion, or release on failure (the amount comes back).
if toolErr := runTransfer(args); toolErr != nil {
	_, _ = agents.ReleaseReservation(ctx, id, lunixi.IdentityAgentReleaseReservationRequest{IdempotencyKey: "transfer-42-release"})
	return
}
_, err = agents.CommitReservation(ctx, id, lunixi.IdentityAgentCommitReservationRequest{
	Amount: "12500", ArgumentsDigest: digest, IdempotencyKey: "transfer-42-commit",
	// Optional: each is compared with the confirmed hold only when given.
	Currency: "TRY", Action: "transfer.fast", RecipientRef: "beneficiary-42", AgentKeyID: "agent-key-2026-01",
})

// 5. The receipt of the committed hold.
raw, err = agents.GetReservationReceipt(ctx, id)
var receipt lunixi.IdentityAgentTransactionReceiptView
_ = json.Unmarshal(raw, &receipt)
```

- The reservation challenge is derived: `challenge` = base64url(SHA-256(`serverNonce` bytes ‖ `contextDigest` bytes)) and `contextDigest` = SHA-256 of the canonical JSON of `context` (mandate, reservation, action, amount, currency, recipient hash when the hold has one, arguments digest, agent publisher, agent key, expiry). `VerifyConfirmationChallenge(raw)` recomputes both and compares them in constant time; a context whose `typ` is not `agent_confirmation_context`, whose `v` is not 1 or with a member that is not a string or null does not verify, and `contextDigest` may be left out. It does not check that the context is your transaction, so compare `context` with your own record. `ConfirmationContextDigest(context)` and `DeriveConfirmationChallenge(serverNonce, contextDigest)` compute the two values on their own. Show `statement` (`IdentityAgentConfirmationStatement`) to the user before the passkey prompt, exactly as returned. A `RecipientDisplay` is sent as given (the server trims it). One that is longer than 128 characters, blank, carries a control character or more than 6 digits fails with `ErrConfiguration` before sending (the message never carries the value).
- Commit binding: `Currency`, `Action`, `RecipientRef` (hashed by the server, never stored) and `AgentKeyID` (the keyid of the agent call that runs the tool) are checked only when given. A mismatch is an answer with `Applied` false and `outcome` `currency_mismatch`, `action_mismatch`, `recipient_mismatch` or `agent_key_mismatch`; the hold stays open.
- Receipt: `GetReservationReceipt(ctx, reservationID)` returns the receipt stored at commit (`IdentityAgentTransactionReceiptView`): the agent verification (`verificationId`, `bodyBound`, signature digest), the hold, the user's confirmation (credential hash, challenge, context and statement digests) and the commit time, with `receiptDigest` = SHA-256 of its canonical JSON. `ReceiptJWS` and `SigningKID` are present only when `Verifiable` is true (asymmetric signature). After the customer's data was erased `Receipt` is nil and `SubjectErasedAt` is set. A hold without a receipt (not committed) returns `*APIError` with `StatusCode` 404 and `Code` `IdentityAgentErrorCodeReceiptNotFound`.

- `ConfirmReservation` verifies the assertion and records it on the hold; the hold stays `reserved` until you commit or release it (or it expires). Outcomes: `confirmed`, `confirmation_invalid` (with `ConfirmationReason`), `reservation_expired`, `reservation_committed`, `reservation_released`; a hold that is already confirmed answers `confirmed` with `Applied` false. Every step answer (commit, confirm, release) carries `UserConfirmed`. `CommitReservation` also takes `Confirmation` directly, for a one-call commit.
- A mandate is confirmed the same way: `AgentMandates.CreateConfirmationChallenge(ctx, request)` with the create request you are about to send (its `Confirmation` is not sent), then `AgentMandates.Create(ctx, request)` with exactly the same request and `Confirmation` set. An assertion that is not accepted creates no mandate (`*APIError`, 400, `IdentityAgentErrorCodeMandateConfirmationInvalid`, `details.reason`).
- Without `Confirmation`, a commit of a hold that needs it answers `outcome: "confirmation_required"` and the hold stays open; a one-step debit (`Consume`) is refused with `confirmation_required`. `ConfirmationReason` of `confirmation_invalid` is one of `IdentityAgentConfirmationReasonCodes()`.
- The SDK checks the shape and sizes of the assertion only. `AgentConfirmationKeys.List(ctx, IdentityAgentConfirmationKeyListRequest{…})` (the customer id travels in the body) and `Revoke(ctx, keyID)` manage the keys; a key (`IdentityAgentConfirmationKey`) never carries the public key or the raw credential id.
- `AgentMandates.ListReservations(ctx, mandateID, IdentityAgentReservationListFilters{Status: "reserved"})` lists the holds of a mandate (`IdentityAgentReservationView`). A mandate answer decodes into `IdentityAgentMandateConfirmationView` for `userConfirmation` (`method`, `confirmed`, `confirmedAt`, `credentialIdHash`); after the customer's data was erased `subject.hash` is null and `subjectErasedAt` is set.
- A mandate is granted to the publisher's agent (`IssuerID`); `ActorID` is deprecated and a non-empty value fails with `ErrConfiguration` (the server refuses `agent.actorId`). Mandates created earlier with an actor still show `agent.actorId` (`IdentityAgentMandateAgentView.ActorID`) and refuse a call that does not present that actor (`agent_mismatch`).

#### Request body, policy recommendation and verification records

When the agent's signature covers its request body, send the agent's `Content-Digest` header and your own digest of the body you received; `bodyBound` in the answer tells whether the body is the one the agent signed.

```go
raw, _ := io.ReadAll(r.Body) // exactly as received, before decoding
signature.ContentDigest = r.Header.Get("Content-Digest")
signature.BodyDigest = lunixi.ContentDigest(raw)
evidence, err := client.Identity.Agents.Verify(ctx, lunixi.IdentityAgentVerifyRequest{
	AgentProof: &lunixi.IdentityAgentProof{HTTPSignature: signature}, Surface: "api", IdempotencyKey: "order-42-verify",
})
var view lunixi.IdentityAgentVerifyResultView
_ = json.Unmarshal(evidence, &view)
// view.BodyBound: signature verified, covers content-digest, and the digests match
if view.Recommendation != nil && view.Recommendation.Decision == "deny" { // only when you chose an agent policy
	return refuseCall()
}
```

- `ContentDigest(body)` returns `sha-256=:<base64>:` over the body bytes (a `string` is hashed as UTF-8). The raw body is never sent.
- `Recommendation` (`Decision`: `allow`, `deny`, `require_confirmation`; `ReasonCodes`; `Policy`; `PolicyVersion`; with the `observe` policy also `WouldDecide`) is advice about the agent's call: it never starts or stops a payment and is not a fraud decision; your own rule still decides. A hold made by the same call stays held even when the decision is `deny`: release it yourself. `Agents.GetPolicy(ctx)` returns the policy you chose (`IdentityAgentPolicyView`; `Policy` is nil when none).
- `Agents.ListVerifications(ctx, IdentityAgentVerificationListFilters{…})` and `Agents.GetVerification(ctx, verificationID)` read the durable record of every verification (`IdentityAgentVerificationRecord`). A record that is not found returns `*APIError` with `StatusCode` 404 and `Code` `IdentityAgentErrorCodeVerificationNotFound`.

#### Agent sessions

An agent can log in with the user's mandate instead of the user's password. `OpenSession` verifies the agent's signature, debits one `auth.login` from the mandate and opens a short-lived session bound to the mandate, the customer and the agent (publisher and signing key). On each later call, `IntrospectSession` (or `Verify` with `SessionToken`) tells whether the session is still valid and whether the calling agent is the one that opened it. Lunixi only records the session and reports its state: whether to let the agent in is your decision, and your own site session is not touched.

```go
// Login: the agent signed its login request to your server.
raw, err := client.Identity.Agents.OpenSession(ctx, lunixi.IdentityAgentSessionOpenRequest{
	AgentProof: proof, Surface: "mcp", MandateID: mandateID, SubjectRef: "customer-42",
	IdempotencyKey: "login-42-0001", TTLSeconds: 900, IdleTimeoutSeconds: 300,
	Context: &lunixi.IdentityAgentSessionContext{ToolName: "login"},
})
var opened lunixi.IdentityAgentSessionOpenView
if err != nil || json.Unmarshal(raw, &opened) != nil || !opened.Session.Opened {
	return refuseLogin() // gate on session.opened, not on HTTP 200: opened.Session.Reason says why
}
if opened.Session.TokenReturned {
	// The token is returned once. Keep it on your server (encrypted at rest), never in a URL or a log.
	if err := sessions.Save(ctx, "customer-42", opened.Session.ID, opened.Session.Token); err != nil {
		return err
	}
}

// Each later agent call: the agent presents the token; check it with the signature of this call.
raw, err = client.Identity.Agents.IntrospectSession(ctx, lunixi.IdentityAgentSessionIntrospectRequest{
	SessionToken: presentedToken, AgentProof: callProof,
})
var state lunixi.IdentityAgentSessionIntrospectView
if err != nil || json.Unmarshal(raw, &state) != nil || state.Session.Status != "active" || state.Session.Binding != "matched" {
	return refuseCall() // ended, expired, not_found, or another agent presented the token
}

// Logout.
_, err = client.Identity.Agents.EndSession(ctx, opened.Session.ID, lunixi.IdentityAgentSessionEndRequest{EndReason: "logout"})
```

- The mandate must be created with action catalog version 2 or later and allow `auth.login` (`IdentityAgentActions()`: `auth.login`, `auth.token_refresh`, `auth.logout`, `auth.signup`, `auth.password_reset`, `auth.session_list`; nature `access`). A mandate created earlier answers `Opened` false with `catalog_version_unsupported`; a mandate with 10 open sessions, `session_limit`.
- A replay with the same `IdempotencyKey` returns the same session id with `TokenReturned` false and no `Token` (`replayed` true): use the token of the first answer. `TTLSeconds` is 60–86400 (default 900) and never past the mandate's `validUntil`; `IdleTimeoutSeconds` is 60–3600 and is renewed on every valid use.
- `Verify` with `SessionToken` answers `session` (`IdentityAgentSessionEvidence`: `Status`, `Binding`) and does not debit or hold when the session is not active (`session_not_active`) or the calling agent did not open it (`session_binding_mismatch`); with an agent policy these are also recommendation reason codes. `Agents.ListVerifications` takes `SessionID`, and each record carries `SessionID`.
- `IntrospectSession` answers `not_found` for an unknown token and for another merchant's token alike. `Binding` (`IdentityAgentSessionBindings()`) is present only when you sent `AgentProof`.
- `RefreshSession(ctx, sessionID, IdentityAgentSessionRefreshRequest{IdempotencyKey, TTLSeconds})` extends an active session (the token does not change; the mandate must allow `auth.token_refresh`); `Refreshed` false is an answer with a `Reason`. `EndSession` is idempotent (`Ended` false when already over); `EndReason` is `logout` (default) or `ended_by_merchant`. Revoking the mandate or erasing the customer ends its sessions at once.
- `AgentMandates.ListSessions(ctx, mandateID, IdentityAgentSessionListFilters{Status: "active"})` lists the sessions of a mandate (`IdentityAgentSessionView`, never the token).
- The token never appears in an error, a URL or the SDK's `String`/`GoString` output of `IdentityAgentVerifyRequest`, `IdentityAgentSessionIntrospectRequest` and `IdentityAgentSessionOpenSummary`.

#### One customer's mandates

`AgentMandates.Search` lists every mandate one customer granted (delegated mandates of the same customer included), newest first, as a `*CursorPage` like `List`. The customer id travels in the request body, never in a URL, and Lunixi does not store it.

```go
request := lunixi.IdentityAgentMandateSearchRequest{SubjectRef: "customer-42", Status: "active", Limit: 50}
for {
	page, err := client.Identity.AgentMandates.Search(ctx, request)
	if err != nil {
		return err
	}
	show(page.Items) // []json.RawMessage, each an IdentityAgentMandate
	if !page.HasMore {
		break
	}
	request.Cursor = page.NextCursor // the same request with the next cursor
}
```

#### Emergency stop and bulk revoke

The emergency stop suspends every agent operation of your account at once; bulk revoke withdraws every mandate of one customer or of one agent publisher.

```go
agents, mandates := client.Identity.Agents, client.Identity.AgentMandates

// Stop: no agent debit, hold, confirmation, commit, session opening or refresh until you resume.
_, err := agents.SetEmergencyStop(ctx, lunixi.IdentityAgentEmergencyStopRequest{Suspended: true, Reason: "suspected agent abuse"})

// Revoke every mandate of one customer (or IssuerID: every mandate granted to one publisher), 500 per call.
for {
	raw, err := mandates.RevokeAll(ctx, lunixi.IdentityAgentMandateRevokeAllRequest{SubjectRef: "customer-42", Reason: "customer_request"})
	if err != nil {
		return err
	}
	var result lunixi.IdentityAgentMandateRevokeAllResult
	if err = json.Unmarshal(raw, &result); err != nil || !result.HasMore {
		break // the same request again while HasMore is true
	}
}

// Resume.
_, err = agents.SetEmergencyStop(ctx, lunixi.IdentityAgentEmergencyStopRequest{Suspended: false})
```

- While the stop is on, a debit or hold answers `agent_operations_suspended` (mandate outcome, `mandateConsumption.skippedReason`), commit and confirm answer the outcome `agent_operations_suspended` with the hold left open, and opening or refreshing a session is refused with the same reason. `Verify` still returns evidence about who the agent is; with an agent policy the recommendation is `deny` with `agent_operations_suspended`. Ending sessions, revoking mandates and releasing holds keep working.
- `Reason` is required when turning the stop on (at most 256 characters, not blank; refused before sending otherwise); a blank reason is not sent when turning it off. Setting the current state again changes nothing (`changed` false). `GetEmergencyStop(ctx)` answers who changed it, when and why, with recent changes (`IdentityAgentEmergencyStopView`); policy history entries written by the stop carry `Change` `emergency_stop`.
- `RevokeAll` takes exactly one of `SubjectRef` and `IssuerID` (refused before sending otherwise). Each mandate is revoked like `Revoke`: its open holds are released (`releaseReason` `mandate_revoked`), its sessions end and its delegated mandates are revoked too. At most `IdentityAgentRevokeAllBatchLimit` (500) mandates per call. The customer reference is never logged by the SDK.

#### Delegation chains

A mandate created with `Delegation: &lunixi.IdentityAgentMandateDelegation{Allowed: true, MaxDepth: 2}` lets its agent hand a narrower mandate to another publisher's agent. You create the delegated mandate on behalf of the delegating agent, forwarding that agent's signature:

```go
raw, err := client.Identity.AgentMandates.CreateDelegation(ctx, parentMandateID, lunixi.IdentityAgentMandateDelegationRequest{
	Mandate: lunixi.IdentityAgentMandateCreateRequest{
		Subject:    lunixi.IdentityAgentMandateSubject{ID: "customer-42"},
		Agent:      lunixi.IdentityAgentMandateAgent{IssuerID: "partner-agent.example"}, // the publisher receiving the delegation
		Limits:     lunixi.IdentityAgentMandateLimits{PerTransactionMax: "10000", TotalMax: "50000", Currency: "TRY"},
		ValidUntil: time.Now().AddDate(0, 0, 7),
	},
	AgentProof:     &lunixi.IdentityAgentProof{HTTPSignature: delegatingAgentSignature}, // verified like Verify, replay-protected
	IdempotencyKey: "deleg-42-0001",
})
var child lunixi.IdentityAgentMandateDelegationView // ParentMandateID, RootMandateID, Depth, DelegatedByIssuerID, Replayed
_ = json.Unmarshal(raw, &child)
```

- The delegated mandate must fit inside its parent: same customer and currency, scope a subset, every limit at most the parent's, validity inside the parent's, depth at most `delegation.maxDepth` (1–3; the root is depth 0). Constraints you leave out (count, lists, tools, actions, windows, confirmation threshold, body rule) are inherited from the parent by the server; the money limits follow the same rule as a create (left out only for catalog actions alone). Every use of the delegated mandate also counts against every ancestor; a refusal anywhere in the chain carries `refusedByMandateId` (and reasons `parent_not_active`, `issuer_inactive`).
- A refusal is `*APIError` with `StatusCode` 400 and `Code` `IdentityAgentErrorCodeMandateDelegationRefused`; `details.field` and `details.reason` (`IdentityAgentDelegationRefusalReasons()`) say why. A delegated mandate takes no passkey `Confirmation`.
- `GetChain(ctx, mandateID)` answers the ancestors (root first) and the direct delegated mandates (`IdentityAgentMandateChainView`: ids, depth, status, publishers only). `List(ctx, IdentityAgentMandateListFilters{ParentMandateID: id})` pages through the direct delegated mandates. The receipt of a hold committed under a delegated mandate carries `Chain`; an ancestor's reservation list shows the mirror of that hold with `DelegatedFromMandateID`.

#### Mandates that move no money

When every action of a mandate moves no amount (data reads, access, settings), `Limits` may be left out (its zero value sends nothing):

```go
_, err := client.Identity.AgentMandates.Create(ctx, lunixi.IdentityAgentMandateCreateRequest{
	Subject: lunixi.IdentityAgentMandateSubject{ID: "customer-42"}, Agent: lunixi.IdentityAgentMandateAgent{IssuerID: "agent.example"},
	Actions:    []lunixi.IdentityAgentMandateAction{{Code: "account.balance_read"}, {Code: "account.transactions_read"}},
	ValidUntil: time.Now().AddDate(0, 0, 30),
})
```

- `PerTransactionMax`, `TotalMax` and `Currency` go together. Leaving them out needs `Actions` made of catalog codes only (`IdentityAgentActions()`, no `custom:` or unknown code), and then `ConfirmationAbove` and `Velocity[].MaxAmount` are refused before sending; which catalog actions carry no amount is the server's decision. Such a mandate refuses any use with an amount (`amount_not_allowed`), and its answer has `limits.perTransactionMax`, `totalMax` and `currency` null (decode `limits` into `IdentityAgentMandateLimitsView`).

#### Trust layers and agent history

"Verified" is not the same as "trusted": a verified publisher signature says who the agent is, not that it behaves well. Ask `Verify` to name the layers separately, and to add the facts your account has about the publisher:

```go
raw, err := client.Identity.Agents.Verify(ctx, lunixi.IdentityAgentVerifyRequest{
	AgentProof: proof, Surface: "mcp", IdempotencyKey: "order-42-verify",
	Include: []string{"trust", "agentHistory"},
})
var view lunixi.IdentityAgentVerifyResultView
_ = json.Unmarshal(raw, &view)
// view.Trust: Publisher (verified | unverified | failed), Session, BodyBound, UserConfirmed, History
// view.AgentHistory: FirstSeenAt, LastSeenAt, Last24h / Last30d counts, WindowCapped
```

- History is facts, not a score: first and last seen, verifications and failed proofs for the last 24 hours and 30 days (this call excluded); no customer data. It does not change the recommendation. With more than 10,000 verifications in 30 days `WindowCapped` is true and the 30-day counts are a lower bound.
- `Agents.GetIssuerHistory(ctx, "agent.example", lunixi.IdentityAgentIssuerHistoryOptions{KeyID: "agent-key-2026-01"})` answers the full facts of one publisher registered for your account (`IdentityAgentHistoryDetail`: also mandate refusals by reason, invalid confirmations, ended sessions by reason). The issuer id is percent-encoded in the path. A publisher that is not registered returns `*APIError` with `StatusCode` 404 and `Code` `IdentityAgentErrorCodeHistoryIssuerNotFound`.

#### Agent endpoint domains and the publisher directory

If your MCP or API server answers on a host that is not one of the origins of your identity publishable keys, register it as an agent endpoint domain; the agent signature's `@authority` may then be that host. Passkey origins are not affected.

```go
_, err := client.Identity.Agents.AddEndpointDomain(ctx, lunixi.IdentityAgentEndpointDomainRequest{Domain: "mcp.shop.example"})
raw, err := client.Identity.Agents.ListEndpointDomains(ctx) // IdentityAgentEndpointDomainList{Items, MaxItems}
_, err = client.Identity.Agents.RemoveEndpointDomain(ctx, domainID)

// Known agent publishers curated by Lunixi: enable one instead of registering it by hand.
raw, err = client.Identity.Agents.ListPublisherDirectory(ctx) // IdentityAgentPublisherDirectory{Items}
_, err = client.Identity.Agents.EnablePublisherDirectoryEntry(ctx, "example-agent")
_, err = client.Identity.Agents.DisablePublisherDirectoryEntry(ctx, "example-agent")
```

- A domain is a host with an optional port (`api.shop.example:8443`): no scheme, path, wildcard, user info, whitespace or IP address, at least two labels. One the server would refuse fails with `ErrConfiguration` before sending (`IdentityAgentEndpointDomainRejections()` lists the reasons). Adding a registered domain again answers `added` false. At most 50 per account: one more is `*APIError` 409 `IdentityAgentErrorCodeEndpointDomainLimitReached`.
- Enabling a directory entry is idempotent (`changed` false). A suspended entry is 409 `IdentityAgentErrorCodePublisherDirectoryEntrySuspended`; a publisher you registered by hand, 409 `IdentityAgentErrorCodePublisherDirectoryIssuerConflict`; an unknown entry, 404. When Lunixi suspends an entry, the publisher becomes inactive for every account that enabled it (no verification, mandate debits stop with `issuer_inactive`).

## Marketplace sub-dealers

`client.Marketplace` splits charges across sub-dealers and runs the sub-dealer lifecycle, commissions, payouts and the audit log.

```go
legs := []lunixi.MarketplaceSeller{{SubDealerID: "d_alice", AmountMinor: "6050"}, {SubDealerID: "d_bob", AmountMinor: "4000"}}
intent, err := client.Marketplace.CreateCheckoutIntent(ctx, intentRequest, legs, lunixi.MarketplaceMultiSellerPolicyAllOrNothing, attemptKey) // intentRequest with the order details as in Create checkout
dealer, err := client.Marketplace.CreateDealer(ctx, map[string]any{"legalName": "Acme Ltd", "dealerType": lunixi.MarketplaceDealerTypeLegalEntity})
link, err := client.Marketplace.OnboardingToken(ctx, dealerID)
onboardingURL := lunixi.MarketplaceOnboardingURL(link, "")
```

The split charges (`CreateCheckoutIntent`, `ChargeMarketplaceCard2d`, `ChargeMarketplaceCard3d`, `ChargeMarketplaceCard`) are signed and take an optional payment key (16–128 printable ASCII characters). The seller legs must add up to `amount` with positive minor-unit shares; a card charge also needs `currency`, `orderId`, `card`, `buyer` (with `ip`), `billingAddress` and at least one basket item (`shippingAddress` for a `PHYSICAL` item), each with the order details fields, and refuses `price` / `paidPrice` and a non-boolean `preauth`. Card data is sent as given and never appears in an error message; most marketplaces use the hosted `CreateCheckoutIntent`, which returns an `*APIError` when the answer carries no token. Dealer, commission, payout and audit routes are bearer-only and checked against `MarketplaceRoutes()`; money members are canonical minor-unit strings in bodies, filters and answers.

## Verify webhooks and consume them transactionally

```go
verifier, err := lunixi.NewWebhookVerifier(lunixi.WebhookConfig{
    Secrets: []string{os.Getenv("LUNIXI_WEBHOOK_SECRET")},
})
if err != nil { return err }
event, err := verifier.VerifyRequest(ctx, request)
if err != nil { return err } // return a non-2xx response

inbox, err := lunixi.NewSQLInbox(db, "lunixi_webhook_inbox", merchantScope)
if err != nil { return err }
// Apply inbox.EnsureSchema(ctx) during migrations / startup, not per request.
applied, err := inbox.Process(ctx, event, func(tx *sql.Tx) error {
    // Validate the authenticated event against your stored order and payment.
    // Apply the order transition AND any outbox rows using this same tx.
    return applyVerifiedOrderTransition(ctx, tx, event)
})
```

The signature is HMAC-SHA256 over `eventId + "." + exactTimestamp + "." + rawBody`. Verification uses constant-time comparison, checks timestamp freshness (default 5 minutes, configurable up to 15 minutes), rejects duplicate headers/JSON keys and matches the signed body ID/type against the headers. The event body must contain `type`; an unsigned type header cannot authorize a financial action. Raw bytes must reach the verifier before any JSON middleware. `Secrets` can include up to three active/previous secrets during rotation. Use a fresh delivery/replay from the dashboard for an old event; do not disable timestamp checks.

`SQLInbox` supports PostgreSQL and SQLite through `database/sql`; supply your own driver. Each merchant/integration gets a separate scope. The callback and event marker commit together. A duplicate skips the callback; a different payload reusing the ID fails closed. Callback/database failure rolls back the marker, allowing safe provider retry. Retain markers for your event replay policy; do not prune within the provider's delivery/replay horizon. External effects require a transactional outbox.

The [runnable SQLite receipt server](examples/webhook) includes actual rollback, crash/restart, duplicate, collision, concurrent replay and HTTP tests. It records verified notifications only; it does not fulfill orders. Add your order state adapter after matching all financial fields. The database contains no webhook body, card data or customer details. Place the loopback HTTP listener behind your trusted HTTPS reverse proxy.

## Examples and checks

```sh
# Main SDK and TEST checkout example
go test -race ./...
go vet ./...
go build ./...
go run ./examples/checkout

# Standalone durable receipt server; the SQLite example requires CGO/C compiler.
cd examples/webhook
go test -race ./...
go vet ./...
go run .
```

The checkout example requires `LUNIXI_BASE_URL`, `LUNIXI_KEY_ID` (TEST only), `LUNIXI_PRIVATE_KEY_PEM`, and persisted `LUNIXI_ORDER_ID` / `LUNIXI_ATTEMPT_KEY`. The receipt server requires `LUNIXI_WEBHOOK_SECRET`. Supply secrets from your shell/secret manager without committing them. `.env` files are ignored and are not loaded automatically.

```sh
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

Run that audit in both modules. CI checks Go 1.26/1.27, formatting, vet, the race detector, builds and vulnerability reachability. Tests use real TLS test servers and independently produced Node.js Ed25519/JSON/HMAC fixtures. All fixture keys/secrets are synthetic and unusable for merchant access. Tests require no merchant credentials or network payment calls.

[Security policy](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)

## Merchant-page integration example

The source example defines `RenderCheckoutHTML(token, nonce)` and `HostedCheckoutURL(paymentPageUrl)` in [presentation.go](https://github.com/Lunixi-Payment/lunixi-go/blob/main/examples/checkout/presentation.go). Copy/adapt these helpers inside your existing authorized, CSRF-protected merchant controller. The CLI defaults to `LUNIXI_CHECKOUT_MODE=embedded`; `hosted` validates the backend URL. It renders/validates internally and intentionally prints neither HTML, token nor URL. These example functions are not new SDK client methods.

Before upgrading from 0.x, follow [the migration guide](MIGRATION-1.0.md).

### Card rewards

See [Card rewards](docs/card-rewards.md) for signed balance queries, approved reward selections on direct or split payments, and allocation reporting.
