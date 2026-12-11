# Dziennik fuzzingu

Kryterium K5 (ADR 0001): fuzzery bez paniki i bez naruszenia niezmienników przez co najmniej 24 h łącznie na
kandydacie do wydania. Kampanię prowadzi `tools/fuzz` (przeniesione z rodziny w etapie 0); każdy przebieg dopisuje
tu jeden wiersz.

## Gdzie wolno uruchamiać

1. **Mac mini „M5 Pro”** (Apple M5 Pro, 15 rdzeni, 24 GB, darwin/arm64, z Go; od 2026-11-30) i **Mac mini „M6”**
   (Apple M6, 12 rdzeni, 16 GB, darwin/arm64, z Go; od 2026-12-01): stacje do kampanii. Przed zleceniem `fuzzboard`
   (skrypt na Macu właściciela) pokazuje, co biegnie na każdej stacji; zlecamy tam, gdzie kampania skończy się
   wcześniej, a wolna stacja ma pierwszeństwo przed kolejką na szybszej. Stacja dostaje źródła commita przez
   `git archive` do `~/fuzz/gozipgo/<commit>/src`, buduje binarki na miejscu i uruchamia wszystkie fuzzery
   jednocześnie, każdy przez ten sam czas (`run.sh` z `tools/fuzz -station`). Zlecenie przez kolejkę stacji
   `~/fuzz/queue.sh`: jedna kampania naraz dla wszystkich projektów, suma procesów kampanii najwyżej 12 na M5 Pro
   (domyślnie 4 fuzzery po 3, 8 h) i 6 na M6 (`-parallel 1`: 4 fuzzery po 1).
2. **Synology „StormSyn”** (DS224+, x86_64, 4 rdzenie Celeron J4125): gdy obie stacje są niedostępne albo przebieg
   ma biec na linux/amd64; nie służy do skracania kolejek. Na serwerze nie ma Go: paczkę z binarkami buduje
   `tools/fuzz -pack`, trafia ona do `~/fuzz/gozipgo/<commit>/` i jest zlecana przez `~/fuzz/queue.sh`
   (`-test.parallel` najwyżej 4); fuzzery biegną kolejno.
3. **Mac właściciela tylko w nocy (00:00–07:00) i na zasilaniu sieciowym**, z `-fuzztime` dobranym tak, żeby skończyć
   przed 07:00.
4. W pozostałych przypadkach kampania czeka w kolejce.

Lokalnie zawsze wolno: `go test` z wejściami regresji (bez `-fuzz`) oraz krótki przebieg sprawdzający poprawkę
(≤ 2 min, `-parallel 2`).

## Instrumentacja pokrycia

Binarka do fuzzingu musi być zbudowana z flagą `-fuzz` (`go test -c -fuzz=Fuzz`): samo `go test -c` daje binarkę
bez instrumentacji pokrycia i fuzzer mutuje wtedy wejścia startowe na ślepo. **Paczki `tools/fuzz -pack` do
2026-11-30 były budowane bez tej flagi, więc wszystkie kampanie na Synology do tego dnia biegły bez prowadzenia
pokryciem.** W tabeli „Przebiegi” mają wynik „bez instrumentacji pokrycia: ok” i nie liczą się do K5. Przebiegi
lokalne (`go test -fuzz`) i kampanie na stacji miały instrumentację; wszystkie cztery znaleziska z tabeli niżej
pochodzą z przebiegów lokalnych. Wydania v0.1.0 i v0.1.1 nie powoływały się na K5.

Od 2026-12-01 `tools/fuzz` buduje paczki z `-fuzz=Fuzz`, a oba skrypty `run.sh` zapisują przebieg, którego dziennik
zawiera ostrzeżenie `not built with coverage instrumentation`, jako nieudany. Dziennik instrumentowanego przebiegu
zaczyna się od `gathering baseline coverage`.

## Jak liczymy czas

