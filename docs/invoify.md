---
title: "Konwersja faktury z Invoify na XML FA(3)"
description: "ksef convert zamienia eksport JSON lub XML z Invoify na fakturę FA(3): zwolnioną z VAT albo ze stawką 23, 8 lub 5%. Pola dodatkowe, opcje i kurs średni NBP."
---

# Faktury z Invoify

## `ksef convert [OPCJE] FAKTURA [WYNIK.xml]`

Zamienia eksport z [Invoify](https://github.com/al1abb/invoify) (JSON albo
XML) na fakturę FA(3). Wynik trafia na wyjście albo do podanego pliku.
Faktura jest zwolniona z VAT (art. 113), chyba że w Invoify ustawiono podatek
procentowy 23, 8 albo 5. Faktury z rabatem albo kosztem wysyłki są odrzucane.
Gdy standardowe wyjście jest przekierowane, trafia do niego sam XML; terminal na
standardowym wyjściu błędów nadal dostaje wiersz `[  OK  ]` i podsumowanie.

```bash
ksef convert faktura.json faktura.xml
ksef send faktura.xml
```

Invoify nie ma pól na identyfikatory podatkowe, więc `convert` czyta je
z pól dodatkowych (custom inputs). Znacznik kolejności bajtów (BOM) UTF-8 na
początku pliku jest akceptowany:

| Strona   | Pole       | Znaczenie                                        |
|----------|------------|--------------------------------------------------|
| nadawca  | `NIP`      | NIP sprzedawcy. Wymagany.                        |
| nadawca  | `REGON`    | REGON, trafia do stopki.                         |
| nadawca  | `SWIFT`    | Kod SWIFT rachunku (także jako `BIC`).           |
| odbiorca | `NIP`      | Polski NIP nabywcy.                              |
| odbiorca | `VAT`      | Numer VAT UE z prefiksem kraju, np. `DE123...`.  |
| odbiorca | `NrID`     | Inny zagraniczny identyfikator.                  |
| odbiorca | `KodKraju` | Dwuliterowy kod kraju nabywcy.                   |

Pole `VAT` może też nazywać się `NrVatUE`, `VAT UE`, `VAT-UE` albo `VAT ID`; wielkość liter w nazwie nie ma znaczenia. Bez
żadnego identyfikatora nabywca jest oznaczany jako podmiot bez
identyfikatora. Kraj nabywcy to kod dwuliterowy (`DE`) albo nazwa po polsku
lub angielsku (`Niemcy`, `Germany`). Kod musi być na liście krajów schematu
(`TKodKraju`): `UK` i `XX` są odrzucane, a `EL`, czyli prefiks VAT Grecji, jest
zapisywane jako `GR`. Kod waluty też musi być na liście schematu (`TKodWaluty`).

NIP jest sprawdzany: 10 cyfr, cyfra kontrolna i wzorzec ze schematu (nie `0` na
początku i nie `00` po pierwszej cyfrze). Zagraniczny numer wpisany
w polu `NIP` jest odrzucany. Numer VAT spoza UE (np. `GB...`) trafia na fakturę
jako inny identyfikator zagraniczny. Grecki numer VAT można wpisać z `GR` (kod
kraju) albo z `EL`; na fakturze trafia jako `EL`, czyli prefiks, który KSeF
przyjmuje dla Grecji. Numer VAT zaczynający się od `PL` jest traktowany jak
polski NIP i zapisywany jako NIP.

`convert` sprawdza teksty z limitami schematu FA(3) i odrzuca fakturę, którą
KSeF by odrzucił, podając pole i limit. Poza stopką i innym identyfikatorem
ciąg białych znaków liczy się jako jeden znak. Limity, w znakach:

- 512: nazwy, wiersze adresu i nazwy pozycji (nazwa pozycji nie może być pusta).
- 256: numer faktury, numer zamówienia, miejsce wystawienia, podstawa
  zwolnienia, jednostka miary, nazwa banku i opis rachunku.
- 255: adres e-mail, który musi zawierać `@`.
- 50: inny identyfikator nabywcy (`NrID`).
- 16: numer telefonu, po usunięciu wszystkiego poza cyframi i `+`. Dłuższy jest
  odrzucany, a nie obcinany.
- od 10 do 34: numer rachunku.
- 3500: stopka.
- Kod SWIFT to 8 albo 11 wielkich liter i cyfr, a REGON to 9 albo 14 cyfr.
- Daty: data wystawienia i data sprzedaży mieszczą się między 2006-01-01 a
  2050-01-01 (typ `TDataT` schematu), termin płatności i data zapłaty między
  2016-07-01 a 2050-01-01 (`TData`).
