---
title: "Polecenia init, selfcheck, send, list i pull"
description: "Polecenia ksef: init, selfcheck, config, send, status, list, pull i version. Co wypisują, kiedy send odmawia wysyłki, co znaczy tryb Offline na liście i kody wyjścia."
---

# Polecenia

## `ksef init [test|demo|prod]`

Tworzy plik konfiguracyjny z uprawnieniami 0600 (tylko dla właściciela), z
pustym `ksef_token=`. Środowisko to `test`, `demo` albo `prod`; bez argumentu
jest to `test`. `init` nie nadpisuje istniejącego pliku: mówi, że plik istnieje,
i zostawia go w spokoju. Jeśli `KSEF_TOKEN` jest ustawiony i zawiera NIP, `init`
wpisuje go do pliku. Więcej niż jeden argument to błąd użycia.

## `ksef selfcheck`

Sprawdza szyfrowanie na tym komputerze, pobiera klucz publiczny KSeF i, gdy
token jest ustawiony, loguje się. Klucz jest za każdym razem pobierany z KSeF,
nigdy z pamięci podręcznej, więc wiersz poniżej mówi, co KSeF publikuje teraz.

```
[  OK  ] AES-256-CBC round-trip
[  OK  ] RSA-OAEP-SHA256 round-trip
[  OK  ] RSA-OAEP against KSeF's live published public key (env=test)
[  OK  ] KSeF login (env=test, nip=1234563218)
```

- Bez tokenu ostatni wiersz to `[ SKIP ] KSeF login - no token configured`.
- Gdy KSeF jest nieosiągalny, polecenie wypisuje `[ WARN ] could not fetch
  KSeF's public key` z przyczyną i na tym kończy. Oba przypadki kończą się
  kodem 0. To jedyne ostrzeżenie.
- Każdy inny problem z kluczem (brak ważnego certyfikatu, klucz, który nie
  szyfruje) jest błędem i kończy się kodem 1.
- Z tokenem `selfcheck` loguje się i potrzebuje też `nip`. Odmowa logowania
  jest błędem.
- `selfcheck`, `config` i `version` nie przyjmują argumentów; podany argument
  to błąd użycia (kod 2).

## `ksef config`

Wypisuje ustawienia, których program użyje, po jednym `klucz=wartość` w
wierszu i nic więcej. Inne programy czytają to zamiast parsować `ksef.conf`.

```
config=/home/jan/.config/ksef.conf
env=test
nip=1234563218
ksef_token=unset
cache_dir=/home/jan/.cache/ksef
convert_options=--sale-date prev-month-end --paid
```

Format jest stały: te sześć wierszy w tej kolejności, kod wyjścia 0. `config`
nie przyjmuje argumentów.

- `config` to odczytany plik, pusty, gdy pliku nie ma.
- `env` to `test`, `demo` albo `prod`.
- `nip` i `convert_options` są puste, gdy nie ustawiono. `cache_dir` jest
  pokazany z domyślną wartością.
- `ksef_token` to `set` albo `unset`, nigdy sam token. Jest `set` także wtedy,
  gdy token pochodzi z `KSEF_TOKEN`.

Błędny plik kończy się błędem opisanym w [Konfiguracji](configuration.md)
i kodem wyjścia 1, bez niczego na standardowym wyjściu.

## `ksef send PLIK.xml`

Wysyła jedną fakturę i czeka do około minuty, aż KSeF ją przyjmie.

```
Sending faktura.xml to KSeF (env=test)...
[  OK  ] accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  session: 20260201-SO-0123456789-0123456789-AB
  UPO:     faktura.upo.xml
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
```

- Plik, który nie jest fakturą FA, jest odrzucany przed połączeniem z KSeF.
- Kod formularza (np. `FA (3)`, `1-0E`) pochodzi z samej faktury.
- UPO trafia obok faktury jako `FAKTURA.upo.xml`.
- Numer sesji z tego wyniku przyjmuje `ksef status`.
- Jeśli plik UPO już istnieje, `send` odmawia wysyłki, jeszcze przed
  sprawdzeniem daty faktury: „faktura.upo.xml exists - this invoice looks
  already sent”. `convert` i `convert --send` także odmawiają dla `WYNIK.xml`,
  obok którego jest UPO. Plik UPO powstaje w całości albo wcale: przy błędzie
  zapisu `send` go usuwa.