K5 liczy **godziny rdzenia osobno dla każdego fuzzera** (ADR 0009, decyzja właściciela z 2026-12-04, zgodna
z regułą globalną): każdy fuzzer potrzebuje 24 h rdzenia na kodzie kandydata. Na stacjach każdy proces ma rdzeń dla
siebie i żaden nie spowalnia drugiego, więc czas fuzzera wolno podzielić między rdzenie: 24 h przy jednym procesie,
12 h przy dwóch, 8 h przy trzech. Domyślna kampania `tools/fuzz -station` to cztery fuzzery po 8 h i 3 procesy
(12 procesów na M5 Pro); na M6 `-parallel 1`, czyli 24 h zegarowo. Na Synology liczymy tylko zegarowo, tak samo
wiersze bez podanej liczby procesów. `tools/evidence` bierze liczbę procesów z kolumny hosta.

Do 2026-12-03 K5 liczyło sumę czasów zegarowych wszystkich fuzzerów (24 h łącznie). Kampania na `b031405`, na
której wydano v0.2.0, spełniała tamtą miarę (25 h); w nowej ma 18,75 h rdzenia na fuzzer (6 h 15 min × 3) i 75 h
łącznie. Dziennik testów wydań [`test-log.md`](test-log.md) podaje obie miary.

Każdy wiersz tabeli „Przebiegi” podaje host, sprzęt, liczbę procesów i liczbę wykonań, bo godzina na szybszej
maszynie to więcej pracy: ta sama kampania dała 3,69 mld wykonań na stacji i 2,09 mld na Synology (tam bez
instrumentacji, która spowalnia pojedyncze wykonanie). Dziennik stacji ma kolumnę z liczbą procesów, a `-import`
dopisuje ją do kolumny hosta („procesy: 3”).

## Korpus między kampaniami

Decyzja właściciela z 2026-12-01: korpus, który fuzzery budują w czasie kampanii (wejścia otwierające nowe ścieżki
w kodzie, nie znaleziska), **zostaje na stacji i jest punktem startu następnej kampanii**, zamiast być kasowany po
każdej. Leży w `~/fuzz/cache/gozipgo/<Fuzzer>` (`-test.fuzzcachedir`), poza katalogiem kampanii, który po imporcie
dziennika jest usuwany. Każda stacja ma własny korpus: kampania na M6 nie zaczyna od korpusu z M5 Pro, dlatego
tabela niżej podaje host. To odstępstwo od reguły globalnej, która każe czyścić korpus po kampanii.

- Za: kampania zaczyna od osiągniętego pokrycia, więc ta sama doba sprawdza głębiej; po zmianie kodu Go przelicza
  pokrycie każdego wejścia na nowej binarce, więc korpus zostaje ważny.
- Przeciw: kampania nie jest samodzielna (zależy od korpusu spoza repozytorium) i korpus rośnie bez przycinania,
  bo Go nie scala korpusu do minimalnego zbioru.
- Dlatego: K5 dalej wymaga 24 h niezależnie od korpusu, a każda kampania ma tu wiersz z rozmiarem korpusu na starcie
  i na końcu (`run.sh` stacji zapisuje oba w `run.log`). Korpus z ziaren publicznych nie zawiera danych prywatnych
  i nie trafia do repozytorium; do repozytorium trafiają tylko wejścia łamiące niezmiennik (`testdata/fuzz`).

