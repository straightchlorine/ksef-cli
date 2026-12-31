<h1 align="center">ksef-cli</h1>

<div align="center">

[Dokumentacja](https://ksef.piotrkrzysztof.dev) &middot; [Documentation (EN)](https://ksef.piotrkrzysztof.dev/en/) &middot; [English](README.en.md) &middot; [Codeberg](https://codeberg.org/piotrkrzysztof/ksef-cli) &middot; [GitHub](https://github.com/straightchlorine/ksef-cli)

Wysyłanie faktur do KSeF z wiersza poleceń.

</div>

<p align="center">
  <img src="docs/send.png"
       alt="Terminal: ksef send wysyła faktura.xml do KSeF, wypisuje nadany numer KSeF, podsumowanie faktury na 4600 EUR, plik UPO i link do weryfikacji."
       width="800">
</p>

<p align="center"><sub>Dane przykładowe, odpowiedzi z atrapy KSeF.</sub></p>

Należy podać gotowy plik XML faktury FA(3). `ksef` następnie loguje się tokenem,
szyfruje fakturę, wysyła ją i czeka, aż KSeF ją przyjmie.

Na koniec zapisuje UPO obok faktury i wypisuje numer KSeF wraz z publicznym linkiem
do weryfikacji.

Narzędzie nie tworzy faktur od zera!

## Funkcje

- Wysyła gotowy XML FA(3) i zapisuje UPO jako `faktura.upo.xml`
- Wypisuje numer KSeF i publiczny link faktury
- Pokazuje faktury wystawione w danym roku i pobiera je z KSeF
- Działa ze środowiskiem testowym, demo i produkcyjnym
- Zamienia fakturę z [Invoify](https://github.com/al1abb/invoify) (eksport JSON
  lub XML) na XML FA(3): zwolnioną z VAT (art. 113) albo ze stawką 23, 8 lub 5%
- Zapisuje fakturę korygującą, na razie dla jednego przypadku: faktury wysłanej
  jako zwolniona, która powinna być usługą dla firmy z UE (`ksef correct`)
- Dla faktur w walucie obcej pobiera kurs średni z publicznego API NBP

## Jak zacząć?

Potrzebny jest Go 1.26 lub nowszy oraz token z Aplikacji Podatnika KSeF
(zakładka "Tokeny").

```bash
go install codeberg.org/piotrkrzysztof/ksef-cli/cmd/ksef@latest

export KSEF_TOKEN='...'    # token z Aplikacji Podatnika
ksef init test             # tworzy ~/.config/ksef.conf
ksef selfcheck             # sprawdza szyfrowanie i logowanie
ksef send faktura.xml      # wysyła fakturę, zapisuje faktura.upo.xml
ksef list                  # faktury wystawione w tym roku
ksef pull NUMER_KSEF       # pobiera fakturę zapisaną w KSeF
```

<p align="center">
  <img src="docs/list.png"
       alt="Terminal: ksef list pokazuje siedem faktur wystawionych w 2026 roku: datę, numer, kwotę brutto, nabywcę, tryb i numer KSeF."
       width="800">
</p>

<p align="center"><sub>Dane przykładowe, odpowiedzi z atrapy KSeF.</sub></p>

Zacznij od środowiska testowego. Zmiana na środowisko produkcyjne powinna nastąpić
dopiero po zweryfikowaniu poprawności informacji na instancji testowej.

Pamiętać należy, że każdy wpis na produkcyjną witrynę KSeF ma konsekwencje prawne.
Zgodnie z [oświadczeniem Ministerstwa Finansów](https://www.gov.pl/web/finanse/przedluzenie-odroczenia-kar-za-bledy-w-stosowaniu-ksef-do-konca-2027-r),
kary pieniężne za błędy w stosowaniu systemu mają nie być egzekwowane do końca
2027 roku. Ustawa przedłużająca odroczenie została uchwalona i 27 listopada
2026 roku przekazana Prezydentowi, a 27 listopada 2026 roku nie była jeszcze
opublikowana w Dzienniku Ustaw.

KSeF jest [obowiązkowy](https://ksef.podatki.gov.pl/informacje-ogolne-ksef-20/zakres-obowiazkowego-ksef)
od 1 lutego 2026 roku dla największych podatników i od 1 kwietnia 2026 roku
dla pozostałych. Do 31 grudnia 2026 roku podatnik, którego faktury wystawiane
poza KSeF nie przekraczają 10 000 zł miesięcznie, może jeszcze wystawiać je
poza KSeF ([źródło](https://ksef.podatki.gov.pl/ponizej-10-000-zl/)). Od 1
stycznia 2027 roku obowiązek dotyczy wszystkich.

## Dokumentacja

Konfiguracja, token, opis poleceń i środowisk: <https://ksef.piotrkrzysztof.dev>.
Ta sama dokumentacja po angielsku: <https://ksef.piotrkrzysztof.dev/en/>.

---

<div align="center">

Bogu samemu - cześć i chwała na wieki wieków.

</div>
