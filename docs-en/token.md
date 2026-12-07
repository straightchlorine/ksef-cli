---
title: "KSeF token and the test, demo, prod environments"
description: "How to generate a KSeF token in the taxpayer app, which permissions to select and how to pass it in the KSEF_TOKEN variable. Addresses of test, demo and prod."
---

# KSeF token

The token is generated once, by hand, in the KSeF taxpayer app (Aplikacja
Podatnika KSeF). Each environment has its own instance and its own tokens.

1. Log in to the taxpayer app of the chosen environment (addresses below).
2. Open the "Tokeny" tab and choose "Generuj token".
3. Select the `InvoiceWrite` (submitting) and `InvoiceRead` (listing and
   downloading) permissions.
4. Copy the token. The app shows it only once.

Pass the token in an environment variable:

```bash
export KSEF_TOKEN='...'
```

## How long a token works

As of 27 November 2026: the regulation on using KSeF (Dz.U. 2025 poz. 1815,
§ 13 ust. 1 pkt 1) lets a token serve for logging in until 31 December 2026,
and it had not been amended on tokens. The Ministry of Finance answers in its
FAQ that tokens stay without a time limit and that the regulation will be
amended. No amended text had been published on that date. `ksef selfcheck`
shows whether your token still logs in.

## Environments

| `env`  | API                                  | Taxpayer app                   |
|--------|--------------------------------------|--------------------------------|
| `test` | `https://api-test.ksef.mf.gov.pl/v2` | https://ap-test.ksef.mf.gov.pl |
| `demo` | `https://api-demo.ksef.mf.gov.pl/v2` | https://ap-demo.ksef.mf.gov.pl |
| `prod` | `https://api.ksef.mf.gov.pl/v2`      | https://ap.ksef.mf.gov.pl      |

The test environment is shared by all integrators, so real invoices should
not be sent there.

## When KSeF refuses the token

A refused login ends with KSeF's own words (status 450, description and details)
and a hint that fits the cause. When the details say the token is revoked
or past its validity period, the hint is to generate a new one:

```
Error: login rejected: 450 Uwierzytelnianie zakończone niepowodzeniem z powodu błędnego tokenu [Token poza okresem ważności] - the token is no longer valid - generate a new one in Aplikacja Podatnika (the Tokeny tab) and put it in KSEF_TOKEN
```

For any other cause (an inactive token, a token made for another NIP, a token
that was cut short or encrypted wrongly) the hint lists what to check:

```
Error: login rejected: 450 Uwierzytelnianie zakończone niepowodzeniem z powodu błędnego tokenu [Token nieaktywny] - check that KSEF_TOKEN holds the whole token, that it was made for NIP 1234563218 and env=test, and that it is active in Aplikacja Podatnika (the Tokeny tab)
```