| Kampania | Host | Korpus na starcie (wejścia) | Korpus na końcu (wejścia) |
|---|---|---|---|
| `b031405`, 2026-11-30 | Mac mini M5 Pro | same ziarna z repozytorium | `FuzzDeflate` 539, `FuzzInflate` 393, `FuzzReader` 913, `FuzzRoundTrip` 1009 (120 MB) |
| `350de44`, 2026-12-05 | Mac mini M5 Pro | `FuzzDeflate` 539, `FuzzInflate` 393, `FuzzReader` 913, `FuzzRoundTrip` 1009 | `FuzzDeflate` 543, `FuzzInflate` 399, `FuzzReader` 927, `FuzzRoundTrip` 1039 |
| `350de44`, 2026-12-11 | Mac mini M5 Pro | same ziarna z repozytorium (zadanie z `fuzzboard/mkjob.sh` ma własny katalog korpusu; nie zaczęło od korpusu stacji) | kampania: `FuzzDeflate` 552, `FuzzInflate` 400, `FuzzReader` 917, `FuzzRoundTrip` 1053 nowych wejść; po dołączeniu ich do korpusu stacji: `FuzzDeflate` 1091, `FuzzInflate` 772, `FuzzReader` 1820, `FuzzRoundTrip` 2092 (242 MB) |

## Narzędzie

```sh
go -C tools/fuzz run . -root ../.. -list                       # fuzzery znalezione w module
# stacja z Go (wybór domyślny): źródła commita i skrypt, potem kolejka; najpierw fuzzboard
go -C tools/fuzz run . -root ../.. -station ../../out/station  # out/station/run.sh dla M5 Pro (24 h rdzenia na fuzzer: 8 h × 3); czyste drzewo
go -C tools/fuzz run . -root ../.. -station ../../out/station -parallel 1   # to samo dla M6 (24 h × 1, 4 procesy)
go -C tools/fuzz run . -root ../.. -station ../../out/station -duration 5h15m   # dopełnienie: 5,25 h rdzenia na fuzzer (1 h 45 min × 3)
git archive <commit> | ssh <stacja> 'mkdir -p ~/fuzz/gozipgo/<commit>/src && tar xf - -C ~/fuzz/gozipgo/<commit>/src'
scp out/station/run.sh <stacja>:fuzz/gozipgo/<commit>/run.sh
ssh <stacja> 'nohup ~/fuzz/queue.sh ~/fuzz/gozipgo/<commit> >/dev/null 2>&1 &'
go -C tools/fuzz run . -root ../.. -import journal.tsv -host "<host i sprzęt>"   # procesy dopisze z dziennika
# serwer bez Go
go -C tools/fuzz run . -root ../.. -pack ../../out/fuzzpack    # binarki linux/amd64, run.sh, out/fuzzpack.tar.gz
tar czf - -C out/fuzzpack . | ssh <serwer> 'mkdir -p ~/fuzz/gozipgo/<commit> && tar xzf - -C ~/fuzz/gozipgo/<commit>'
ssh <serwer> 'nohup setsid ~/fuzz/queue.sh ~/fuzz/gozipgo/<commit> >/dev/null 2>&1 &'
go -C tools/fuzz run . -root ../.. -import journal.tsv         # wiersze z serwera do tabeli „Przebiegi”
go -C tools/fuzz run . -root ../.. -import journal.tsv -blind  # przebiegi dawną paczką bez instrumentacji
go -C tools/fuzz run . -root ../.. -only Reader -duration 2m -parallel 2   # tylko krótkie sprawdzenie lokalne
```

Stacja dostaje przez `git archive` tylko to, co jest w repozytorium: wejściami startowymi są tam wejścia regresji,
korpus zgodności i korpus wrogi, bez zestawów pobieranych przez `tools/fetch` (paczka `-pack` je zawiera, jeśli
są w kopii roboczej).

Do K5 liczą się wiersze tabeli „Przebiegi” z wynikiem „ok”, z czystego drzewa, na commicie kandydata albo na
commicie o tym samym kodzie biblioteki; wiersz z awarią na kodzie kandydata zeruje licznik (`tools/evidence`).
Awaria samego fuzzera (proces roboczy Go ginie bez śladu w bibliotece, a zapisane wejście przechodzi) nie zeruje
licznika, ale tylko z decyzją właściciela zapisaną w wierszu: pierwszy taki przypadek to próbny przebieg na pgx1
z 2026-12-04. Od 2026-12-05 zadania z `fuzzboard/mkjob.sh` dopisują do dziennika fuzzera stderr procesów
roboczych, więc następna taka awaria przyjdzie ze stosem.

