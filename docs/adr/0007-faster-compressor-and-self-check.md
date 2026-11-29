# 0007 Szybszy kompresor i samokontrola pisarza

Status: przyjęta · 2026-11-27 (decyzja właściciela: przepisać kompresor przed pierwszym wydaniem pisarza
i dodać samokontrolę; po pomiarze i znalezisku fuzzingu tego samego dnia: samokontrola domyślnie włączona
z nazwaną opcją wyłączenia, limity czytnika nie są limitami pisarza)

## Kontekst

Pomiar z `klauspost/compress` (commit `252d5e3`) pokazał, że nasz zapis jest od 2,5 do 4,7 raza wolniejszy.
Kompresor z ADR 0005 szukał dopasowań w łańcuchach skrótów, do 32 kandydatów na pozycję, i na każdą pozycję
przechodził przez kilka wywołań funkcji. Profil: 59% czasu w przeszukiwaniu łańcucha, 20% we wpisach do
łańcuchów, 8% w przesuwaniu bufora.

Pisarz nie ma jeszcze wydania ani piszącego konsumenta, więc bajty wyjścia można zmienić bez kosztu dla nikogo.
Właściciel zdecydował 2026-11-27 zrobić to teraz, w trzech krokach: tablice bez łańcuchów i większy bufor,
przepisana pętla główna, samokontrola pisarza. Zastępuje to pkt 1, 6 i 7 ADR 0005 oraz liczbę z jego pkt 2;
pozostałe punkty (bajty jako kontrakt, bloki, kody Huffmana, pełne kody) obowiązują bez zmian.

## Decyzje

### Kompresor (`internal/deflate`)

1. **Dwie tablice skrótów zamiast łańcuchów.** Krótka (2^15 pozycji) pamięta ostatnią pozycję o tych samych
   czterech bajtach, długa (2^17) o tych samych ośmiu. Pozycja ma więc najwyżej dwóch kandydatów: długi zwykle
   zgadza się dalej, krótki jest bliżej. Reguły wyboru są stałe:
   - najpierw kandydat długi; krótkiego sprawdzamy tylko wtedy, gdy długi dał mniej niż 8 bajtów;
   - przy równej długości wygrywa bliższy, bo jego odległość ma krótszy zapis;
   - najkrótsze dopasowanie ma cztery bajty; takie, które leży dalej niż 2048 bajtów, jest pomijane, bo kosztuje
     więcej niż cztery literały;
   - z pozycji objętych dopasowaniem do obu tablic trafiają 64 ostatnie (wszystkie: 0,2% mniej na tekście, ale
     dane z długimi powtórzeniami dwa razy wolniej).
   Nadal jeden algorytm, stałe parametry, żadnych poziomów.
2. **Odroczony wybór zostaje** (RFC 1951, rozdz. 4), z progiem 32 zamiast 64: dopasowanie krótsze niż 32 bajty
   czeka jedną pozycję i ustępuje dłuższemu. Na danych bez dopasowań przeskok bez szukania działa jak dotąd
   (o jedną pozycję więcej po każdych 32 pudłach), ale najwyżej 32 pozycje naraz zamiast 8: dane, których nie da
   się skompresować, idą o 13% szybciej, a tekst przeplatany takimi danymi rośnie o 0,1%.
3. **Dopasowanie jest rozszerzane wstecz.** Tablice pamiętają tylko ostatnią pozycję, więc początek powtórzenia
   bywa znaleziony kilka bajtów za późno. Literały stojące tuż przed dopasowaniem w tym samym bloku, które
   zgadzają się z bajtami przed kandydatem, są cofane i wchodzą do dopasowania. Zysk na prawdziwych plikach:
   około 1% rozmiaru bez kosztu czasu.
4. **Jedna pozycja na obrót pętli, stan w zmiennych lokalnych.** Osiem bajtów wczytanych raz daje oba skróty
   i porównanie z kandydatami; na pozycję nie ma wywołań funkcji. Częstości symboli są liczone na bieżąco,
   a bity bloku zapisywane po osiem bajtów naraz. Blok kończy się tylko w chwili, w której żadne dopasowanie nie
   jest odroczone, więc granica bloku jest zawsze bieżącą pozycją.
5. **Bufor wejścia 1 MiB zamiast 128 KiB, a `Reset` nie czyści tablic.** Większy bufor oznacza, że dane
   i tablice przesuwa się raz na około 950 KiB wejścia, nie raz na 64 KiB. Nowy strumień zaczyna się w buforze za
   danymi poprzedniego, a pozycja sprzed jego początku nie jest kandydatem, tak samo jak brak pozycji. Dzięki
   temu mały wpis nie płaci za czyszczenie 640 KiB tablic. Rozmiar bufora i miejsce strumienia w buforze nie
   wpływają na bajty wyjścia (`TestBufferPositionIndependence`, `TestFarthestMatchAcrossMove`, `FuzzDeflate`).
   Koder zajmuje około 1,8 MiB (dotąd 0,5 MiB).
