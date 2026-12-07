---
title: "The init, selfcheck, send, list and pull commands"
description: "The ksef commands: init, selfcheck, config, send, status, list, pull and version. What they print, when send refuses to submit, Offline mode in the list, exit codes."
---

# Commands

## `ksef init [test|demo|prod]`

Creates the config file with mode 0600 (readable by its owner only), with an
empty `ksef_token=`. The environment is `test`, `demo` or `prod`; without an
argument it is `test`. `init` does not overwrite an existing file: it says the
file exists and leaves it alone. If `KSEF_TOKEN` is set and contains a NIP,
`init` writes it into the file. More than one argument is a usage error.

## `ksef selfcheck`

Checks encryption on this machine, fetches KSeF's public key and, when a
token is set, logs in. The key is fetched from KSeF each time, never taken from
the cache, so the line below says what KSeF publishes now.

```
[  OK  ] AES-256-CBC round-trip
[  OK  ] RSA-OAEP-SHA256 round-trip
[  OK  ] RSA-OAEP against KSeF's live published public key (env=test)
[  OK  ] KSeF login (env=test, nip=1234563218)
```

- Without a token the last line is `[ SKIP ] KSeF login - no token configured`.
- When KSeF cannot be reached, the check prints `[ WARN ] could not fetch KSeF's
  public key` with the reason and ends there. Both cases exit with code 0. This
  is the only warning.
- Any other problem with the key (no currently valid certificate, a key that
  does not encrypt) is an error and exits with code 1.
- With a token, `selfcheck` logs in and needs `nip` too. A refused login is an
  error.
- `selfcheck`, `config` and `version` take no arguments; one given is a usage
  error (exit code 2).

## `ksef config`

Prints the settings the program would use, one `key=value` per line, and
nothing else. Other programs read this instead of parsing `ksef.conf`.

```
config=/home/jan/.config/ksef.conf
env=test
nip=1234563218
ksef_token=unset
cache_dir=/home/jan/.cache/ksef
convert_options=--sale-date prev-month-end --paid
```

The format is fixed: these six lines in this order, exit code 0. `config`
takes no arguments.

- `config` is the file that was read, empty when there is none.
- `env` is `test`, `demo` or `prod`.
- `nip` and `convert_options` are empty when unset. `cache_dir` is shown with
  the default applied.
- `ksef_token` is `set` or `unset`, never the token. It is `set` also when the
  token comes from `KSEF_TOKEN`.

An invalid file ends with the error described in [Configuration](configuration.md)
and exit code 1, with nothing on standard output.

## `ksef send FILE.xml`

Submits one invoice and waits up to about a minute until KSeF accepts it.

```
Sending invoice.xml to KSeF (env=test)...
[  OK  ] accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  session: 20260201-SO-0123456789-0123456789-AB
  UPO:     invoice.upo.xml
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
```

- A file that is not an FA invoice is refused before connecting to KSeF.
- The form code (e.g. `FA (3)`, `1-0E`) comes from the invoice itself.
- The UPO is saved next to the invoice as `INVOICE.upo.xml`.
- `ksef status` takes the session number from this output.
- If the UPO file already exists, `send` refuses to submit, before it looks at
  the invoice date: "invoice.upo.xml exists - this invoice looks already sent".
  `convert` and `convert --send` refuse an `OUT.xml` with a UPO beside it too.
The UPO file is written
  whole or not at all: when the write fails, `send` removes it.
- The seller NIP of the invoice has to be the `nip` of the config (when `nip`
  is set). If it is not, `send` refuses before any request to KSeF, and
  `convert --send` before it asks:

  ```
  Error: invoice.xml: the invoice's seller NIP NIP_ON_INVOICE is not the NIP of the config, NIP_IN_CONFIG; KSeF would refuse it
  ```
- Before connecting to KSeF, `send` compares the invoice date (`P_1`) with
  today, by the day in Poland. KSeF takes the issue date from `P_1` only.
- When KSeF does not answer a login, every command tries up to three times.
- When KSeF answers 429 (too many requests) and asks to wait up to 60 seconds
  (the `Retry-After` header), every command waits that long and repeats the
  request once. A longer wait, none given, or a second 429 ends with an error
  that says what KSeF asks.

### The invoice date

An invoice dated later than the day KSeF receives it is rejected, so `send`
does not submit it and ends with an error. An invoice dated earlier reaches
KSeF as Offline, so `send` submits it and warns on stderr. An invoice dated
today prints nothing.