- Kwota ma najwyżej 16 cyfr przed przecinkiem; faktura, która wychodzi wyżej,
  jest odrzucana.

Z faktury Invoify przenoszone są też: opis pozycji, warunki płatności, numer
zamówienia oraz każde inne pole dodatkowe. Trafiają na fakturę jako dodatkowe
opisy (pary klucz i wartość), a numer zamówienia do warunków transakcji. `additionalNotes` trafia do stopki.
Nazwa banku i nazwa rachunku są przenoszone razem z numerem rachunku. Kod kraju
jest czytany najpierw z pola dodatkowego `KodKraju`, potem z pola kraju.

Bez `--sale-date` na fakturze nie ma daty sprzedaży. Dla faktury w walucie
obcej kurs jest wtedy kursem NBP z ostatniej tabeli przed wcześniejszą z dat:
wystawienia i zapłaty, a `convert` ostrzega o tym (zob. Ostrzeżenia). Forma płatności to `transfer`, gdy faktura
ma rachunek bankowy, chyba że `--payment` mówi inaczej. `--unit ""` zapisuje
pozycje bez jednostki.

### Faktura z VAT

Gdy faktura w Invoify ma podatek procentowy 23, 8 albo 5, `convert` tworzy
fakturę z VAT. Ceny pozycji są wtedy cenami netto, podatek liczony jest od
sumy netto, a kwota faktury w Invoify jest kwotą brutto.

- Jedna stawka na całą fakturę.
- Tylko faktury w PLN.
- Podatek podany jako kwota, inna stawka albo opcja `--exemption` kończą się
  błędem.

Opcje podaje się przed plikami. Dotyczą wartości, na które Invoify nie ma
pól:

| Opcja                | Znaczenie                                               |
|----------------------|---------------------------------------------------------|
| `--sale-date DATA`   | Data sprzedaży, gdy różni się od daty wystawienia.      |
|                      | `prev-month-end`: ostatni dzień poprzedniego miesiąca.  |
| `--paid`             | Oznacza fakturę jako zapłaconą dziś.                    |
| `--paid-date DATA`   | Oznacza fakturę jako zapłaconą w podanym dniu, nie      |
|                      | późniejszym niż dziś. Ostrzeżenie, gdy jest po dacie    |
|                      | wystawienia.                                            |
| `--due-date DATA`    | Termin płatności zamiast tego z faktury.                |
| `--place TEKST`      | Miejsce wystawienia faktury.                            |
| `--send`             | Po konwersji pyta i wysyła fakturę do KSeF. `WYNIK.xml` |
|                      | domyślnie ma nazwę faktury z rozszerzeniem `.xml`.      |
| `--yes`, `-y`        | Odpowiada „tak" na pytanie przed zastąpieniem           |
|                      | różniącego się `WYNIK.xml`. Nie na „Send it to KSeF?".  |
| `--payment FORMA`    | Forma płatności: `cash`, `card`, `transfer`, `mobile`,  |
|                      | `cheque`, `credit` albo `voucher`.                      |
| `--rate KURS`        | Kurs waluty zamiast kursu NBP. Nie z `--rate-date`.     |
| `--rate-date DATA`   | Kurs średni NBP z tego dnia albo ostatni przed nim.     |
| `--buyer-country XX` | Kod kraju nabywcy (z listy schematu), gdy nazwa nie jest |
|                      | rozpoznana.                                             |
| `--buyer-id TEKST`   | Zagraniczny identyfikator nabywcy. Zastępuje NIP albo   |
|                      | numer VAT ze szkicu.                                    |
| `--unit TEKST`       | Jednostka miary pozycji, które jej nie mają. Domyślnie  |
|                      | `m-c` (miesiąc); `""` oznacza brak.                     |
| `--exemption TEKST`  | Podstawa zwolnienia. Domyślnie art. 113 ust. 1.         |
| `--eu-service`       | Usługa dla firmy z UE, poza polskim VAT. Wymaga numeru  |
|                      | VAT UE nabywcy; nie z `--exemption` ani z VAT.          |

