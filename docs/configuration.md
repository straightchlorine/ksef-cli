---
title: "Konfiguracja ksef.conf i zmienne środowiskowe"
description: "Plik ~/.config/ksef.conf w formacie klucz=wartość: env, nip, ksef_token, cache_dir i convert_options. Zmienne KSEF_CONFIG i KSEF_TOKEN, co trafia na dysk."
---

# Konfiguracja

Plik `$XDG_CONFIG_HOME/ksef.conf` w formacie `klucz=wartość`; gdy
`XDG_CONFIG_HOME` nie jest ustawiona, `~/.config/ksef.conf`. Inną ścieżkę
wskazuje zmienna `KSEF_CONFIG`. `KSEF_CONFIG` wskazujące nieistniejący plik to
błąd; brak pliku pod ścieżką domyślną nim nie jest. Klucze publiczne trafiają
do `$XDG_CACHE_HOME/ksef`, a gdy zmienna nie jest ustawiona, do `~/.cache/ksef`.
Te ścieżki są takie same na każdym systemie.

```
env=test            # test | demo | prod
nip=1234563218      # NIP, na który program ma się zalogować
ksef_token=         # zostaw puste i ustaw KSEF_TOKEN
# cache_dir=~/.cache/ksef
```

| Klucz        | Opis                                                             |
|--------------|------------------------------------------------------------------|
| `env`        | Środowisko. Domyślnie `test`.                                    |
| `nip`        | Twój NIP, na który program się loguje. `list`, `pull`, `status` i `selfcheck` wymagają go i tokenu. Gdy go brak, `send` bierze NIP sprzedawcy z faktury. |
| `ksef_token` | Token KSeF. Niepusta `KSEF_TOKEN` ma pierwszeństwo; pusta nie nadpisuje pliku. |
| `cache_dir`  | Katalog na klucze publiczne KSeF, ścieżka bezwzględna albo zaczynająca się od `~/`. Domyślnie `$XDG_CACHE_HOME/ksef`, a bez niej `~/.cache/ksef`. |
| `convert_options` | Opcje, od których zawsze zaczyna `ksef convert`.               |

## Błędy w pliku

Program odrzuca plik, którego nie rozumie, żeby literówka nie zostawiła
domyślnego `env=test`, gdy faktura miała trafić na produkcję. Błąd podaje plik
i numer wiersza, a nigdy wartości z tego wiersza.

- Klucz spoza tabeli powyżej, także `ENV` czy `nipp`, jest błędem, który
  wymienia istniejące klucze. Plik jest ścisły: nieznane klucze nigdy nie są
  pomijane.
- Wiersz, który nie jest postaci `klucz=wartość`, jest błędem z samym numerem.
- Klucz ustawiony dwa razy jest błędem z nazwą klucza i numerem wiersza
  pierwszego wystąpienia.
- `env` inne niż `test`, `demo` albo `prod`, także puste, jest błędem z numerem
  wiersza i dozwolonymi wartościami, bez wpisanej wartości.
- `nip`, który nie ma 10 cyfr, jest błędem. Pusty `nip` jest dozwolony.
- `cache_dir`, który nie jest ścieżką bezwzględną ani `~` czy `~/...`, jest
  błędem.
- ` #` zaczyna komentarz, chyba że stoi w cudzysłowie: `--place "Nowy #1"`
  zostaje w całości.
- Wartość, która otwiera cudzysłów i go nie zamyka, jest błędem z numerem
  wiersza i kluczem. Błędem jest też tekst po zamykającym cudzysłowie
  (`nip="1234563218" x`); może po nim stać tylko komentarz.
- Znacznik kolejności bajtów (BOM) na początku pliku jest pomijany.

```
Error: /home/jan/.config/ksef.conf: line 2: unknown key "nipp" - the keys are env, nip, ksef_token, cache_dir, convert_options - remove or fix the line; ksef.conf does not accept unknown keys
Error: /home/jan/.config/ksef.conf: line 2: not a key=value line
Error: /home/jan/.config/ksef.conf: line 3: nip is set twice (first on line 2)
Error: /home/jan/.config/ksef.conf: line 2: convert_options: the value opens a quote and never closes it
Error: /home/jan/.config/ksef.conf: line 2: nip must be 10 digits
```

Aktualizacja: plik, który starsza wersja przyjmowała, może teraz zostać
odrzucony (nieznany klucz, klucz ustawiony dwa razy, `nip` bez 10 cyfr).
Komunikat podaje numer wiersza. Popraw albo usuń ten wiersz; nic więcej nie
trzeba zmieniać.

`convert_options` z pliku jest czytane jak wiersz poleceń. Co może zawierać,
opisuje [Faktury z Invoify](invoify.md): `--send`, `--yes` i `-y` są tam
odrzucane, a wiersz poleceń wygrywa z resztą.

## Uprawnienia pliku

Plik z tokenem powinien być czytelny tylko dla właściciela: `chmod 600
~/.config/ksef.conf`. Tak tworzy go `ksef init`. Gdy w pliku jest niepusty
`ksef_token`, a grupa lub inni mają do niego jakiekolwiek uprawnienie, każde
polecenie wypisuje na stderr ostrzeżenie i działa dalej. Na Windows
ostrzeżenia nie ma.

```
[ WARN ] /home/jan/.config/ksef.conf holds ksef_token and is accessible to other users - run: chmod 600 /home/jan/.config/ksef.conf
```

`ksef config` wypisuje obowiązujące ustawienia dla innych programów; zob.
[Polecenia](commands.md).

Na dysk trafiają tylko klucze publiczne KSeF, odświeżane raz na dobę. Każde polecenie
loguje się od nowa.