6. **Bajty wyjścia zmieniły się raz, przy tej przebudowie.** Wzorce w obu `testdata/golden.tsv` zostały
   zastąpione; żadne wydanie nie zawierało poprzednich. Kontrakt z ADR 0005 pkt 2 obowiązuje dalej, z jedną
   liczbą zmienioną: pozycja jest kodowana, gdy ma przed sobą 266 bajtów (najdłuższe dopasowanie i osiem bajtów
   skrótu) albo strumień się kończy. Te same skróty na go1.26.0, go1.26.6 i go1.27.0 (darwin/arm64, 2026-11-27).

### Pisarz (`zipwriter`)

7. **Pisarz dekoduje każdy własny strumień DEFLATE i porównuje wynik z treścią wpisu (ZW-011).** To, co
   wychodzi z naszego dekodera, musi być treścią podaną przez wywołującego, a strumień musi kończyć się ze swoim
   ostatnim bajtem. Inaczej: `write-self-check`.
   - Sposób porównania (uzupełnienie z 2026-11-28, po uwadze właściciela, że kontrola nie powinna opierać się
     na tym, że błąd jest mało prawdopodobny): `Add` ma całą treść, więc porównuje bajty i jego wynik nie zależy
     od żadnej sumy; koszt jest ten sam co liczenia CRC-32. Wpis z `Create` treści nie dostaje w całości, więc
     kontrola trzyma jej kopię do chwili, w której dekoder ją odczyta, i też porównuje bajty (decyzja
     właściciela po pomiarze z pkt 10). Wcześniej porównywane były rozmiar i CRC-32. Testy: `TestSelfCheck`
     dla obu sposobów podania treści, `TestSelfCheckQueue` dla kolejki.
   - Po co: błąd kompresora nie jest odrzuceniem, tylko archiwum, które rozpakowuje się do czegoś innego. Testy
     i fuzzing zmniejszają to ryzyko, samokontrola je zamyka po stronie zapisu: złe dane nie wychodzą bez błędu.
   - `Add` sprawdza przed zapisem czegokolwiek, więc po błędzie archiwum da się dokończyć bez tego wpisu. Wpis
     z `Create` jest w chwili sprawdzenia już zapisany, więc błąd jest trwały.
   - Dekoder ciągnie wejście sam i nie umie czekać na jego dalszy ciąg. Dla wpisu strumieniowego bajty
     kompresora czekają więc w kolejce, a dekoder pracuje tylko wtedy, gdy czeka ich co najmniej 128 KiB: jedno
     jego wywołanie dekoduje najwyżej okno (32 768 bajtów treści) i zużywa przy tym mniej niż 75 000 bajtów
     strumienia (rachunek przy stałej `checkReserve`). Gdyby rachunek zawiódł, kontrola kończy się błędem,
     nie milczeniem. Pamięć: do około 200 KiB kolejki strumienia i dekoder (około 50 KiB) na pisarza, do tego
     kolejka treści wpisu z `Create` (pkt 10).
   - Kontrola kosztuje około połowy szybkości zapisu wpisów kompresowanych (nasz dekoder jest tylko około
     1,7 raza szybszy od kompresora; pomiar w pkt 9). Decyzja właściciela z 2026-11-27: **domyślnie włączona,
     wyłączana nazwaną opcją** `Options.SkipSelfCheck`, podawaną przez `NewWithOptions`; `New` zostaje i znaczy
     opcje domyślne. Opcja jest dla wywołującego, który sprawdza archiwum inaczej, na przykład czytając je po
     zapisie. Nie zmienia bajtów archiwum (`TestSkipSelfCheck`, `FuzzRoundTrip`), więc inaczej niż poluzowania
     czytnika nie zostawia śladu w wyniku: nie ma czego oznaczać.
8. **Limity czytnika nie są limitami pisarza.** `FuzzRoundTrip` pokazał 2026-11-27, że pisarz zapisuje nazwę
   dłuższą niż 4096 bajtów (format pozwala na 65 535), a czytnik z domyślnymi opcjami odrzuca takie archiwum
   (`limit-name-length`). To samo dotyczy pozostałych limitów: ponad 65 536 wpisów, katalog ponad 64 MiB, wpis
   ponad 1 GiB, łącznie ponad 4 GiB czytanej treści. Limity bronią czytającego przed wrogim wejściem i ustawia
   je czytający; pisarz zapisuje dane, którym wywołujący ufa, i ma zapisać wszystko, co format mieści (po to
   jest ZIP64). Decyzja właściciela: pisarz zostaje bez zmian, ZW-007 mówi „o ile archiwum mieści się
   w limitach czytnika”, dokumentacja pakietu wymienia limity domyślne, a testy czytają z limitem nazwy
   podniesionym do granicy formatu. Odrzucone: limit 4096 bajtów nazwy w pisarzu (zamyka jeden z pięciu
   limitów) i własne limity pisarza równe domyślnym czytnika (pisarz odmawiałby wpisu ponad 1 GiB).