Uwaga z etapu 1: przy krótkim przebiegu `go test -fuzz` z domyślnym `-fuzzminimizetime` (60 s) oba wątki potrafią
stanąć na minimalizacji nowego wejścia i licznik wykonań pokazuje 0/s; to nie zawieszenie czytnika. Krótkie
sprawdzenie lokalne uruchamiamy z `-fuzzminimizetime 1s`.

## Fuzzery i niezmienniki

| Fuzzer | Pakiet | Niezmiennik | Od etapu |
|---|---|---|---|
| `FuzzReader` | `zipreader` | bez paniki; błąd to `*Error` ze znanym kodem i przesunięciem w pliku; archiwum przyjęte ma poprawne i niekolidujące nazwy, a dane każdego wpisu leżą w pliku; każdy `Open` daje dokładnie zadeklarowaną liczbę bajtów z zadeklarowanym CRC-32 albo błąd ze znanym kodem, nigdy więcej bajtów, niż zadeklarowano; archiwum przyjęte w trybie ścisłym `archive/zip` przyjmuje z tą samą listą nazw i tymi samymi bajtami treści; wynik nie zależy od podziału odczytów. Limity treści 1 MiB na wpis i 4 MiB łącznie trzymają czas wykonania | 1 (katalog), 2 (treść i wyrocznia); porównanie z `archive/zip` jest pomijane dla archiwów z wartością graniczną tylko w rozmiarze katalogu, które `archive/zip` odrzuca (`differences.md`) |
| `FuzzInflate` | `internal/inflate` | bez paniki; błąd to `*inflate.Error`; strumień przyjęty przez nas przyjmuje też `compress/flate` z tymi samymi bajtami; bajty wydane przed naszym błędem są początkiem tego, co daje `compress/flate` | 2; szybka ścieżka dekodera daje to samo co zwykła: bajty, rodzaj i miejsce błędu, liczbę zużytych bajtów (INF-010) |
| `FuzzRoundTrip` | `zipwriter` | z dowolnych danych powstają nazwy i treść wpisów (`Add` i `Create`, Stored i Deflate, z `Header.Zip64` i bez): błąd pisarza to `*Error`; to, co zapisał, czytnik w trybie ścisłym i `archive/zip` oddają z tymi samymi nazwami i treścią; te same wywołania z treścią podzieloną inaczej dają te same bajty | 4 |
| `FuzzDeflate` | `internal/deflate` | dowolne dane, powielone ponad długość okna i bloku: własna dekompresja i `compress/flate` oddają dane wejściowe i zużywają strumień co do bajta; wynik nie zależy od podziału na zapisy | 4 |

Wejścia startowe: korpus zgodności, korpus wrogi i archiwa z budowniczego testów (fuzzer strukturalny: mutuje
pola rekordów, nie tylko bajty).

## Znaleziska

