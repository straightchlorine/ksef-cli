---
title: "Token KSeF i środowiska test, demo oraz prod"
description: "Jak wygenerować token KSeF w Aplikacji Podatnika, które uprawnienia zaznaczyć i jak przekazać go w zmiennej KSEF_TOKEN. Adresy środowisk test, demo i prod."
---

# Token KSeF

Token generowany jest raz, ręcznie, w Aplikacji Podatnika KSeF. Każde środowisko
ma własną instancję i własne tokeny.

1. Zaloguj się do Aplikacji Podatnika wybranego środowiska (adresy niżej).
2. Otwórz zakładkę „Tokeny" i wybierz „Generuj token".
3. Zaznacz uprawnienia `InvoiceWrite` (wysyłka) i `InvoiceRead` (lista
   i pobieranie).
4. Skopiuj token. Aplikacja pokazuje go tylko raz.

Token przekaż w zmiennej środowiskowej:

```bash
export KSEF_TOKEN='...'
```

## Jak długo działa token

Stan na 27 listopada 2026 roku: rozporządzenie w sprawie korzystania z KSeF
(Dz.U. 2025 poz. 1815, § 13 ust. 1 pkt 1) pozwala logować się tokenem do
31 grudnia 2026 roku i nie zostało w tym zakresie zmienione. Ministerstwo
Finansów odpowiada w FAQ, że tokeny zostają bez terminu i że rozporządzenie
zostanie znowelizowane. Zmienionego tekstu tego dnia nie opublikowano.
`ksef selfcheck` pokazuje, czy twój token nadal pozwala się zalogować.

## Środowiska

| `env`  | API                                  | Aplikacja Podatnika            |
|--------|--------------------------------------|--------------------------------|
| `test` | `https://api-test.ksef.mf.gov.pl/v2` | https://ap-test.ksef.mf.gov.pl |
| `demo` | `https://api-demo.ksef.mf.gov.pl/v2` | https://ap-demo.ksef.mf.gov.pl |
| `prod` | `https://api.ksef.mf.gov.pl/v2`      | https://ap.ksef.mf.gov.pl      |

Środowisko testowe jest wspólne dla wszystkich integratorów. Nie należy więc wysyłać
tam prawdziwych faktur.

## Gdy KSeF odrzuci token

Odrzucone logowanie kończy się słowami samego KSeF (status 450, opis
i szczegóły) oraz podpowiedzią pasującą do przyczyny. Gdy szczegóły mówią, że
token jest unieważniony albo po terminie ważności, podpowiedź każe wygenerować
nowy:

```
Error: login rejected: 450 Uwierzytelnianie zakończone niepowodzeniem z powodu błędnego tokenu [Token poza okresem ważności] - the token is no longer valid - generate a new one in Aplikacja Podatnika (the Tokeny tab) and put it in KSEF_TOKEN
```

Przy każdej innej przyczynie (token nieaktywny, wystawiony dla innego NIP,
obcięty albo źle zaszyfrowany) podpowiedź wylicza, co sprawdzić:

```
Error: login rejected: 450 Uwierzytelnianie zakończone niepowodzeniem z powodu błędnego tokenu [Token nieaktywny] - check that KSEF_TOKEN holds the whole token, that it was made for NIP 1234563218 and env=test, and that it is active in Aplikacja Podatnika (the Tokeny tab)
```

Program wypisuje komunikaty błędów po angielsku.
