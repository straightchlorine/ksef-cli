<h1 align="center">ksef-cli</h1>

<div align="center">

[Documentation](https://ksef.piotrkrzysztof.dev/en/) &middot; [Dokumentacja (PL)](https://ksef.piotrkrzysztof.dev) &middot; [Polski](README.md) &middot; [Codeberg](https://codeberg.org/piotrkrzysztof/ksef-cli) &middot; [GitHub](https://github.com/straightchlorine/ksef-cli)

Submitting invoices to KSeF from the command line.

</div>

<p align="center">
  <img src="docs/send.png"
       alt="Terminal: ksef send submits faktura.xml to KSeF and prints the KSeF number it was given, a summary of the 4600 EUR invoice, the UPO file and the verification link."
       width="800">
</p>

<p align="center"><sub>Made-up data, answered by a fake KSeF server.</sub></p>

You provide a ready FA(3) invoice XML file. `ksef` then logs in with a token,
encrypts the invoice, submits it and waits until KSeF accepts it.

At the end it saves the UPO receipt next to the invoice and prints the KSeF
number together with a public verification link.

The tool does not create invoices from scratch!

## Features

- Submits a ready FA(3) XML and saves the UPO as `invoice.upo.xml`
- Prints the KSeF number and the invoice's public link
- Lists the invoices issued in a given year and downloads them from KSeF
- Works with the test, demo and production environments
- Converts an [Invoify](https://github.com/al1abb/invoify) invoice (JSON or XML
  export) into an FA(3) XML: VAT-exempt (art. 113), or with a rate of 23, 8 or 5%
- Writes a correcting invoice, for one case so far: an invoice sent as exempt
  that should have been a service to an EU business (`ksef correct`)
- For foreign-currency invoices, fetches the mid rate from NBP's public API

## Getting started

You need Go 1.26 or newer and a token from the KSeF taxpayer app (Aplikacja
Podatnika KSeF, "Tokeny" tab).

```bash
go install codeberg.org/piotrkrzysztof/ksef-cli/cmd/ksef@latest

export KSEF_TOKEN='...'    # token from the taxpayer app
ksef init test             # creates ~/.config/ksef.conf
ksef selfcheck             # checks encryption and login
ksef send invoice.xml      # submits the invoice, saves invoice.upo.xml
ksef list                  # invoices issued this year
ksef pull KSEF_NUMBER      # downloads an invoice as stored in KSeF
```

<p align="center">
  <img src="docs/list.png"
       alt="Terminal: ksef list shows seven invoices issued in 2026 with date, number, gross amount, buyer, mode and KSeF number."
       width="800">
</p>

<p align="center"><sub>Made-up data, answered by a fake KSeF server.</sub></p>

Start with the test environment. Switch to production only after you have
verified on the test instance that everything is correct.

Keep in mind that every entry in production KSeF has legal consequences.
According to a [statement by the Ministry of Finance](https://www.gov.pl/web/finanse/przedluzenie-odroczenia-kar-za-bledy-w-stosowaniu-ksef-do-konca-2027-r),
financial penalties for mistakes in using the system are not to be enforced
until the end of 2027. The act extending the deferral was passed and sent to
the President on 27 November 2026, and on 27 November 2026 it was not yet
published in Dziennik Ustaw.

KSeF is [mandatory](https://ksef.podatki.gov.pl/informacje-ogolne-ksef-20/zakres-obowiazkowego-ksef)
since 1 February 2026 for the largest taxpayers and since 1 April 2026 for the
others. Until 31 December 2026 a taxpayer whose invoices issued outside KSeF
stay at or under 10 000 zł a month may still issue them outside KSeF
([source](https://ksef.podatki.gov.pl/ponizej-10-000-zl/)). From 1 January 2027
it applies to all.

## Documentation

Configuration, token, commands and environments: <https://ksef.piotrkrzysztof.dev/en/>.
The same documentation in Polish: <https://ksef.piotrkrzysztof.dev>.

## License

MIT License. See [LICENSE](LICENSE) for details.

---

<div align="center">

To the only God, be honour and glory for ever and ever.

</div>
