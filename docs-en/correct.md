---
title: "Correct an exempt invoice into an EU service"
description: "ksef correct corrects one case: an invoice sent as exempt that should have been a service to an EU business (np II). Options, refusals, output file."
---

# Correcting an exempt invoice

## `ksef correct [OPTIONS] ORIGINAL.xml KSEF_NUMBER OUT.xml`

Writes the correcting invoice (KOR) for an exempt invoice that is already in
KSeF and should be a [service to a business in another EU
country](invoify.md#a-service-to-a-business-in-another-eu-country): `np II`, the
sum in `P_13_9`, reverse charge, the buyer's EU VAT number. Items and amounts
stay, the original is shown as it was, and the total of the invoice (`P_15`) is
0. `ORIGINAL.xml` is the invoice as it was sent, and `KSEF_NUMBER` is its number
in KSeF (`ksef list` shows it).

This is the only correction the command writes so far. It is not for changing
amounts, items, dates or the details of the parties (other than the buyer's
identifier), it does not correct an invoice to zero, and it does not correct
an invoice that is not in KSeF.

The command reads no config and contacts no server. The result goes to
`OUT.xml`; `ksef send` sends it.

```bash
ksef correct invoice.xml 1234563218-20261201-ABCDEF123456-AB correction.xml
ksef send correction.xml
```

The first line goes to standard output, the rest of the summary to standard
error:

```
[  OK  ] wrote correction.xml
  fixes:   FV/2026/11/1, issued 2026-12-01, KSeF 1234563218-20261201-ABCDEF123456-AB
  writes:  FV/2026/11/1-KOR, issued 2026-12-12
  changes: zw to np II (art. 100 ust. 1 pkt 4), the sum 1000.00 EUR from P_13_7 to P_13_9, reverse charge (P_18), P_19N: no exempt supply
  amounts: unchanged, P_15 0.00
  period:  the correction is dated in the period of the original invoice, 2026-12-01 (TypKorekty 1), not in that of today
Review it, then: ksef send correction.xml
```

`ksef send` shows the items of the correction as `before` (the item as it was)
and `after`.

The KSeF number has to be of the form `1234567890-12345678-123456789012-12`,
and its first ten digits are the NIP of the seller of the original.

### Options

| Option                 | Meaning                                                 |
|------------------------|---------------------------------------------------------|
| `--buyer-vat CC123...` | The buyer's EU VAT number, from the country of the      |
|                        | buyer's address. Required when the original             |
|                        | identifies the buyer by another identifier or by none.  |
| `--date DATE`          | Issue date of the correction, not after today. Default: |
|                        | today. An earlier date makes KSeF record it as Offline. |
| `--number NUMBER`      | Number of the correction. Default: the original's       |
|                        | number and `-KOR`.                                      |
| `--reason TEXT`        | Reason for the correction. Default: a text that says    |
|                        | what the correction changes; `""` leaves it out.        |
| `--yes`, `-y`          | Answers yes to the question before replacing a          |
|                        | differing `OUT.xml`.                                    |

The default reason is a Polish text: a correction of the marking, a service
supplied outside the country (art. 28b), reverse charge. When the correction
changes the buyer, a note about the buyer's data (EU VAT number) is added, and
when the original gave the price and the value as gross, a note that the amounts
are net, in `P_9A` and `P_11`.

### What the correction changes

The seller, the items, the amounts, the date of sale (`P_6`) or the period of
sale (`OkresFa`) and the exchange rate stay as in the original, and so does the
buyer unless `--buyer-vat` changes its identifier (see [The buyer](#the-buyer)).
When the original has neither `P_6` nor `OkresFa`, the correction writes `P_6`
with the day the original was issued: without `P_6` the date of sale is the
document's own issue date, and the correction is issued on another day. What
changes:

| Element              | Original                       | Correction                                       |
|----------------------|--------------------------------|--------------------------------------------------|
| `Podmiot1`           | no prefix                      | `PrefiksPodatnika` `PL`                          |
| `Podmiot2`           | `KodKraju` and `NrID`, or      | `KodUE` and `NrVatUE` (only with a new buyer     |
|                      | `BrakID`                       | identifier)                                      |
| `IDNabywcy`          | none                           | `1` in `Podmiot2` and `Podmiot2K` (only with a   |
|                      |                                | new buyer identifier)                            |
| `Podmiot2K`          | none                           | the buyer as it was (only with a new buyer       |
|                      |                                | identifier)                                      |
| `P_1`                | date of the original           | today, or `--date`                               |
| `P_2`                | number of the original         | that number and `-KOR`, or `--number`            |
| `P_13_7`             | net sum                        | the same sum with a minus sign                   |
| `P_13_9`             | none                           | the net sum                                      |
| `P_15`               | the sum                        | `0.00`                                           |
| `Adnotacje`, `P_18`  | `2`                            | `1`                                              |
| `Zwolnienie`         | `P_19` and `P_19A`             | `P_19N` = `1`                                    |
| `RodzajFaktury`      | `VAT`                          | `KOR`                                            |
| `PrzyczynaKorekty`   | none                           | the reason, unless `--reason ""`                 |
| `TypKorekty`         | none                           | `1`                                              |
| `DaneFaKorygowanej`  | none                           | `DataWystFaKorygowanej`, `NrFaKorygowanej`,      |
|                      |                                | `NrKSeF` = `1` and `NrKSeFFaKorygowanej`         |
| `FaWiersz`           | an item once, `zw`             | an item twice under the same `NrWierszaFa`:      |
|                      |                                | first as it was (`zw`, `StanPrzed` = `1`), then  |
|                      |                                | with `np II`                                     |

`TypKorekty` `1` means that the correction takes effect on the date of the
original; the command says so in the summary (`period`). The correction does
not repeat the original's payment details and transaction terms; the summary
says so in a `not repeated` line.

### The buyer

The buyer has to have an EU VAT number. When the original already has one,
`--buyer-vat` is not needed, and if you give it, it has to be the same number.
When the original names the buyer by another identifier (`--buyer-id` in
`convert`) or by none, give the number in `--buyer-vat`, e.g. `DE123456789`.
Spaces and the case do not matter, and the prefix has to be the one of the
country of the buyer's address (the Greek `EL` fits the country `GR`). The
Greek number may be typed with `EL` or `GR`; it is written with `EL`. The
correction then names the buyer by its EU VAT number and keeps the former
identifier in `Podmiot2K`, linked to the new one by `IDNabywcy`. The summary
says what changed:

```
  buyer:   id HRB 12345 to EU VAT DE123456789
```

For a buyer with no identifier the line reads `no id to EU VAT DE123456789`.

A correction cannot change a buyer named by a Polish NIP. The command refuses:

```
Error: the original names the buyer by NIP 2222222222; a buyer NIP cannot be changed by a correction - correct the invoice to zero and issue a new one
```

A missing `--buyer-vat` is an error with exit code 2:

```
Error: the original does not name the buyer by an EU VAT number - give it with --buyer-vat, such as DE123456789 (usage: ksef correct [OPTIONS] ORIGINAL.xml KSEF_NUMBER OUT.xml)
```

### Date and number

Without `--date` the correction is dated today (the date in Poland) and has the
original's number plus `-KOR`.

- **An earlier date.** The file is written, and `ksef correct` warns that KSeF
  will record the invoice as Offline with this date as its issue date. It is
  the same warning as in `send`; see [The invoice date](commands.md#the-invoice-date).

  ```
  [ WARN ] the invoice is dated 2026-12-05 and sent 2026-12-12: KSeF will record it as Offline with 2026-12-05 as its issue date; an invoice dated earlier has to reach KSeF by the next working day after the day it was issued (art. 106nda ust. 2 of the VAT act)
  ```

- **A later date.** An error, no file is written:

  ```
  Error: --date 2026-12-20 is after today, 2026-12-12: KSeF rejects an invoice dated later than the day it arrives
  ```

- **A date before the original's.** An error, no file is written:

  ```
  Error: the correction is dated 2026-11-20, before the invoice it corrects, 2026-12-01
  ```

`--date` is written YYYY-MM-DD. The number and the reason may be at most 256
characters.

The correction must not have the original's number: `--number` with the
original's number fails with an error ("a correction needs a number of its
own").

### What the command refuses

A refusal leaves no file, and the message names the reason, often an element of
the invoice. The exit code is 1; it is 2 for usage errors: a wrong number of
arguments, a KSeF number of another seller, and every refusal of `--buyer-vat`.

- **Arguments.** Any number of arguments other than three; a number that is
  not a KSeF number; a KSeF number of a different seller than the original's;
  an `OUT.xml` that is the same file as `ORIGINAL.xml`.
- **An invoice with nothing to correct.** An invoice that already is an EU
  service (`np II`): "there is nothing to correct". An invoice other than
  FA(3), other than a basic one (`VAT`), with no items, with an item of a rate
  other than `zw`, with reverse charge in `P_18`.
- **An invoice with an element the correction would drop.** The rule: the
  command refuses an original with any element the correction does not carry
  over, and names it with the element it is in, for example "FaWiersz has
  Indeks, which the correction would drop". Examples: an index, GTIN or PKWiU
  of an item, an EORI number, a WZ, the margin scheme. It also refuses, among
  others, `Podmiot3`, `TP`, `AdresKoresp`, the buyer's `NrKlienta`, `P_6A`,
  `UU_ID`, `GTU` or `Procedura` of an item, `KRS`, `BDO` or `PelnaNazwa` in the
  registers of the footer; more than one `Informacje` or `Rejestry` of the
  footer or `DaneKontaktowe` of a party; `P_16`, `P_17`, `P_18A` or `P_23` other
  than `2`; the buyer's `JST` or `GV` other than `2`; item numbers other than 1
  to n in order. The exception: payment details and terms of the transaction
  are accepted, but not repeated.
- **An invoice whose amount the correction would change.** The value of an
  item that is not quantity times price; an item that has both net and gross
  fields (`P_9A` with `P_9B`, or `P_11` with `P_11A`); `P_13_7` or `P_15` other
  than the sum of the items; an item with no quantity, price or value; items
  with different exchange rates.
- **The buyer.** A Polish NIP for the buyer; a buyer identifier from a country
  other than the one in the buyer's address; a `--buyer-vat` that is not an EU
  VAT number, is from a country other than the one in the buyer's address, or
  differs from the number the original already has.
- **Date and number.** As above.

### The output file

- `OUT.xml` must not be the same file as `ORIGINAL.xml`, even under another name
  (a symbolic link, a path with `./`).
- When `OUT.upo.xml` is next to `OUT.xml`, the file was already sent, and the
  command refuses, with `--yes` too: "was already sent". Name another file.
- When `OUT.xml` exists and is the same correction, it stays as it is, and the
  command says so in one `[ INFO ]` line. The comparison leaves out the time in
  `DataWytworzeniaFa`. Without `--date` the correction is dated today, so the
  same correction on another day is already a different one.
- When `OUT.xml` exists and differs, the command asks on standard error, and the
  default answer is no:

  ```
  correction.xml exists and differs from this correction; if it was sent, keep it (ksef status). Replace it? [y/N]
  ```

  `--yes` (or `-y`) answers yes. On `n`, or just Enter, the command exits with
  code 1 and says "correction.xml left as it was; nothing corrected or sent".
  When stdin is /dev/null or ends with no answer (cron, a closed pipe), it
  refuses with exit code 2 and writes nothing: run it on a terminal, pipe an
  answer (`echo y | ksef correct ...`) or pass `--yes`.

The program does not decide whether a given sale is a service under art. 28b
and art. 100 ust. 1 pkt 4. The place of supply, the buyer's status as a
taxpayer and the VAT-UE registration are for you and your accountant to
check.

Review the resulting XML before submitting it. The issuer is responsible for
the content of the invoice.