- NIP sprzedawcy na fakturze musi być taki jak `nip` w konfiguracji (gdy `nip`
  jest ustawiony). Jeśli nie jest, `send` odmawia przed jakimkolwiek zapytaniem
  do KSeF, a `convert --send` przed pytaniem:

  ```
  Error: faktura.xml: the invoice's seller NIP NIP_Z_FAKTURY is not the NIP of the config, NIP_Z_KONFIGURACJI; KSeF would refuse it
  ```
- Przed połączeniem z KSeF `send` porównuje datę faktury (`P_1`) z dzisiejszą,
  według dnia w Polsce. KSeF bierze datę wystawienia tylko z `P_1`.
- Gdy KSeF nie odpowiada przy logowaniu, każde polecenie próbuje do trzech razy.
- Gdy KSeF odpowiada 429 (zbyt wiele żądań) i prosi o odczekanie do 60 sekund
  (nagłówek `Retry-After`), każde polecenie czeka tyle i powtarza żądanie jeden
  raz. Dłuższe odczekanie, brak wartości albo drugie 429 kończy się błędem,
  który mówi, o co prosi KSeF.

### Data faktury

Faktura z datą późniejszą niż dzień przyjęcia przez KSeF jest odrzucana, więc
`send` nie wysyła jej wcale i kończy się błędem. Faktura z datą wcześniejszą
trafia do KSeF jako Offline, więc `send` wysyła ją i ostrzega na stderr.
Faktura z dzisiejszą datą nie daje żadnego komunikatu.

```
Error: faktura.xml: the invoice is dated 2026-02-10, after today, 2026-02-03, and KSeF rejects an invoice dated later than the day it arrives - nothing was sent
```

```
[ WARN ] the invoice is dated 2026-02-01 and sent 2026-02-03: KSeF will record it as Offline with 2026-02-01 as its issue date; an invoice dated earlier has to reach KSeF by the next working day after the day it was issued (art. 106nda ust. 2 of the VAT act)
```

Faktura wystawiona wcześniej musi dotrzeć do KSeF najpóźniej w następnym
dniu roboczym po dniu wystawienia (art. 106nda ust. 2 ustawy o VAT).
Ostrzeżenie pojawia się zawsze, gdy data jest wcześniejsza; `send` nie liczy
dni roboczych.

### Jak kończy się `send`

Kod wyjścia 0 i plik UPO obok faktury oznaczają, że faktura jest w KSeF i
potwierdzona. Każdy inny wynik kończy się kodem 1.

- **Wysłana.** KSeF przyjął fakturę, UPO jest zapisane. Wynik jak w przykładzie
  wyżej.
- **Już w KSeF.** Gdy ten sam sprzedawca ma w KSeF fakturę tego samego rodzaju z
  tym samym numerem (`P_2`), KSeF odpowiada „Duplikat faktury" (status 440) i
  podaje numer KSeF oryginału oraz sesję, w której go przyjął. `send` pobiera
  wtedy UPO oryginału i porównuje zapisany w nim skrót dokumentu
  (`SkrotDokumentu`) ze skrótem pliku. Jeśli jeden dokument UPO niesie zarazem
  numer KSeF oryginału i ten skrót, zapisuje UPO i kończy się kodem 0: nic nie
  zostało wysłane drugi raz.
- **Inna treść pod tym samym numerem.** Gdy żaden dokument nie niesie obu, `send` kończy się
  błędem: KSeF ma już fakturę o tym numerze, ale o innej treści niż plik, nic nie
  zostało wysłane, a `ksef pull NUMER_KSEF` pokaże, co KSeF przechowuje. UPO nie
  jest zapisywane.
- **Duplikat bez UPO.** Gdy UPO oryginału nie da się pobrać, błąd mówi, że KSeF
  ma fakturę z tym numerem (i podaje jej sesję), że nie jest potwierdzone, iż to
  ten plik, i podaje polecenie `ksef status SESJA PLIK.upo.xml`.
- **Duplikat bez wskazanego oryginału.** Gdy KSeF zgłasza duplikat, ale nie
  podaje faktury ani sesji oryginału, nie ma UPO do pobrania. Błąd mówi, że
  faktury nie wolno wysyłać ponownie, i podaje `ksef status SESJA`, żeby obejrzeć
  sesję.
