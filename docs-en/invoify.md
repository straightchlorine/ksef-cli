---
title: "Convert an Invoify invoice to FA(3) XML for KSeF"
description: "ksef convert turns an Invoify JSON or XML export into an FA(3) invoice: VAT-exempt, or with a rate of 23, 8 or 5%. Custom fields, options and the NBP mid rate."
---

# Invoices from Invoify

## `ksef convert [OPTIONS] INVOICE [OUT.xml]`

Converts an [Invoify](https://github.com/al1abb/invoify) export (JSON or
XML) into an FA(3) invoice. The result goes to standard output or to the
given file. The invoice is VAT-exempt (art. 113) unless Invoify has a percentage
tax of 23, 8 or 5. Invoices with a discount or a shipping cost are refused.
When standard output is redirected, it holds the XML alone; a terminal on
standard error still gets the `[  OK  ]` line and the summary.

```bash
ksef convert invoice.json invoice.xml
ksef send invoice.xml
```

Invoify has no fields for tax ids, so `convert` reads them from custom
inputs. A UTF-8 byte-order mark at the start of the file is accepted:

| Party    | Field      | Meaning                                           |
|----------|------------|---------------------------------------------------|
| sender   | `NIP`      | The seller's NIP. Required.                       |
| sender   | `REGON`    | REGON, placed in the footer.                      |
| sender   | `SWIFT`    | SWIFT code of the account (also as `BIC`).        |
| receiver | `NIP`      | The buyer's Polish NIP.                           |
| receiver | `VAT`      | EU VAT number with a country prefix, `DE123...`.  |
| receiver | `NrID`     | Another foreign identifier.                       |
| receiver | `KodKraju` | The buyer's two-letter country code.              |

The `VAT` field may also be called `NrVatUE`, `VAT UE`, `VAT-UE` or `VAT ID`; the case of the name does not matter. With no
identifier at all, the buyer is marked as an entity without one. The
buyer's country is a two-letter code (`DE`) or a name in Polish or English
(`Niemcy`, `Germany`). The code has to be on the schema's list of countries
(`TKodKraju`): `UK` and `XX` are refused, and `EL`, the VAT prefix of Greece,
is written as `GR`. The currency code has to be on the schema's list too
(`TKodWaluty`).

A NIP is checked: 10 digits, the check digit and the schema's pattern (no `0`
first, and not `00` after the first digit). A foreign number typed into
the `NIP` field is refused. A VAT number from outside the EU (e.g. `GB...`)
goes onto the invoice as another foreign identifier. A Greek VAT number may be
typed with `GR` (the country code) or `EL`; it goes onto the invoice as `EL`,
the prefix KSeF takes for Greece. A VAT number that starts with `PL` is taken as
a Polish NIP and written as one.

`convert` checks the text against the limits of the FA(3) schema and refuses an
invoice KSeF would reject, naming the field and the limit. Except in the footer
and the other identifier, runs of white space count as one character. The
limits, in characters:

- 512: names, address lines and item names (an item name may not be blank).
- 256: invoice number, order number, place of issue, exemption basis, unit,
  bank name and account description.
- 255: email address, which needs an `@`.
- 50: the buyer's other identifier (`NrID`).
- 16: phone number, after everything but digits and `+` is removed. A longer one
  is refused, not cut.
- 10 to 34: account number.
- 3500: the footer.
- The SWIFT code is 8 or 11 capital letters and digits, and REGON is 9 or 14
  digits.