| Data | Fuzzer | Wejście | Co pokazało | Poprawka |
|---|---|---|---|---|
| 2026-11-27 | `FuzzReader` (lokalnie, po 7 min 39 s) | `zipreader/testdata/fuzz/FuzzReader/5f059cbfad239190` | archiwum przyjęte ściśle, którego `archive/zip` nie przyjmuje: komentarz zawierał sygnaturę końca katalogu, a rekord od niej zaczęty nie kończył się równo z plikiem, więc nie był dla nas kandydatem. Zbudowany z tego przykład (drugie archiwum i jeden bajt w komentarzu) czytają inaczej niż my `archive/zip`, Python, UnZip i bsdtar. Luka była w v0.1.0 | sygnatura końca katalogu po pierwszym bajcie wybranego rekordu daje `zip-multiple-directory-ends` (DIR-002, ADR 0002 pkt 3); archiwum `two-ends-comment-trailing` w korpusie wrogim; wejście zostaje jako test regresji |
| 2026-11-27 | `FuzzRoundTrip` (lokalnie, commit `4d3f00d`, po 2 min 9 s) | `zipwriter/testdata/fuzz/FuzzRoundTrip/12b6983d68be303f` | pisarz zapisał nazwę dłuższą niż 4096 bajtów, a czytnik z domyślnymi limitami odrzucił archiwum (`limit-name-length`): ZW-007 nie mówiło o limitach czytnika. Ten sam wynik na `b721723`, więc nie jest to skutek nowego kompresora | decyzja, nie zmiana kodu biblioteki: limity czytnika nie są limitami pisarza (ADR 0007 pkt 8); ZW-007 doprecyzowane, fuzzer czyta z limitem nazwy 65 535; wejście zostaje jako test regresji |
| 2026-11-27 | `FuzzInflate` (lokalnie, commit `ca1e2e7`, po 1 s) i `FuzzReader` (po 2 min 48 s) | `internal/inflate/testdata/fuzz/FuzzInflate/5659337be4bbe9db`, `zipreader/testdata/fuzz/FuzzReader/224d596dacd440d2` | panika dekodera (indeks poza oknem) w pierwszej, niewydanej wersji szybkiej ścieżki: odwołanie kończące się dokładnie na końcu okna, po nim znak | po powrocie szybkiej ścieżki pełne okno kończy krok (ADR 0008); przypadek w `TestFastPathWindow`; oba wejścia zostają jako testy regresji |
| 2026-11-27 | `FuzzReader` (lokalnie, commit `5b14b33`, po 5 min 52 s) | `zipreader/testdata/fuzz/FuzzReader/2e3fea7f197fedb0` | archiwum przyjęte ściśle, które `archive/zip` odrzuca: wartość graniczna tylko w rozmiarze katalogu, prawdziwy rozmiar w rekordzie ZIP64. Ten sam wynik na `8b5336e`; Python, UnZip, 7-Zip i bsdtar czytają je tak jak my | bez zmiany biblioteki (DIR-005 obowiązuje): osobliwość `archive/zip` opisana w `differences.md`, fuzzer pomija dla takich archiwów porównanie z nim; wejście zostaje jako test regresji |

## Przebiegi

Ta tabela musi być ostatnia w pliku: `tools/fuzz` dopisuje wiersze na jego końcu, więc kolejność wierszy to
kolejność dopisywania, nie dat. Kampania na `1469779` (Synology, od 2026-11-27 13:30) została zatrzymana po
pierwszym fuzzerze na prośbę właściciela, bo zastąpił ją nowszy commit; kampanie na `8b5336e`, `1b386da` i `091ffd8`
wycofano z kolejki przed startem z tego samego powodu.