- **Przyjęta, ale bez UPO.** KSeF przyjął fakturę, lecz UPO nie dało się pobrać
  albo zapisać, albo to, co KSeF zwrócił, nie jest potwierdzeniem dla tego pliku
  pod tym numerem KSeF (pusta odpowiedź, strona WWW, potwierdzenie innej treści). `send` wypisuje, że faktura jest przyjęta, z numerem KSeF, sesją
  i linkiem weryfikacyjnym, po czym kończy się błędem z dwoma sposobami na
  potwierdzenie: pobierz je później przez `ksef status SESJA PLIK.upo.xml` albo
  wyślij ten sam plik jeszcze raz. KSeF odpowie na niego jako na duplikat i
  potwierdzenie zostanie zapisane.
- **Mogła dotrzeć do KSeF.** Jeśli połączenie zerwie się w chwili wysyłki albo
  KSeF odpowie błędem serwera (5xx), faktura mogła zostać przyjęta. Błąd
  zawiera słowa „the invoice may have reached KSeF" i polecenie
  `ksef status SESJA`. Zanim wyślesz fakturę ponownie, sprawdź tę sesję.
- **To samo polecenie jeszcze raz.** Po wysyłce zakończonej niepewnie (kod
  wyjścia 1, XML zapisany, brak UPO) to samo `ksef convert --send` wysyła ten
  sam plik: gdy szkic się nie zmienił, `convert` zostawia istniejący XML bajt w
  bajt. Odpowiedź KSeF „duplikat" przynosi wtedy UPO.
- **Brak werdyktu.** Jeśli KSeF nie skończy w minutę albo nie da się odczytać
  statusu, błąd mówi, że faktura jest jeszcze przetwarzana (albo dlaczego nie
  dało się odczytać statusu). Poczekaj i sprawdź przez `ksef status SESJA`. Nie
  wysyłaj pliku ponownie, dopóki KSeF nie wyda werdyktu.
- **Odrzucona.** KSeF odpowiedział błędem 4xx albo odrzucił fakturę
  (`invoice rejected: ...`, ze statusem i numerem sesji). UPO nie powstaje.

Już w KSeF:

```
Sending faktura.xml to KSeF (env=test)...
[  OK  ] already in KSeF as 1234563218-20260201-0123456789AB-CD (sent in session 20260201-SO-0123456789-0123456789-AB)
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  UPO:     faktura.upo.xml
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
```

Przyjęta, ale bez UPO:

```
Sending faktura.xml to KSeF (env=test)...
[  OK  ] accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  invoice: FV/2026/02/1, issued 2026-02-01, sale 2026-01-31
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE123456789
  item:    Consulting, 12 m-c x 100.00
  total:   1200.00 EUR at 4.2137
  payment: transfer, due 2026-02-15
  session: 20260201-SO-0123456789-0123456789-AB
  verify:  https://qr-test.ksef.mf.gov.pl/invoice/1234563218/01-02-2026/...
Error: KSeF holds the invoice as 1234563218-20260201-0123456789AB-CD, but its receipt is missing: open faktura.upo.xml: permission denied - fetch the receipt later with: ksef status 20260201-SO-0123456789-0123456789-AB faktura.upo.xml, or send the same file again: KSeF answers it as a duplicate and the receipt is saved
```

## `ksef status SESJA [PLIK_UPO]`

Wymaga `nip` i tokenu. Pokazuje, co stało się z fakturą, gdy `send` zakończył się przed odpowiedzią
KSeF. Numer sesji podaje wtedy komunikat `send`.

```
[  OK  ] FV/2026/02/1 accepted, KSeF number 1234563218-20260201-0123456789AB-CD
  UPO:     faktura.upo.xml
```

- Faktura przyjęta: z podanym `PLIK_UPO` polecenie zapisuje UPO. Istniejącego
  pliku nie nadpisuje. Zapisuje tylko potwierdzenie, które podaje numer KSeF
  faktury. Gdy obok istnieje plik faktury (`PLIK_UPO` z `.upo.xml` zamienionym
  na `.xml`), potwierdzenie musi w jednym dokumencie podawać ten numer i skrót
  tego pliku. Wszystko inne, np. pusta odpowiedź, strona WWW albo potwierdzenie
  innej treści, jest odrzucane z błędem i nic nie zostaje zapisane. Bez takiego
  pliku sprawdzany jest sam numer.
- Faktura w trakcie przetwarzania albo odrzucona: polecenie kończy się błędem
  i podaje powód.