Faktura w walucie obcej dostaje kurs średni NBP (tabela A, publiczne API)
z ostatniej tabeli przed najwcześniejszą z dat: sprzedaży, wystawienia i
zapłaty (art. 11a ust. 1 w związku z art. 14 ust. 1c ustawy o PIT: dniem
uzyskania przychodu z usługi jest najwcześniejsza z nich). `--rate-date`
wybiera inny dzień (tabelę z tego dnia albo ostatnią przed nim), a `--rate`
podaje kurs wprost. Obie opcje wykluczają się: podane razem, w wierszu poleceń
albo obie w `convert_options`, kończą się błędem. Błędem jest też kurs, który
odpowiedź NBP nie podaje jako liczby dodatniej; komunikat radzi wtedy podać
`--rate`.

Gdy kurs pochodzi z NBP, `convert` wypisuje na stderr jeden wiersz, po tym jak
faktura przeszła wszystkie sprawdzenia, a przed podsumowaniem:

```
[ INFO ] NBP EUR rate 4.3955 (table 044/A/NBP/2026, 2026-02-27)
```

Dla kursu podanego przez `--rate` nie wypisuje nic.

Usługa z okresami rozliczeniowymi ma inny dzień uzyskania przychodu. Podaj
wtedy `--rate-date` z dniem poprzedzającym ten dzień.

Przykład faktury w euro dla kontrahenta z Niemiec:

```bash
ksef convert --sale-date 2026-10-31 faktura.json faktura.xml
```

### Ostrzeżenia

`convert` wypisuje na stderr, po podsumowaniu, wiersz `[ WARN ]` tam, gdzie
faktura jest poprawna, ale prawdopodobnie nie taka, jak miała być. XML na
standardowym wyjściu jest taki sam.

Faktura w walucie obcej przekonwertowana bez `--sale-date`, `--rate` i
`--rate-date`: kurs pochodzi z ostatniej tabeli przed datą wystawienia (przed
datą zapłaty, gdy ta jest wcześniejsza). To dobry dzień tylko wtedy, gdy usługę
wykonano w dniu wystawienia faktury albo później.

```
[ WARN ] no --sale-date: the rate is NBP's table up to 2026-11-16, the working day before the invoice date; a service finished earlier needs --sale-date
```

Data zapłaty późniejsza niż data wystawienia, z `--paid-date` albo z `--paid`
w późniejszym dniu. Znacznik zapłaty (`Zaplacono`) jest dla faktury zapłaconej
do chwili jej wystawienia; schemat określa `DataZaplaty` jako „Data zapłaty,
jeśli do wystawienia faktury płatność została dokonana”.

```
[ WARN ] paid on 2026-12-01, after the invoice date 2026-11-15: the paid mark (Zaplacono) is for an invoice that was already paid when it was issued, and the schema defines the payment date that way
```

Data zapłaty późniejsza niż dziś jest błędem:

```
Error: old.json: paid date 2026-12-05 is after today, 2026-12-01
```

Szkic bez sumy albo z sumą 0: suma pozycji nie jest wtedy z niczym porównywana.

```
[ WARN ] the draft has no total; the sum of the lines was not checked against one
```

`--buyer-id` przy szkicu, który ma już NIP albo numer VAT nabywcy: opcja je
zastępuje.

```
[ WARN ] --buyer-id replaces the buyer's VAT number DE450511115 from the draft
```

Faktura bez VAT, niezapisana jako usługa UE, dla nabywcy z numerem VAT UE (innym
niż `PL` i `XI`). Zob. „Usługa dla firmy z innego kraju UE” niżej.

```
[ WARN ] the buyer has an EU VAT number: a service to a business in another EU country is supplied where the buyer is (art. 28b ustawy o VAT) and is outside Polish VAT; --eu-service writes that invoice (np II, odwrotne obciążenie)
```

Część szkiców jest odrzucana, a nie tylko ostrzegana. Wartość w polu liczbowym,
która nie jest liczbą (`"two"`, `"NaN"`, `"1 000"`), kończy się błędem z nazwą
pola i tekstem:

```
Error: faktura.json: items[1].quantity: "two" is not a number
```

Wiersz `not set` wymienia też identyfikator podatkowy nabywcy, gdy faktura
go nie ma (`buyer tax id (--buyer-id)`): nabywca jest wtedy oznaczony jako
podmiot bez identyfikatora.

### Konwersja i wysyłka jednym poleceniem

```bash
ksef convert --send faktura.json
```