- Dates: the invoice date and the sale date lie between 2006-01-01 and
  2050-01-01 (the schema's `TDataT`), the due date and the paid date between
  2016-07-01 and 2050-01-01 (`TData`).
- An amount has at most 16 digits before the decimal point; an invoice that
  comes to more is refused.

Also carried over from the Invoify invoice: item descriptions, payment
terms, the order number and every other custom field. They go onto the invoice
as additional descriptions (key and value pairs), and the order number into
the transaction terms. `additionalNotes` goes to the footer. The bank name and
the account name are carried over with the account number. The country code is
read from a `KodKraju` custom field first, and from the country field after it.

Without `--sale-date` no sale date is written on the invoice. For a
foreign-currency invoice the rate is then NBP's from the last table before the
earlier of the invoice date and the paid date, and `convert` warns about it (see
Warnings). The payment form is
`transfer` when the invoice has a bank account, unless `--payment` says
otherwise. `--unit ""` writes the lines without a unit.

### An invoice with VAT

When the Invoify invoice has a percentage tax of 23, 8 or 5, `convert` writes
an invoice with VAT. Item prices are then net prices, the tax is computed on
the net sum, and the Invoify invoice total is the gross amount.

- One rate for the whole invoice.
- PLN invoices only.
- Tax given as an amount, another rate, or the `--exemption` option end with
  an error.

Options go before the files. They cover values Invoify has no fields for:

| Option               | Meaning                                                  |
|----------------------|----------------------------------------------------------|
| `--sale-date DATE`   | Sale date, when it differs from the invoice date.        |
|                      | `prev-month-end`: the last day of the previous month.    |
| `--paid`             | Marks the invoice as paid today.                         |
| `--paid-date DATE`   | Marks the invoice as paid on the given day, not after    |
|                      | today. A warning when it is after the invoice date.      |
| `--due-date DATE`    | Payment due date, instead of the invoice's.              |
| `--place TEXT`       | Place of issue.                                          |
| `--send`             | After converting, asks and then submits to KSeF. `OUT.xml` |
|                      | defaults to the invoice's name with `.xml`.              |
| `--yes`, `-y`        | Answers yes to the question before a differing `OUT.xml` |
|                      | is replaced. Not to "Send it to KSeF?".                  |
| `--payment FORM`     | Payment form: `cash`, `card`, `transfer`, `mobile`,      |
|                      | `cheque`, `credit` or `voucher`.                         |
| `--rate RATE`        | Exchange rate, instead of NBP's. Not with `--rate-date`. |
| `--rate-date DATE`   | NBP's mid rate for that day, or the last one before it.  |
| `--buyer-country XX` | The buyer's country code (from the schema's list), when  |
|                      | the name is not known.                                   |
| `--buyer-id TEXT`    | The buyer's foreign identifier. Replaces the NIP or VAT  |
|                      | number of the draft.                                     |
| `--unit TEXT`        | Unit of measure of the lines that have none. Defaults to |
|                      | `m-c` (month); `""` for none.                            |
| `--exemption TEXT`   | Legal basis of the exemption. Defaults to art. 113 ust. 1. |
| `--eu-service`       | A service to an EU business, outside Polish VAT. Needs   |
|                      | the buyer's EU VAT number; not with `--exemption` or VAT. |

A foreign-currency invoice gets NBP's mid rate (table A, public API) from
the last table before the earliest of the sale date, the invoice date and the
paid date (art. 11a ust. 1 with art. 14 ust. 1c of the PIT act: the revenue day
of a service is the earliest of those). `--rate-date` picks another day (the
table of that day, or the last one before it) and `--rate` gives the rate
directly. The two exclude each other: given together, in the command line or
both in `convert_options`, they end with an error. A rate that NBP's answer does
not give as a positive number is refused too, with the advice to pass `--rate`.

When the rate comes from NBP, `convert` prints one line on stderr, after the
invoice has passed its checks and before the summary:

```
[ INFO ] NBP EUR rate 4.3955 (table 044/A/NBP/2026, 2026-02-27)
```

It says nothing for a rate that was typed with `--rate`.

A service with settlement periods has another revenue day. Pass `--rate-date`
with the day before it.

An example of a euro invoice for a customer in Germany:

```bash
ksef convert --sale-date 2026-10-31 invoice.json invoice.xml
```

### Warnings

`convert` prints a `[ WARN ]` line on stderr, after the summary, where the
invoice is valid but probably not what you meant. The XML on standard output
is the same.

A foreign-currency invoice converted without `--sale-date`, `--rate` and
`--rate-date`: the rate is the last table before the invoice date (before the
paid date, when that comes first). That is the right day only when the service
was finished on the invoice date or later.

```
[ WARN ] no --sale-date: the rate is NBP's table up to 2026-11-16, the working day before the invoice date; a service finished earlier needs --sale-date
```

A paid date after the invoice date, from `--paid-date` or from `--paid` on a
later day. The paid mark (`Zaplacono`) is for an invoice paid by the time it
is issued; the schema defines `DataZaplaty` as the date of payment, "Data
zapłaty, jeśli do wystawienia faktury płatność została dokonana" (the payment
date, if payment was made by the time the invoice is issued).

