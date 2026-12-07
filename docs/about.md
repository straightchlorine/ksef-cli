---
title: "O projekcie ksef-cli, ograniczenia i licencja"
description: "Czego ksef-cli nie robi, jak ułożony jest kod i jak uruchomić testy na lokalnym, udawanym serwerze KSeF. Licencja MIT, autor oraz repozytorium na Codeberg."
---

# O projekcie

## Czego narzędzie nie robi

- Nie tworzy faktur od zera. `convert` zamienia tylko eksport z Invoify:
  fakturę zwolnioną z VAT albo z jedną stawką 23, 8 lub 5%.
- Nie uruchamia walidatora schematu. `convert` sprawdza dla zapisywanych pól
  limity długości, wzorce i słowniki kodów ze schematu, a testy projektu
  walidują wygenerowane faktury względem schematu FA(3) przez `xmllint`. Całą
  fakturę sprawdza KSeF przy wysyłce.
- Nie obsługuje logowania certyfikatem (XAdES) ani sesji wsadowych.

## Rozwój

Polecenia leżą w `cmd/ksef/` (pakiet `main`), a reszta kodu w `internal/`.
Całość korzysta wyłącznie z biblioteki standardowej Go.

Faktura ma jeden wspólny model (`internal/fa3`), który sprawdza dane i tworzy
XML FA(3). Invoify jest tylko jednym czytnikiem, który ten model wypełnia
(`internal/convert`). Nowe pole dodaje się raz w modelu i szablonie, a każdy czytnik
może z niego korzystać.

Klient API KSeF jest w `internal/api`. Nie zna pliku konfiguracji, plików faktur
ani terminala. Udawany serwer KSeF, na którym działają testy klienta i poleceń,
jest w `internal/api/apitest`.

```bash
go test ./...
go run ./cmd/ksef selfcheck
```

Testy uruchamiają pełny przebieg logowania, wysyłki, listy i pobierania na
lokalnym, udawanym serwerze KSeF.

## Licencja

Licencja MIT. Szczegóły w pliku [LICENSE](https://codeberg.org/piotrkrzysztof/ksef-cli/src/branch/main/LICENSE).

## Autor

Piotr Krzysztof Lis, [piotrkrzysztof.dev](https://piotrkrzysztof.dev). Kod źródłowy jest na [Codeberg](https://codeberg.org/piotrkrzysztof/ksef-cli), a jego kopia na [GitHubie](https://github.com/straightchlorine/ksef-cli).