`convert --send` zapisuje fakturę jako `faktura.xml` obok pliku źródłowego,
pokazuje jej podsumowanie i pyta, czy ją wysłać. Wysyła tylko po odpowiedzi
`y` albo `yes`. Każda inna odpowiedź, np. `n`, wypisuje „Not sent” z poleceniem,
które wyśle plik później, i kończy się kodem 0. Brak odpowiedzi, na przykład
w skrypcie, kończy się błędem i faktura nie jest wysyłana. Pytanie idzie na
stderr.

Gdy w `ksef.conf` ustawiono `nip`, NIP sprzedawcy na fakturze musi być taki sam.
Jeśli nie jest, `convert --send` odmawia przed pytaniem i przed jakimkolwiek
zapytaniem do KSeF.

Przed zapisaniem czegokolwiek `convert --send` porównuje datę faktury z dzisiejszą,
tak jak `send`. Faktura z datą późniejszą niż dziś kończy się błędem: plik nie
powstaje i nic nie jest wysyłane. Faktura z datą wcześniejszą dostaje przed
pytaniem to samo `[ WARN ]` co w `send`.

Pliku faktury, która ma już UPO, `convert` nie nadpisuje: gdy istnieje
`WYNIK.upo.xml`, odmawia, z `--send` i bez. Odmawia też zapisu do `WYNIK.xml`,
który jest tym samym plikiem co `FAKTURA`, także pod inną nazwą (dowiązanie
symboliczne, ścieżka z `./`).

Gdy `WYNIK.xml` istnieje, a szkic od tamtej pory się nie zmienił, `convert`
zostawia plik bez zmian i mówi o tym jednym wierszem `[ INFO ]`. Obie wersje
różnią się tylko czasem, który program wpisuje w `DataWytworzeniaFa`, i tego nie
porównuje. Dlatego po `convert --send`, które zakończyło się niepewnie, to samo
polecenie wysyła te same bajty, a odpowiedź KSeF „duplikat" przynosi UPO.

Gdy `WYNIK.xml` istnieje i różni się od nowej konwersji, `convert` pyta, zanim
zastąpi plik. Pytanie idzie na stderr, a domyślna odpowiedź to nie:

```
faktura.xml exists and differs from this conversion; if it was sent, keep it (ksef status). Replace it? [y/N]
```

- `--yes` (albo `-y`) odpowiada na to pytanie „tak". Nie odpowiada na „Send it
  to KSeF?"; to pytanie zawsze pada.
- Po `n` albo samym Enterze `convert` kończy się kodem 1 i mówi „faktura.xml left
  as it was; nothing converted or sent". Plik zostaje bez zmian.
- Bez terminala, na którym można zapytać (standardowe wejście to `/dev/null`,
  jak w cronie), odmawia z kodem 2 i niczego nie zapisuje. Uruchom go w
  terminalu albo podaj `--yes`. Odpowiedź może przyjść potokiem:
  `echo y | ksef convert ...`.

Regularnie używane opcje można wpisać raz do `ksef.conf`. Wiersz poleceń zawsze
wygrywa, także z wartością, która wyłącza opcję: `--paid=false` anuluje `--paid`
z `ksef.conf`. `--rate` albo `--rate-date` w wierszu poleceń zastępuje obie te
opcje z `ksef.conf`, tak samo `--paid` albo `--paid-date`. Wartości ze spacją
ujmij w cudzysłów, np. `--place "Nowy Sącz"`:

```
convert_options=--sale-date prev-month-end --paid
```

`--send`, `--yes` i `-y` dotyczą jednego uruchomienia, nie ustawienia domyślnego:
w `convert_options` kończą się błędem. Opcja dobra tylko dla jednej faktury
(`--buyer-id`, `--due-date`, `--exemption`, `--place`, `--rate`, `--paid-date`
i `--sale-date` z konkretną datą) daje tam ostrzeżenie, bo działa na każdy
szkic. `--sale-date prev-month-end` go nie daje.

```
[ WARN ] convert_options sets --due-date, --place, which applies to every invoice converted - give per-invoice options on the command line
```

Po konwersji `convert` pokazuje podsumowanie faktury: numer, daty, strony,
pozycje, kwotę z kursem i płatność. Wiersz `extra` wymienia dodatkowe
opisy, a `not set` opcjonalne wartości, których nie ustawiono.

### Usługa dla firmy z innego kraju UE