### Pomiar

9. Wynik `tools/bench` po tej zmianie jest w `docs/comparison.md` i `docs/results/`; README bierze liczby stamtąd.
   Commit `1d5412e`, Apple M4, mediana z 7 przebiegów, zapis z samokontrolą / bez niej / `klauspost/compress`:
   znaczniki 180 / 272 / 335 MB/s (poprzedni kompresor: 72), wiersze liczb 85 / 116 / 140 (55), szum
   429 / 478 / 6893 (208), zera 1262 / 1936 / 4774 (1153), 100 000 małych wpisów 107 / 158 / 301 (89). Rozmiar
   wobec `compress/flate` na poziomie domyślnym: znaczniki 1,069 (było 1,078), wiersze liczb 1,010 (1,045),
   małe wpisy 1,019 (0,998). Zostaje do zrobienia, jeśli będzie potrzeba: rozpoznawanie danych, których nie
   da się skompresować (tu `klauspost/compress` jest 16 razy szybszy), i szybka ścieżka dekodera, która
   obniżyłaby koszt samokontroli.

10. **Warianty porównania dla `Create`, prototyp z 2026-11-28** (Apple M4, go1.26.6, wpisy przez `Create`
    w kawałkach po 32 KiB, trzy przebiegi po trzy powtórzenia, dane jak w `tools/bench`; prototyp nie jest
    w repozytorium). MB/s dla znaczników / wierszy liczb / szumu / zer / 100 000 małych wpisów:
    - rozmiar i CRC-32 (stan obecny): 205 / 100 / 406 / 1310 / 117;
    - bajty, treść czeka w kolejce do chwili odczytania: 204 / 99 / 411 / 1190 / 117. Kolejka treści miała
      najwyżej 1,8 / 1,4 / 1,1 MiB i 4 KiB dla małych wpisów, ale 32 MiB dla 32 MiB zer: dekoder rusza dopiero
      przy 128 KiB strumienia (`checkReserve`), a zera dają strumień krótszy. Granica to treść, którą mieści
      128 KiB strumienia, czyli do około 130 MiB przy danych kompresowanych 1000 razy;
    - SHA-256 treści i wyniku dekodera: 183 / 93 / 334 / 802 / 108, pamięć stała; wymaga `crypto/sha256` na
      liście dozwolonych importów;
    - bez kontroli: 274 / 128 / 435 / 1940 / 158.
    Mniejszy zapas dekodera (16 KiB przy odczycie po 4 KiB) nie pomógł: kolejka dla zer spadła tylko do 27 MiB,
    a na szumie kontrola skończyła się błędem, więc rachunek zapasu nie przenosi się wprost. Wybór wariantu dla
    Decyzja właściciela z 2026-11-28: **bajty**. Kolejność jego kryteriów: kontrola ma się obronić w walidacji,
    działać szybko i mieć prosty kod; pamięć jest mniej ważna, dopóki przy zwykłych dokumentach jesteśmy daleko
    od zajęcia całego RAM-u. Porównanie bajtów nie zostawia niczego do szacowania, nie kosztuje szybkości i jest
    jednym porównaniem w `step`. Kolejka większa niż 4 MiB jest oddawana przy następnym wpisie. SHA-256
    odrzucone: wolniejsze, nowy import i nadal suma.