```
[ WARN ] paid on 2026-12-01, after the invoice date 2026-11-15: the paid mark (Zaplacono) is for an invoice that was already paid when it was issued, and the schema defines the payment date that way
```

A paid date after today is an error:

```
Error: old.json: paid date 2026-12-05 is after today, 2026-12-01
```

Some drafts are refused, not warned about. A value in a number field that is no
number (`"two"`, `"NaN"`, `"1 000"`) ends with an error that names the field
and the text:

```
Error: invoice.json: items[1].quantity: "two" is not a number
```

A draft with no total, or a total of 0: the sum of the lines is then not
checked against one.

```
[ WARN ] the draft has no total; the sum of the lines was not checked against one
```

`--buyer-id` on a draft that already has a NIP or a VAT number for the buyer:
the option replaces it.

```
[ WARN ] --buyer-id replaces the buyer's VAT number DE450511115 from the draft
```

An invoice without VAT, not written as an EU service, to a buyer with an EU VAT
number (not `PL` and not `XI`). See "A service to a business in another EU
country" below.

```
[ WARN ] the buyer has an EU VAT number: a service to a business in another EU country is supplied where the buyer is (art. 28b ustawy o VAT) and is outside Polish VAT; --eu-service writes that invoice (np II, odwrotne obciążenie)
```

The `not set` line also names the buyer's tax identifier when the invoice has
none (`buyer tax id (--buyer-id)`): the invoice then marks the buyer as an
entity without one.

### Convert and submit in one command

```bash
ksef convert --send invoice.json
```

`convert --send` writes the invoice as `invoice.xml` next to the source file,
shows its summary and asks whether to submit it. It submits only on the
answer `y` or `yes`. Any other answer, such as `n`, prints "Not sent" with the
command that sends the file later, and ends with exit code 0. No answer, for
example in a script, ends with an error and the invoice is not submitted. The
question goes to stderr.

When `nip` is set in `ksef.conf`, the seller's NIP on the invoice has to be the
same. If it is not, `convert --send` refuses before the question and before any
request to KSeF.

Before writing anything, `convert --send` compares the invoice date with
today, as `send` does. An invoice dated after today ends with an error: no file
is written and nothing is submitted. An invoice dated earlier gets the
same `[ WARN ]` as in `send`, before the question.

`convert` does not overwrite the file of an invoice that already has a UPO:
when `OUT.upo.xml` exists, it refuses, with or without `--send`. It refuses an
`OUT.xml` that is the same file as `INVOICE`, under another name too (a
symlink, a path with `./`).

When `OUT.xml` exists and the draft has not changed since, `convert` leaves the
file as it is and says so in one `[ INFO ]` line. The two versions differ only
in the time the program writes into `DataWytworzeniaFa`, and that is not
compared. So after a `convert --send` that ended uncertain, the same command
sends the same bytes, and KSeF's duplicate answer brings the UPO.

When `OUT.xml` exists and differs from the new conversion, `convert` asks
before it replaces the file. The question goes to stderr and the default is no:

```
invoice.xml exists and differs from this conversion; if it was sent, keep it (ksef status). Replace it? [y/N]
```

- `--yes` (or `-y`) answers yes to this question. It does not answer "Send it
  to KSeF?"; that one is always asked.
- On `n`, or just Enter, `convert` exits with code 1 and says "invoice.xml left
  as it was; nothing converted or sent". The file stays as it is.
- Without a terminal to ask on (standard input is `/dev/null`, as in cron), it
  refuses with exit code 2 and writes nothing. Run it on a terminal or pass
  `--yes`. A pipe can answer: `echo y | ksef convert ...`.

Options you use regularly can be written once in `ksef.conf`. The command line
always wins, also with a value that switches an option off: `--paid=false`
cancels a `--paid` from `ksef.conf`. `--rate` or `--rate-date` on the command
line replaces both of them from `ksef.conf`, and so does `--paid` or
`--paid-date`. Put values with a space in quotes, e.g. `--place "Nowy Sącz"`:

```
convert_options=--sale-date prev-month-end --paid
```