`--eu-service` tworzy fakturę za usługę świadczoną na rzecz firmy w innym
państwie członkowskim UE, opodatkowaną tam i rozliczaną przez nabywcę: poza
polskim VAT na podstawie art. 28b i art. 100 ust. 1 pkt 4 ustawy o VAT. Bez tej
opcji `convert` potrafi zapisać taką fakturę tylko jako zwolnioną, a zwolniona
faktura dla nabywcy z numerem VAT UE (innym niż `PL` i `XI`) dostaje
ostrzeżenie, które odsyła tutaj:

```
[ WARN ] the buyer has an EU VAT number: a service to a business in another EU country is supplied where the buyer is (art. 28b ustawy o VAT) and is outside Polish VAT; --eu-service writes that invoice (np II, odwrotne obciążenie)
```

Według art. 28b miejscem świadczenia usługi dla podatnika jest miejsce, w którym
nabywca ma siedzibę, więc sprzedaż jest poza polskim VAT, a nie zwolniona na
podstawie art. 113.

```bash
ksef convert --eu-service --sale-date 2026-11-30 faktura.json faktura.xml
```

W porównaniu z fakturą zwolnioną opcja zmienia:

| Element                  | Faktura zwolniona       | Z `--eu-service`           |
|--------------------------|-------------------------|----------------------------|
| `Podmiot1`               | bez prefiksu            | `PrefiksPodatnika` `PL`    |
| suma netto               | `P_13_7`                | `P_13_9`                   |
| `P_12` każdego wiersza   | `zw`                    | `np II`                    |
| `Adnotacje`, `P_18`      | `2`                     | `1`                        |
| `Zwolnienie`             | `P_19` i `P_19A`        | `P_19N` = `1`              |

Wiersze każdej faktury, także zwolnionej, niosą cenę jednostkową netto i
wartość netto (`P_9A`, `P_11`), tak jak przy VAT. `P_9B` i `P_11A` są tylko dla
metody brutto z art. 106e ust. 7 i 8, która liczy podatek od wartości brutto;
`convert` jej nie używa. Usługa UE wymaga wartości netto, bo faktura z art. 106a
pkt 2 lit. a może pominąć tylko dane z art. 106e ust. 1 pkt 10 i 12-14 (ust. 5
pkt 1), a nie cenę netto (pkt 9) ani wartość netto (pkt 11). Nabywca jest zapisany
przez `KodUE` i `NrVatUE`. Reszta jest taka jak na fakturze bez VAT.
Podsumowanie pokazuje różnicę w jednym wierszu:

```
[  OK  ] wrote faktura.xml
  invoice: FV/2026/11/1, issued 2026-12-01, sale 2026-11-30
  seller:  Jan Kowalski, NIP 1234563218
  buyer:   Beispiel GmbH, VAT DE450511115
  item:    Consulting, 10 m-c x 100.00
  total:   1000.00 EUR at 4.2
  VAT:     np II, outside Polish VAT (art. 100 ust. 1 pkt 4), reverse charge
  not set: paid (--paid)
```

Przepisy, na których to się opiera:

- Faktura zawiera wyrazy „odwrotne obciążenie” (art. 106e ust. 1 pkt 18),
  numer sprzedawcy z prefiksem `PL` oraz numer VAT UE nabywcy (pkt 24).
- Sprzedawca musi być zarejestrowany jako podatnik VAT-UE (art. 97 ust. 3
  pkt 2), także gdy korzysta ze zwolnienia z art. 113. Broszura Ministerstwa
  Finansów o FA(3) wiąże `PrefiksPodatnika` z art. 97 ust. 10 pkt 2 i 3.

`convert` odmawia z podaniem przyczyny, gdy nabywca nie ma numeru VAT UE
(polski NIP, numer spoza UE i opcja `--buyer-id` oznaczają jego brak), razem
z `--exemption` oraz dla faktury z VAT.
Odmawia też, gdy numer VAT nabywcy zaczyna się od `XI` (Irlandia Północna): ten
prefiks dotyczy tylko towarów, a usługa dla firmy w Irlandii Północnej nie jest
usługą z art. 100 ust. 1 pkt 4.

Program nie rozstrzyga, czy dana sprzedaż jest taką usługą. Miejsce
świadczenia, status nabywcy jako podatnika i rejestrację VAT-UE sprawdzasz
Ty i Twój księgowy.

Przejrzyj wynikowy XML przed wysyłką. Za treść faktury odpowiada jej
wystawca.

Fakturę zwolnioną, która jest już w KSeF, a powinna być taką usługą, zmienia
w nią faktura korygująca; zob. [Korekta faktury zwolnionej](correct.md).