```
Error: invoice.xml: the invoice is dated 2026-02-10, after today, 2026-02-03, and KSeF rejects an invoice dated later than the day it arrives - nothing was sent
```

```
[ WARN ] the invoice is dated 2026-02-01 and sent 2026-02-03: KSeF will record it as Offline with 2026-02-01 as its issue date; an invoice dated earlier has to reach KSeF by the next working day after the day it was issued (art. 106nda ust. 2 of the VAT act)
```

An invoice issued earlier has to reach KSeF by the next working day after its
date (art. 106nda ust. 2 ustawy o VAT). The warning appears whenever the date
is earlier; `send` does not count working days.

### How `send` ends

Exit code 0 and a UPO file next to the invoice mean the invoice is in KSeF and
receipted. Every other outcome exits with code 1.

- **Sent.** KSeF accepted the invoice and the UPO is saved. The output is
  the one shown above.
- **Already in KSeF.** When the same seller already has an invoice of the same
  type and number (`P_2`) in KSeF, KSeF answers "Duplikat faktury" (status 440)
  and gives the KSeF number of the original and the session that took it.
  `send` then fetches the original's UPO and compares the document hash
  stored in it (`SkrotDokumentu`) with the hash of the file. If one document
  of the UPO carries both the original's KSeF number and the hash, it saves
  the UPO and exits with code 0: nothing was submitted a second time.
- **Other content under the same number.** When no document carries both, `send` ends
  with an error: KSeF already holds an invoice with that number, but with other
  content than the file, nothing was sent, and `ksef pull KSEF_NUMBER` shows
  what KSeF holds. No UPO is saved.
- **Duplicate without a receipt.** When the original's UPO cannot be fetched,
  the error says that KSeF holds an invoice with this number (and its
  session), that it is not confirmed that it is this file, and gives the
  command `ksef status SESSION FILE.upo.xml`.
- **Duplicate that names no original.** When KSeF reports a duplicate without
  naming the invoice or the session of the original, there is no receipt to
  fetch. The error says the invoice must not be sent again and gives
  `ksef status SESSION`, so that you can look at the session.
- **Accepted, but no UPO.** KSeF accepted the invoice, but the UPO could not be
  fetched or saved, or what KSeF returned is not a receipt for this file under
  this KSeF number (an empty answer, a web page, a receipt for other content). `send` prints that the invoice is accepted, with the KSeF
  number, the session and the verification link, and then ends with an error
  with two ways to get the receipt: fetch it later with
  `ksef status SESSION FILE.upo.xml`, or send the same file again. KSeF
  answers it as a duplicate and the receipt is saved then.
- **May have reached KSeF.** If the connection drops at the moment of
  submission, or KSeF answers with a server error (5xx), the invoice may have
  been accepted. The error contains the words "the invoice may have reached
  KSeF" and the command `ksef status SESSION`. Check that session before
  submitting the invoice again.
- **Same command again.** After a send that ended uncertain (exit code 1, the XML
  written, no UPO), running the same `ksef convert --send` command again sends
  the same file: when the draft has not changed, `convert` keeps the existing
  XML byte for byte. KSeF's duplicate answer then brings the UPO.
- **No verdict yet.** If KSeF does not finish within a minute, or the status
  cannot be read, the error says that the invoice is still processing (or why
  its status could not be read). Wait a while and check with
  `ksef status SESSION`. Do not send the file again until KSeF has a verdict.
- **Rejected.** KSeF answered with a 4xx error or rejected the invoice
  (`invoice rejected: ...`, with the status and the session number). No UPO is
  created.

Already in KSeF:

```
Sending invoice.xml to KSeF (env=test)...
[  OK  ] already in KSeF as 1234563218-20260201-0123456789AB-CD (sent in session 20260201-SO-0123456789-0123456789-AB)
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  UPO:     invoice.upo.xml
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
```

Accepted, but no UPO:

```
Sending invoice.xml to KSeF (env=test)...
[  OK  ] accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  session: 20260201-SO-0123456789-0123456789-AB
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
Error: KSeF holds the invoice as 1234563218-20260201-0123456789AB-CD, but its receipt is missing: open invoice.upo.xml: permission denied - fetch the receipt later with: ksef status 20260201-SO-0123456789-0123456789-AB invoice.upo.xml, or send the same file again: KSeF answers it as a duplicate and the receipt is saved
```

## `ksef status SESSION [UPO_FILE]`

Needs `nip` and the token. Shows what became of an invoice when `send` ended before KSeF answered. The
message from `send` gives the session number.