`--send`, `--yes` and `-y` are for one run, not a default: in
`convert_options` they end with an error. An option that is right for one
invoice only (`--buyer-id`, `--due-date`, `--exemption`, `--place`, `--rate`,
`--paid-date` and a `--sale-date` with a date) gives a warning there, because
it applies to every draft. `--sale-date prev-month-end` does not.

```
[ WARN ] convert_options sets --due-date, --place, which applies to every invoice converted - give per-invoice options on the command line
```

After converting, `convert` shows a summary of the invoice: number, dates,
parties, items, total with the rate, and payment. The `extra` line names the
additional descriptions, and `not set` names optional values that were left
out.

### A service to a business in another EU country

`--eu-service` writes the invoice of a service supplied to a business in
another EU member state, taxed there and settled by the buyer: outside Polish
VAT under art. 28b and art. 100 ust. 1 pkt 4 ustawy o VAT. Without the option,
`convert` can write such an invoice only as exempt, and an exempt invoice to a
buyer with an EU VAT number (not `PL`, not `XI`) gets a warning that points
here:

```
[ WARN ] the buyer has an EU VAT number: a service to a business in another EU country is supplied where the buyer is (art. 28b ustawy o VAT) and is outside Polish VAT; --eu-service writes that invoice (np II, odwrotne obciążenie)
```

Under art. 28b the place of supply of a service to a business is where the
buyer is established, so the sale is outside Polish VAT, not exempt under
art. 113.

```bash
ksef convert --eu-service --sale-date 2026-11-30 invoice.json invoice.xml
```

Compared with an exempt invoice, the option changes:

| Element                  | Exempt invoice          | With `--eu-service`        |
|--------------------------|-------------------------|----------------------------|
| `Podmiot1`               | no prefix               | `PrefiksPodatnika` `PL`    |
| net total                | `P_13_7`                | `P_13_9`                   |
| `P_12` of every line     | `zw`                    | `np II`                    |
| `Adnotacje`, `P_18`      | `2`                     | `1`                        |
| `Zwolnienie`             | `P_19` and `P_19A`      | `P_19N` = `1`              |

The lines of every invoice, exempt ones too, carry the net unit price and the
net value (`P_9A`, `P_11`), as with VAT. `P_9B` and `P_11A` are only for the
gross method of art. 106e ust. 7 and 8, which computes the tax from the gross
value; `convert` does not use it. An EU service needs the net figures because
an invoice under art. 106a pkt 2 lit. a may leave out only the data of art.
106e ust. 1 pkt 10 and 12 to 14 (ust. 5 pkt 1), not the net price (pkt 9) or the
net value (pkt 11). The buyer is written with `KodUE` and `NrVatUE`. Everything
else is as for an invoice without VAT. The summary shows the difference in one
line:

```
[  OK  ] wrote invoice.xml
  invoice: FV/2026/11/1, issued 2026-12-01, sale 2026-11-30
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE450511115
  item:    Consulting, 10 m-c x 100.00
  total:   1000.00 EUR at 4.2
  VAT:     np II, outside Polish VAT (art. 100 ust. 1 pkt 4), reverse charge
  not set: paid (--paid)
```

The provisions behind it:

- The invoice carries the words "odwrotne obciążenie" (art. 106e ust. 1
  pkt 18), the seller's number with the `PL` prefix and the buyer's EU VAT
  number (pkt 24).
- The seller has to be registered as a VAT-UE taxpayer (art. 97 ust. 3 pkt 2),
  also when exempt under art. 113. The Ministry of Finance's FA(3) brochure
  ties `PrefiksPodatnika` to art. 97 ust. 10 pkt 2 and 3.

`convert` refuses the option, naming the reason, when the buyer has no EU VAT
number (a Polish NIP, a number from outside the EU and the `--buyer-id` option
all count as none), together with `--exemption` and for an invoice with VAT.
It also refuses a buyer whose VAT number starts with `XI` (Northern Ireland):
that prefix is valid for goods only, and a service to a business there is not
an art. 100 ust. 1 pkt 4 service.

The program does not decide whether a given sale is such a service. The place
of supply, the buyer's status as a taxpayer and your VAT-UE registration are
for you and your accountant to check.

Review the resulting XML before submitting it. The issuer is responsible
for the content of the invoice.

An exempt invoice that is already in KSeF and should be such a service is
turned into one by a correcting invoice; see
[Correcting an exempt invoice](correct.md).