11. **Dane, których nie da się skompresować (decyzja właściciela z 2026-11-29).** Profil zapisu szumu
    pokazał, że 61% czasu szło na budowę kodów Huffmana dla każdego bloku 16 384 literałów, 15% na pętlę
    szukania i 9% na kopiowanie. Dwie zmiany:
    - **szybsza budowa kodów:** symbole są porządkowane przez scalanie kluczy „częstość, numer” zamiast przez
      wstawianie, a listy algorytmu package-merge zamieniają się wskaźnikami zamiast kopiować. Klucze są
      różne, więc porządek, a z nim kod, jest ten sam co przedtem: ta część nie zmienia bajtów;
    - **blok surowy:** gdy przeskok doszedł do `maxSkip`, a blok nie ma dopasowania, dalsze literały nie są
      dopisywane do listy symboli. Koder nadal sprawdza te same pozycje co przedtem; pierwsze dopasowanie
      kończy blok surowy i zaczyna zwykły. Na końcu bloku częstości bajtów są liczone z danych (cztery
      liczniki naraz), kody budowane jak zawsze i postać bloku wybierana tym samym rachunkiem w bitach.
      Jeśli wygrywa postać z kodami, literały są zapisywane prosto z bufora. Decyzja o postaci jest więc
      dokładna, bez próbkowania i bez progu „ściśliwości”; jedyna różnica wobec bloku zwykłego to długość:
      blok surowy sięga limitu bajtów (65 535), nie limitu listy (16 384 symbole).
    Pomiar (`tools/bench`, Apple M4, go1.26.6, 32 MiB szumu, z samokontrolą / bez): 1162 / 1383 MB/s, było
    443 / 475; `klauspost/compress` 6851. Pozostałe wiersze bez zmian w granicach szumu pomiaru. Archiwum
    szumu jest o 7,7 kB mniejsze (mniej nagłówków bloków). Prototyp z 2026-11-28 (poza repozytorium) pokazał
    też: tekst base64 z danych losowych 582 → 876 MB/s bez samokontroli; dane mieszane (na przemian 100 kB
    szumu i znaczników) o 1,4% mniejsze; najgorszy znaleziony przypadek (8 KiB szumu i 56 KiB powtarzanego
    tekstu base64, na przemian) o 2,7% większy, bo dłuższy blok ma jeden kod na więcej danych.
    **Bajty pisarza się zmieniły** dla danych z długimi odcinkami bez dopasowań: wzorce
    `internal/deflate/testdata/golden.tsv` (trzy wiersze) i `zipwriter/testdata/golden.tsv` (jeden) zastąpione
    drugi raz; te same na darwin/arm64 i przy `GOARCH=amd64`.
    Odrzucony wariant z próbką: po 4096 literałach bez dopasowania ocenić ściśliwość i resztę bloku skopiować.
    Szybszy na szumie (1530 MB/s bez samokontroli w prototypie), ale wolniejszy na base64 (461) i do 10%
    większy wynik na danych, które zaczynają się losowo, a dalej są ściśliwe: heurystyka, której trzeba by
    bronić w walidacji.
    Nie gonimy `klauspost/compress` dalej: reszta czasu to szukanie dopasowań co 33 pozycje, dokładny rachunek
    postaci bloku, kopiowanie i CRC-32, a z samokontrolą dochodzi dekodowanie i porównanie każdego bajta.
    Większy przeskok i szacowanie zamiast rachunku dałyby według oceny 2500–4000 MB/s bez samokontroli kosztem
    późniejszego znajdowania powtórzeń i kolejnej heurystyki. Kto wie, że dane są już skompresowane, wybiera
    metodę Stored.

## Sprawdzone i odrzucone

- Wpis do tablic co drugiej pozycji objętej dopasowaniem: 5% szybciej, archiwum o 3% większe.
- Trzeci kandydat w odległości ostatniego dopasowania: bez zysku na rozmiarze, 3–5% wolniej.
- Próg odroczenia 8: na danych generowanych szybciej i mniej, na prawdziwych plikach archiwum o 1–2% większe.
  Parametry dobieraliśmy na obu rodzajach danych właśnie dlatego, że generowane dają się łatwo przestroić.
- Większe tablice (2^16 i 2^18): 0,2% mniej, bez zysku czasu.
- Szybka ścieżka dekodera (kilka symboli naraz) nie weszła do tej zmiany: dekoder czyta wrogie dane, więc
  wymaga osobnej decyzji i osobnej kampanii fuzzingu. Weszła tego samego dnia osobną decyzją: ADR 0008.

## Skutki

- ZW-011 przyjęte i pokryte testami; nowy kod błędu `write-self-check`; K4 obejmuje 86 wymagań.
- Testy kompresora sprawdzono celowo wstrzykniętymi usterkami (przeliczanie tablic przy przesunięciu, granica
  okna, początek strumienia, zapas symboli w bloku, koniec strumienia z odroczonym dopasowaniem): każda jest
  wykrywana. Dwa testy doszły po tej próbie.
- Kampania fuzzingu biegnąca na commicie `1469779` obejmuje poprzedni kompresor. Jej wynik dla czytnika
  i dekodera pozostaje ważny, ale K5 dla wydania wymaga nowej kampanii na commicie z tą zmianą.
- Gdyby rozmiar stał się ważniejszy niż szybkość, droga z ADR 0005 pkt 7 pozostaje: nazwany poziom jako pole
  `Header`, z własnym wzorcem skrótów. Poprzedni algorytm (łańcuchy) jest w historii repozytorium.