```
[  OK  ] FV/2026/02/1 accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  UPO:     invoice.upo.xml
```

- Invoice accepted: with `UPO_FILE` the command saves the UPO. It does not
  overwrite an existing file. It saves only a receipt that names the invoice's
  KSeF number. When the invoice file beside it exists (`UPO_FILE` with
  `.upo.xml` replaced by `.xml`), the receipt must name that number and the
  file's hash in one document. Anything else, such as an empty answer, a web
  page or a receipt for other content, is refused with an error and nothing is
  saved. Without such a file the number alone is checked.
- Invoice still processing or rejected: the command ends with an error and
  gives the reason.
- Invoice KSeF finished as a duplicate of one it already holds: the receipt is
  in the session of the original, and when KSeF names that session the output
  has a `next:` line with the command:

  ```
  [ FAIL ] FV/2026/02/1 rejected: 440 Duplikat faktury ...
    next:    ksef status 20260201-SO-0123456789-0123456789-AB FILE.upo.xml
  ```
- Session without an invoice: the invoice did not reach KSeF.
- Session with several invoices and a `UPO_FILE`: an error. One file does not
  fit them; `ksef status SESSION` alone lists them.

## `ksef list [--received] [YEAR|YYYY-MM]`

Shows the invoices issued in the given year or month with you as the seller, oldest
first: date, invoice number, gross amount, buyer, mode, KSeF number. Without
an argument it takes the current year.

```
Invoices issued by 1234563218 in 2026 (env=test): 2
DATE        NUMBER              GROSS  BUYER          MODE     KSEF NUMBER
2026-01-02  FV/2026/01/1  1200.00 EUR  Beispiel GmbH  Online   1234563218-20260102-0123456789AB-CD
2026-02-01  FV/2026/02/1  1200.00 EUR  Beispiel GmbH  Offline  1234563218-20260203-0123456789AB-EF
```

The mode is assigned by KSeF. `Offline` means the invoice reached KSeF later
than the day it is dated.

With `--received` it shows the invoices issued to you, and the `BUYER` column
becomes `SELLER`. `list` needs `nip` and the token; it prints the NIP in the header line.

A month (`ksef list 2026-11`) is at least one query to KSeF, a year at least
four. The program asks in three-month chunks, 250 invoices a page, so more
invoices mean more queries. KSeF allows this query 8 times a second, 16 times
a minute and 20 times an hour.

## `ksef pull KSEF_NUMBER [OUT_FILE]`

Downloads an invoice as stored in KSeF. It prints it to standard output or
saves it to the given file. It never overwrites a file: when `OUT_FILE`
exists, the command ends with an error that names it. In a terminal the XML is
cleaned first: control characters and hidden formatting characters are
dropped, so nothing in the invoice can steer the terminal, and tabs become two
spaces. This is done with or without colour. Where the terminal takes colours,
the XML syntax is coloured, and a summary of the invoice follows. Standard
output redirected to a file or a pipe is always the XML alone, with the bytes
untouched; a terminal on standard error still gets the `[  OK  ]` line and the
summary.

## `ksef version`

Prints the program's version. It takes no arguments.

## Help and exit codes

`ksef`, `ksef -h` and `ksef --help` print the usage on standard output and exit
with code 0. `ksef help CMD` prints the help of one command, and so does
`ksef CMD -h`: its synopsis, what its arguments are and its options. The
synopsis of the whole program:

```
Usage: ksef init [test|demo|prod]
       ksef selfcheck
       ksef config
       ksef convert [OPTIONS] INVOICE [OUT.xml]
       ksef send FILE.xml
       ksef status SESSION [UPO_FILE]
       ksef list [--received] [YEAR|YYYY-MM]
       ksef pull KSEF_NUMBER [OUT_FILE]
       ksef version
       ksef help [CMD]
       ksef -h
```

A usage error prints the message and then the synopsis of the command, on
standard error:

```
Error: send needs exactly one FILE.xml (usage: ksef send FILE.xml)
```

Every command exits with code 0 on success. Code 2 is a usage error: an
unknown command, a bad or unknown flag (`-bogus`), the wrong number of
arguments, an option after the files, and a question that cannot be asked
(`convert` replacing a file with no terminal). Code 1 is any other error: a
refused file, an invalid config, a refusal or failure from KSeF. Messages are coloured only in a terminal. Colours are off
when `NO_COLOR` is set, when `TERM` is `dumb`, and in a Windows console that
is not Windows Terminal (`WT_SESSION` unset).
