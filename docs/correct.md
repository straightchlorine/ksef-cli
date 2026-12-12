---
title: "Korekta faktury zwolnionej na usługę UE"
description: "ksef correct koryguje jeden przypadek: fakturę wysłaną jako zwolniona, która powinna być usługą dla firmy z UE (np II). Opcje, odmowy i plik wynikowy."
---

# Korekta faktury zwolnionej

## `ksef correct [OPCJE] ORYGINAŁ.xml NUMER_KSEF WYNIK.xml`

Zapisuje fakturę korygującą (KOR) do faktury zwolnionej z VAT, która jest
już w KSeF, a powinna być [usługą dla firmy z innego kraju UE](invoify.md#usuga-dla-firmy-z-innego-kraju-ue):
`np II`, suma w `P_13_9`, odwrotne obciążenie, numer VAT UE nabywcy. Pozycje i
kwoty zostają, oryginał jest pokazany w pierwotnej postaci, a suma faktury
(`P_15`) wynosi 0. `ORYGINAŁ.xml` to faktura w postaci, w jakiej ją wysłano, a
`NUMER_KSEF` to jej numer w KSeF (pokazuje go `ksef list`).

To na razie jedyna korekta, którą polecenie zapisuje. Nie służy do zmiany
kwot, pozycji, dat ani danych stron (poza identyfikatorem nabywcy), nie
koryguje faktury do zera i nie koryguje faktury, której nie ma w KSeF.

Polecenie nie czyta konfiguracji i nie łączy się z żadnym serwerem. Wynik
trafia do `WYNIK.xml`; wysyła go dopiero `ksef send`.

```bash
ksef correct faktura.xml 1234563218-20261201-ABCDEF123456-AB korekta.xml
ksef send korekta.xml
```

Pierwszy wiersz idzie na standardowe wyjście, reszta podsumowania na
standardowe wyjście błędów:

```
[  OK  ] wrote korekta.xml
  fixes:   FV/2026/11/1, issued 2026-12-01, KSeF 1234563218-20261201-ABCDEF123456-AB
  writes:  FV/2026/11/1-KOR, issued 2026-12-12
  changes: zw to np II (art. 100 ust. 1 pkt 4), the sum 1000.00 EUR from P_13_7 to P_13_9, reverse charge (P_18), P_19N: no exempt supply
  amounts: unchanged, P_15 0.00
  period:  the correction is dated in the period of the original invoice, 2026-12-01 (TypKorekty 1), not in that of today
Review it, then: ksef send korekta.xml
```

`ksef send` pokazuje pozycje korekty jako `before` (taka, jaka była) i `after`.

Numer KSeF musi mieć postać `1234567890-12345678-123456789012-12`, a jego
pierwsze dziesięć cyfr to NIP sprzedawcy z oryginału.

### Opcje

| Opcja                  | Znaczenie                                            |
|------------------------|------------------------------------------------------|
| `--buyer-vat CC123...` | Numer VAT UE nabywcy, z kraju jego adresu. Wymagany, |
|                        | gdy oryginał oznacza nabywcę innym identyfikatorem   |
|                        | albo wcale.                                          |
| `--date DATA`          | Data wystawienia korekty, nie późniejsza niż dziś.   |
|                        | Domyślnie dziś. Wcześniejsza data: KSeF zapisze      |
|                        | fakturę jako Offline.                                |
| `--number NUMER`       | Numer korekty. Domyślnie numer oryginału z końcówką  |
|                        | `-KOR`.                                              |
| `--reason TEKST`       | Przyczyna korekty. Domyślnie tekst, który mówi, co   |
|                        | korekta zmienia; `""` pomija ją.                     |
| `--yes`, `-y`          | Odpowiada „tak” na pytanie przed zastąpieniem        |
|                        | różniącego się `WYNIK.xml`.                          |

Domyślna przyczyna to „Korekta oznaczenia: usługa świadczona poza terytorium
kraju (art. 28b), odwrotne obciążenie”. Gdy korekta zmienia nabywcę, dochodzi
„; dane nabywcy (numer VAT UE)”, a gdy oryginał podawał cenę i wartość jako
brutto, „; kwoty netto w P_9A i P_11”.

### Co zmienia korekta

Sprzedawca, pozycje, kwoty, data sprzedaży (`P_6`) albo okres sprzedaży
(`OkresFa`) i kurs zostają takie jak w oryginale, a nabywca też, chyba że
`--buyer-vat` zmienia jego identyfikator (zob. [Nabywca](#nabywca)). Gdy
oryginał nie ma ani `P_6`, ani `OkresFa`, korekta zapisuje `P_6` z dniem
wystawienia oryginału: bez `P_6` datą sprzedaży jest data wystawienia samego
dokumentu, a korekta jest wystawiona innego dnia. Zmienia się:

| Element              | Oryginał                       | Korekta                                          |
|----------------------|--------------------------------|--------------------------------------------------|
| `Podmiot1`           | bez prefiksu                   | `PrefiksPodatnika` `PL`                          |
| `Podmiot2`           | `KodKraju` i `NrID` albo       | `KodUE` i `NrVatUE` (tylko z nowym               |
|                      | `BrakID`                       | identyfikatorem nabywcy)                         |
| `IDNabywcy`          | brak                           | `1` w `Podmiot2` i `Podmiot2K` (tylko z nowym    |
|                      |                                | identyfikatorem nabywcy)                         |
| `Podmiot2K`          | brak                           | nabywca taki, jaki był (tylko z nowym            |
|                      |                                | identyfikatorem nabywcy)                         |
| `P_1`                | data oryginału                 | dziś albo `--date`                               |
| `P_2`                | numer oryginału                | numer oryginału z `-KOR` albo `--number`         |
| `P_13_7`             | suma netto                     | ta sama suma ze znakiem minus                    |
| `P_13_9`             | brak                           | suma netto                                       |
| `P_15`               | suma                           | `0.00`                                           |
| `Adnotacje`, `P_18`  | `2`                            | `1`                                              |
| `Zwolnienie`         | `P_19` i `P_19A`               | `P_19N` = `1`                                    |
| `RodzajFaktury`      | `VAT`                          | `KOR`                                            |
| `PrzyczynaKorekty`   | brak                           | przyczyna korekty, chyba że `--reason ""`        |
| `TypKorekty`         | brak                           | `1`                                              |
| `DaneFaKorygowanej`  | brak                           | `DataWystFaKorygowanej`, `NrFaKorygowanej`,      |
|                      |                                | `NrKSeF` = `1` i `NrKSeFFaKorygowanej`           |
| `FaWiersz`           | pozycja jeden raz, `zw`        | pozycja dwa razy pod tym samym `NrWierszaFa`:    |
|                      |                                | najpierw taka, jaka była (`zw`, `StanPrzed` =    |
|                      |                                | `1`), potem z `np II`                            |

`TypKorekty` `1` oznacza, że korekta skutkuje w dacie faktury pierwotnej:
polecenie mówi o tym w podsumowaniu (`period`). Płatności i warunków transakcji
z oryginału korekta nie powtarza; podsumowanie mówi o tym wierszem
`not repeated`.

### Nabywca

Nabywca musi mieć numer VAT UE. Gdy oryginał już go ma, `--buyer-vat` nie jest
potrzebne, a jeśli go podasz, musi być tym samym numerem. Gdy oryginał oznacza
nabywcę innym identyfikatorem (`--buyer-id` w `convert`) albo wcale, podaj
numer w `--buyer-vat`, np. `DE123456789`. Spacje i wielkość liter nie mają
znaczenia, a prefiks musi być prefiksem kraju z adresu nabywcy (grecki `EL`
pasuje do kraju `GR`). Grecki numer można podać z `EL` albo `GR`; trafia do
faktury z `EL`. Korekta zapisuje wtedy nabywcę z numerem VAT UE, a
dawny identyfikator zostaje w `Podmiot2K`, powiązany z nowym przez
`IDNabywcy`. Podsumowanie mówi, co się zmieniło:

```
  buyer:   id HRB 12345 to EU VAT DE123456789
```

Dla nabywcy bez identyfikatora wiersz brzmi `no id to EU VAT DE123456789`.

Nabywcy oznaczonego polskim NIP-em korekta nie zmieni. Polecenie odmawia:

```
Error: the original names the buyer by NIP 2222222222; a buyer NIP cannot be changed by a correction - correct the invoice to zero and issue a new one
```

Brakujący `--buyer-vat` kończy się błędem z kodem 2:

```
Error: the original does not name the buyer by an EU VAT number - give it with --buyer-vat, such as DE123456789 (usage: ksef correct [OPTIONS] ORIGINAL.xml KSEF_NUMBER OUT.xml)
```

### Data i numer

Bez `--date` korekta ma dzisiejszą datę, według dnia w Polsce, a numer
oryginału z końcówką `-KOR`.

- **Wcześniejsza data.** Plik powstaje, a `ksef correct` ostrzega, że KSeF
  zapisze fakturę jako Offline z tą datą jako datą wystawienia. Ostrzeżenie
  jest takie samo jak przy `send`; zob. [Data faktury](commands.md#data-faktury).

  ```
  [ WARN ] the invoice is dated 2026-12-05 and sent 2026-12-12: KSeF will record it as Offline with 2026-12-05 as its issue date; an invoice dated earlier has to reach KSeF by the next working day after the day it was issued (art. 106nda ust. 2 of the VAT act)
  ```

- **Późniejsza data.** Błąd, plik nie powstaje:

  ```
  Error: --date 2026-12-20 is after today, 2026-12-12: KSeF rejects an invoice dated later than the day it arrives
  ```

- **Data przed datą oryginału.** Błąd, plik nie powstaje:

  ```
  Error: the correction is dated 2026-11-20, before the invoice it corrects, 2026-12-01
  ```

`--date` podaje się jako RRRR-MM-DD. Numer i przyczyna mogą mieć co najwyżej
256 znaków.

Numer korekty nie może być numerem oryginału: `--number` z numerem
oryginału kończy się błędem („a correction needs a number of its own”).

### Czego polecenie odmawia

Odmowa nie zostawia pliku, a komunikat nazywa powód, często element faktury.
Kod wyjścia to 1; 2 dla błędów użycia: złej liczby argumentów, numeru KSeF
innego sprzedawcy i każdej odmowy dla `--buyer-vat`.

- **Argumenty.** Inna liczba argumentów niż trzy; numer, który nie jest
  numerem KSeF; numer KSeF innego sprzedawcy niż ten z oryginału; `WYNIK.xml`
  będący tym samym plikiem co `ORYGINAŁ.xml`.
- **Faktura, której nie ma co korygować.** Faktura, która jest już usługą UE
  (`np II`): „there is nothing to correct”. Faktura inna niż FA(3), inna niż
  podstawowa (`VAT`), bez pozycji, z pozycją o stawce innej niż `zw`, z
  odwrotnym obciążeniem w `P_18`.
- **Faktura z elementem, który korekta by pominęła.** Reguła: polecenie
  odmawia przy każdym elemencie oryginału, którego korekta nie przenosi, i
  nazywa go razem z elementem, w którym leży, np. „FaWiersz has Indeks, which
  the correction would drop”. Przykłady: indeks, GTIN albo PKWiU pozycji,
  numer EORI, WZ, procedura marży. Odmawia też, między innymi, przy
  `Podmiot3`, `TP`, `AdresKoresp`, `NrKlienta` nabywcy, `P_6A`, `UU_ID`, `GTU`
  albo `Procedura`
  pozycji, `KRS`, `BDO` albo `PelnaNazwa` w rejestrach stopki; więcej niż
  jednym elemencie `Informacje` lub `Rejestry` stopki albo `DaneKontaktowe`
  strony; `P_16`, `P_17`, `P_18A` albo `P_23` innych niż `2`; `JST` albo `GV`
  nabywcy innych niż `2`; numerach pozycji innych niż kolejne od 1 do n.
  Wyjątek: płatność i warunki transakcji są przyjmowane, ale nie powtarzane.
- **Faktura, w której korekta zmieniłaby kwotę.** Wartość pozycji, która nie
  jest iloczynem ilości i ceny; pozycja, która ma pola netto i brutto naraz
  (`P_9A` z `P_9B` albo `P_11` z `P_11A`); `P_13_7` albo `P_15` inne niż suma
  pozycji; pozycja bez ilości, ceny albo wartości; pozycje z różnymi kursami
  waluty.
- **Nabywca.** Polski NIP nabywcy; identyfikator nabywcy z innego kraju niż
  kraj jego adresu; `--buyer-vat`, który nie jest numerem VAT UE, pochodzi z
  innego kraju niż adres nabywcy albo różni się od numeru, który oryginał już ma.
- **Data i numer.** Jak wyżej.

### Plik wynikowy

- `WYNIK.xml` nie może być tym samym plikiem co `ORYGINAŁ.xml`, także pod
  inną nazwą (dowiązanie symboliczne, ścieżka z `./`).
- Gdy obok `WYNIK.xml` jest `WYNIK.upo.xml`, plik był już wysłany i polecenie
  odmawia, z `--yes` też: „was already sent”. Podaj inny plik.
- Gdy `WYNIK.xml` istnieje i jest tą samą korektą, zostaje bez zmian, a
  polecenie mówi o tym jednym wierszem `[ INFO ]`. Porównanie pomija czas w
  `DataWytworzeniaFa`. Bez `--date` korekta ma dzisiejszą datę, więc ta sama
  korekta z innego dnia jest już inna.
- Gdy `WYNIK.xml` istnieje i się różni, polecenie pyta na standardowym wyjściu
  błędów, a domyślna odpowiedź to nie:

  ```
  korekta.xml exists and differs from this correction; if it was sent, keep it (ksef status). Replace it? [y/N]
  ```

  `--yes` (albo `-y`) odpowiada „tak”. Po `n` albo samym Enterze polecenie
  kończy się kodem 1 i mówi „korekta.xml left as it was; nothing corrected or
  sent”. Gdy stdin to /dev/null albo kończy się bez odpowiedzi (cron,
  zamknięty potok), polecenie odmawia z kodem 2 i niczego nie zapisuje:
  uruchom je w terminalu, podaj odpowiedź przez potok albo podaj `--yes`.

Program nie rozstrzyga, czy dana sprzedaż jest usługą, o której mowa w art. 28b
i art. 100 ust. 1 pkt 4. Miejsce świadczenia, status nabywcy jako podatnika i
rejestrację VAT-UE sprawdzasz Ty i Twój księgowy.

Przejrzyj wynikowy XML przed wysyłką. Za treść faktury odpowiada jej
wystawca.