| Data | Commit | Host i sprzęt | Fuzzer | Czas zegarowy | Wykonania | Wynik |
|---|---|---|---|---|---|---|
| — | `4a0326b` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie) | `FuzzInflate`, `FuzzReader` | zlecone 25 h | — | nie odbyła się: zlecona 2026-11-27, czekała w kolejce, a serwer stracił zasilanie tego samego dnia. Zastąpi ją kampania czterech fuzzerów na commicie kandydata do v0.2.0 |
| 2026-11-27 10:02 | `65eabd7` (zmiany) | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzDeflate` (./internal/deflate) | 10m2s | 515549 | ok |
| 2026-11-27 10:12 | `65eabd7` (zmiany) | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzInflate` (./internal/inflate) | 10m5s | 16320196 | ok |
| 2026-11-27 10:22 | `65eabd7` (zmiany) | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzReader` (./zipreader) | 7m39s | 1572191 | **błąd**: input testdata/fuzz/FuzzReader/5f059cbfad239190 |
| 2026-11-27 10:30 | `65eabd7` (zmiany) | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzRoundTrip` (./zipwriter) | 10m2s | 1139622 | ok |
| 2026-11-27 11:02 | `28784c9` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzReader` (./zipreader) | 10m2s | 3660908 | ok |
| 2026-11-27 11:42 | `ceceeb6` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzDeflate` (./internal/deflate) | 2m32s | 41976 | ok |
| 2026-11-27 11:45 | `ceceeb6` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzInflate` (./internal/inflate) | 2m32s | 5950435 | ok |
| 2026-11-27 11:47 | `ceceeb6` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzReader` (./zipreader) | 2m32s | 1522698 | ok |
| 2026-11-27 11:50 | `ceceeb6` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzRoundTrip` (./zipwriter) | 2m32s | 160123 | ok |
| 2026-11-27 12:54 | `1469779` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzDeflate` (./internal/deflate) | 2m32s | 316434 | ok |
| 2026-11-27 12:56 | `1469779` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzInflate` (./internal/inflate) | 2m32s | 5018023 | ok |
| 2026-11-27 12:59 | `1469779` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzReader` (./zipreader) | 2m33s | 1545926 | ok |
| 2026-11-27 13:01 | `1469779` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzRoundTrip` (./zipwriter) | 2m32s | 173084 | ok |
| 2026-11-29 11:13 | `091ffd8` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzDeflate` (./internal/deflate) | 4m2s | 549404 | ok |
| 2026-11-29 11:17 | `091ffd8` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzInflate` (./internal/inflate) | 4m1s | 15622413 | ok |
| 2026-11-29 11:21 | `091ffd8` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzReader` (./zipreader) | 4m3s | 8114253 | ok |
| 2026-11-29 11:25 | `091ffd8` | lokalnie (darwin/arm64, 10 rdzeni) | `FuzzRoundTrip` (./zipwriter) | 4m2s | 3039262 | ok |
| 2026-11-27 13:30 | `1469779` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzDeflate` (./internal/deflate) | 6h15m0s | 100122975 | bez instrumentacji pokrycia: ok |
| 2026-11-28 11:33 | `3bb5a06` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzDeflate` (./internal/deflate) | 6h15m1s | 72264764 | bez instrumentacji pokrycia: ok |
| 2026-11-28 17:48 | `3bb5a06` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzInflate` (./internal/inflate) | 6h15m0s | 262021406 | bez instrumentacji pokrycia: ok |
| 2026-11-29 00:03 | `3bb5a06` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzReader` (./zipreader) | 0s | 0 | nieuruchomiony: paczka nie zawierała `zipreader/errors.go`, który fuzzer czyta z dysku (wada paczki, nie biblioteki; `tools/fuzz` pakuje go od `091ffd8`) |
| 2026-11-29 00:03 | `3bb5a06` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzRoundTrip` (./zipwriter) | 6h15m0s | 385216025 | bez instrumentacji pokrycia: ok |
| 2026-11-30 06:18 | `b031405` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzDeflate` (./internal/deflate) | 6h15m1s | 52242994 | bez instrumentacji pokrycia: ok |
| 2026-11-30 12:33 | `b031405` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzInflate` (./internal/inflate) | 6h15m0s | 268343092 | bez instrumentacji pokrycia: ok |
| 2026-11-30 18:48 | `b031405` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzReader` (./zipreader) | 6h15m1s | 1384634472 | bez instrumentacji pokrycia: ok |
| 2026-12-01 01:03 | `b031405` | Synology StormSyn (DS224+, Celeron J4125, 4 rdzenie), 3 procesy | `FuzzRoundTrip` (./zipwriter) | 6h15m0s | 386030028 | bez instrumentacji pokrycia: ok |
| 2026-11-30 22:02 | `b031405` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzRoundTrip` (./zipwriter) | 6h15m0s | 681823568 | ok |
| 2026-11-30 22:02 | `b031405` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzReader` (./zipreader) | 6h15m0s | 1550006440 | ok |
| 2026-11-30 22:02 | `b031405` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzInflate` (./internal/inflate) | 6h15m0s | 1397909954 | ok |
| 2026-11-30 22:02 | `b031405` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzDeflate` (./internal/deflate) | 6h15m0s | 62476509 | ok |
| 2026-12-04 15:43 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzDeflate` (./internal/deflate) | 52s | 22589 | próbny przebieg stacji, nie liczy się do K5: wstrzymany (pauza modelu) |
| 2026-12-04 15:43 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzRoundTrip` (./zipwriter) | 52s | 455249 | próbny przebieg stacji, nie liczy się do K5: wstrzymany (pauza modelu) |
| 2026-12-04 15:43 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzInflate` (./internal/inflate) | 52s | 528953 | próbny przebieg stacji, nie liczy się do K5: wstrzymany (pauza modelu) |
| 2026-12-04 15:43 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzReader` (./zipreader) | 52s | 1613199 | próbny przebieg stacji, nie liczy się do K5: wstrzymany (pauza modelu) |
| 2026-12-04 15:44 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzRoundTrip` (./zipwriter) | 23s | 293525 | próbny przebieg stacji, nie liczy się do K5; awaria fuzzera, nie biblioteki (decyzja właściciela z 2026-12-05): proces roboczy zginął w minimalizacji („fuzzing process hung or terminated unexpectedly while minimizing: EOF”), bez stosu, bo Go wyrzuca stderr procesów roboczych; zapisane wejście `cc6de2583351f60a` (ostatni kandydat minimalizacji) przechodzi na pgx1 i lokalnie, także 200 razy z `-race`; brak braku pamięci w dzienniku jądra; przebieg diagnostyczny niżej bez błędu; prawdopodobnie golang/go#52569 |
| 2026-12-04 15:44 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzInflate` (./internal/inflate) | 14m8s | 35707732 | próbny przebieg stacji, nie liczy się do K5: ok |
| 2026-12-04 15:44 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzDeflate` (./internal/deflate) | 14m9s | 891995 | próbny przebieg stacji, nie liczy się do K5: ok |
| 2026-12-04 15:44 | `4d5853a` | pgx1 (linux/arm64, GB10), 4 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzReader` (./zipreader) | 14m9s | 9200545 | próbny przebieg stacji, nie liczy się do K5: ok |
| 2026-12-04 17:00 | `4d5853a` | pgx1 (linux/arm64, GB10), 8 procesów | `FuzzRoundTrip` (./zipwriter) | 11m5s | 15255781 | przebieg diagnostyczny po awarii wyżej, nie liczy się do K5 (binarka w opakowaniu zapisującym stderr procesów roboczych): bez błędu, 576 nowych wejść, 335 procesów roboczych z pustym stderr, najwyżej 132 MB na proces; wstrzymany pauzą modelu |
| 2026-12-05 21:52 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzInflate` (./internal/inflate) | 1h45m1s | 385638496 | ok |
| 2026-12-05 21:52 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzReader` (./zipreader) | 1h45m1s | 471979260 | ok |
| 2026-12-05 21:52 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzRoundTrip` (./zipwriter) | 1h45m1s | 164559106 | ok |
| 2026-12-05 21:52 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzDeflate` (./internal/deflate) | 1h45m1s | 16609736 | ok |
| 2026-12-11 09:35 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzDeflate` (./internal/deflate) | 8h0m0s | 82720453 | ok |
| 2026-12-11 09:35 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzInflate` (./internal/inflate) | 8h0m0s | 1818172815 | ok |
| 2026-12-11 09:35 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzReader` (./zipreader) | 8h0m0s | 2096848764 | ok |
| 2026-12-11 09:35 | `350de44` | Mac mini M5 Pro (darwin/arm64, 15 rdzeni), 3 procesy na fuzzer, cztery fuzzery jednocześnie | `FuzzRoundTrip` (./zipwriter) | 8h0m1s | 683600768 | ok |
