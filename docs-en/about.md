---
title: "About ksef-cli, its limits, tests and license"
description: "What ksef-cli does not do, how the code is laid out and how to run the tests against a local, fake KSeF server. MIT license, author and the Codeberg repository."
---

# About

## What the tool does not do

- It does not create invoices from scratch. `convert` only turns an Invoify
  export into one: VAT-exempt, or with a single rate of 23, 8 or 5%.
- It does not run a schema validator. `convert` checks the schema's length
  limits, patterns and code lists for the fields it writes, and the project's
  tests validate generated invoices against the FA(3) schema with `xmllint`.
  KSeF checks the whole invoice on submission.
- It does not support certificate login (XAdES) or batch sessions.

## Development

The commands live in `cmd/ksef/` (package `main`) and the rest of the code in
`internal/`. All of it uses only the Go standard library.

An invoice has one shared model (`internal/fa3`) that checks the data and
produces the FA(3) XML. Invoify is just one reader that fills that model
(`internal/convert`). A new field is added once, in the model and the template, and
every reader can use it.

The client of the KSeF API is in `internal/api`. It knows no config file, no
invoice files and no terminal. The fake KSeF server that the tests of the client
and of the commands run against is in `internal/api/apitest`.

```bash
go test ./...
go run ./cmd/ksef selfcheck
```

The tests run the full login, submission, listing and download flow against
a local, fake KSeF server.

## License

MIT License. See [LICENSE](https://codeberg.org/piotrkrzysztof/ksef-cli/src/branch/main/LICENSE) for details.

## Author

Piotr Krzysztof Lis, [piotrkrzysztof.dev](https://piotrkrzysztof.dev). The source code is on [Codeberg](https://codeberg.org/piotrkrzysztof/ksef-cli), with a mirror on [GitHub](https://github.com/straightchlorine/ksef-cli).
