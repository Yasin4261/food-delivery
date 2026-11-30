# Security Policy

## Supported versions

Only the latest release line receives security fixes.

| Version | Supported |
|---|---|
| latest `v4.x` tag | ✅ |
| anything older | ❌ upgrade first |

## Reporting a vulnerability

**Please do not open a public issue for security problems.**

- Preferred: [GitHub private vulnerability reporting](https://github.com/Yasin4261/food-delivery/security/advisories/new) on this repository.
- Alternatively, email the maintainer: `yasin01ysn@gmail.com` with subject `SECURITY: food-delivery`.

Include what you can: affected endpoint/component, reproduction steps, impact, and a suggested fix if you have one. You will get an acknowledgement within **72 hours**. Please give us a reasonable window to ship a fix before any public disclosure.

## Scope

In scope: the Go API (`internal/`, `cmd/`), the Vue SPA (`web/`), the deployment configuration (`docker-compose*.yml`, `deploy/`), and CI workflows.

Out of scope: denial-of-service by volume alone, reports requiring a compromised host, and vulnerabilities exclusively in third-party dependencies without a demonstrated impact here (still welcome as a heads-up).

## Security posture (summary)

The full OWASP Top 10 mapping and the **binding policies for new code** live in [CLAUDE.md §10](CLAUDE.md#10-security-policy-owasp-top-10-analysis). Highlights:

- Passwords bcrypt-hashed; reset tokens stored only as SHA-256 and consumed in the password update transaction. JWTs (HS256) are checked against the active account and its session version. Logout revokes the current token via the denylist. With Redis enabled, authenticated requests and logout fail when revocation state is unavailable.
- Role guards at the router plus **per-resource ownership checks in the service layer** (chefs own their menus, customers their orders, chat is participant-only — admins can access support threads but never a customer↔chef thread); the `admin` role cannot be self-assigned.
- SQL exists only in `internal/repository/` and only with parameterized placeholders.
- Per-IP rate limiting on auth endpoints, the payment callback, and the password-bearing authenticated endpoints (change-password, delete-account); enumeration-safe responses (forgot-password is silent for unknown emails).
- Card data never touches this codebase: payments go through iyzico hosted checkout with server-to-server verification; refunds are gateway-driven. Saved cards (#67) store **only** the gateway tokens (`cardUserKey`/`cardToken`) and masked digits — never a PAN or CVC — and are owner-scoped.
- Config fails fast on missing/placeholder secrets outside development; no secrets in the repo.
- Structured request logs record route templates. Client IP attribution trusts forwarding headers only from configured proxies.

Queued payment credential removal persists across restarts and retries provider failures. The queue stores only gateway identifiers and deletes those identifiers after the provider confirms removal. Photo uploads enforce decoding dimensions and a pixel budget.

## Keeping this document current

Any change touching authentication, authorization, payments, file handling, or new dependencies must update this file and CLAUDE.md §10 in the same pull request when the posture changes (see CONTRIBUTING.md).