- Faktura, którą KSeF zakończył jako duplikat już posiadanej: potwierdzenie jest
  w sesji oryginału, a gdy KSeF ją podaje, wynik ma wiersz `next:` z poleceniem:

  ```
  [ FAIL ] FV/2026/02/1 rejected: 440 Duplikat faktury ...
    next:    ksef status 20260201-SO-0123456789-0123456789-AB PLIK.upo.xml
  ```
- Sesja bez faktury: faktura nie dotarła do KSeF.
- Sesja z kilkoma fakturami i `PLIK_UPO`: błąd. Jeden plik do nich nie pasuje;
  samo `ksef status SESJA` wypisuje je wszystkie.

## `ksef list [--received] [ROK|RRRR-MM]`

Pokazuje faktury wystawione w danym roku albo miesiącu, w których jesteś sprzedawcą, od
najstarszej: data, numer faktury, kwota brutto, nabywca, tryb, numer KSeF. Bez
argumentu bierze bieżący rok.

```
Invoices issued by 1234563218 in 2026 (env=test): 2
DATE        NUMBER              GROSS  BUYER          MODE     KSEF NUMBER
2026-01-02  FV/2026/01/1  1200.00 EUR  Beispiel GmbH  Online   1234563218-20260102-0123456789AB-CD
2026-02-01  FV/2026/02/1  1200.00 EUR  Beispiel GmbH  Offline  1234563218-20260203-0123456789AB-EF
```

Tryb nadaje KSeF. `Offline` oznacza, że faktura dotarła do KSeF później niż
w dniu, którym jest datowana.

Z opcją `--received` pokazuje faktury wystawione dla ciebie, a kolumna `BUYER`
zmienia się w `SELLER`. `list` wymaga `nip` i tokenu; wypisuje NIP w wierszu nagłówka.

Miesiąc (`ksef list 2026-11`) to co najmniej jedno zapytanie do KSeF, rok to co
najmniej cztery. Program pyta kwartałami, po 250 faktur na stronę, więc więcej
faktur oznacza więcej zapytań. KSeF dopuszcza to zapytanie 8 razy na sekundę,
16 razy na minutę i 20 razy na godzinę.

## `ksef pull NUMER_KSEF [PLIK_WYNIKOWY]`

Pobiera fakturę w postaci zapisanej w KSeF. Wypisuje ją na wyjście albo zapisuje
do podanego pliku. Istniejącego pliku nie nadpisuje: gdy `PLIK_WYNIKOWY`
istnieje, polecenie kończy się błędem z nazwą pliku. W terminalu XML jest
najpierw oczyszczany: znaki sterujące i ukryte znaki formatowania są
usuwane, żeby nic w fakturze nie mogło sterować terminalem, a tabulatory
zamieniają się na dwie spacje. Dzieje się tak z kolorami i bez nich. Gdy
terminal obsługuje kolory, składnia XML jest kolorowana, a pod spodem jest
podsumowanie faktury. Standardowe wyjście przekierowane do pliku albo potoku to
zawsze sam XML, bajt w bajt; terminal na standardowym wyjściu błędów nadal
dostaje wiersz `[  OK  ]` i podsumowanie.

## `ksef version`

Wypisuje wersję programu. Nie przyjmuje argumentów.

## Pomoc i kody wyjścia

`ksef`, `ksef -h` i `ksef --help` wypisują pomoc na standardowe wyjście i kończą
się kodem 0. `ksef help POLECENIE` wypisuje pomoc jednego polecenia, tak samo
jak `ksef POLECENIE -h`: jego składnię, opis argumentów i opcje. Składnia całego
programu:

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

Błąd użycia wypisuje komunikat, a po nim składnię polecenia, na standardowe
wyjście błędów:

```
Error: send needs exactly one FILE.xml (usage: ksef send FILE.xml)
```

Każde polecenie kończy się kodem 0 przy powodzeniu. Kod 2 to błąd użycia:
nieznane polecenie, zła albo nieznana flaga (`-bogus`), zła liczba argumentów,
opcja po plikach i pytanie, którego nie można zadać (`convert` zastępujący plik
bez terminala). Kod 1 to każdy inny błąd: odrzucony plik, błędna konfiguracja,
odmowa albo awaria po stronie KSeF. Komunikaty są kolorowane tylko w terminalu. Kolory są
wyłączone, gdy ustawiono `NO_COLOR`, gdy `TERM` to `dumb` oraz w konsoli
Windows, która nie jest Windows Terminal (`WT_SESSION` nieustawione).
