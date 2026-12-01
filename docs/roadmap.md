# Plan

Szacunki z 2026-11-26, w godzinach pracy z asystentem. Kryteria zakończenia całości: ADR 0001, kryteria K1–K9.

| Etap | Zakres | Szacunek | Wydanie | Stan |
|---|---|---|---|---|
| 0 | infrastruktura: `tools/fetch`, `tools/fuzz`, `tools/evidence` (przeniesione z rodziny), budowniczy archiwów testowych (`internal/testkit`: składa archiwum rekord po rekordzie, także niepoprawne), korpus zgodności z manifestem i skryptem odtworzenia, inwentarz formatu z APPNOTE (`requirements/format.md`), `TestRequirementsCovered`, `TestAPISnapshot`, CI | 4–6 h | — | wykonany 2026-11-26; korpus bez Javy, Worda i LibreOffice (uzupełnia właściciel); zestawów pobieranych nie wskazano |
| 1 | kontener: koniec katalogu, ZIP64, katalog centralny, nazwy, limity przed alokacją, lista wpisów, typ `Error` i `docs/errors.md`, `TestFormatInventory` (K1) dla katalogu | 5–8 h | — | wykonany 2026-11-26 (ADR 0002); do decyzji właściciela: domyślne `UnflaggedNames` |
| 2 | treść: nagłówki lokalne i ich zgodność z katalogiem, deskryptory danych, rozłączność i luki, Stored, dekompresja DEFLATE (pytanie 1), CRC-32, limity rozmiaru i stosunku, `Open` i `OpenRaw`; `TestInteropCorpus` (K2) | 8–12 h | **v0.1.0** | wykonany 2026-11-27 (ADR 0003): K1 218/218, K2 22/22 z treścią; v0.1.0 wydane 2026-11-27 (`4a0326b`, tag podpisany) |
| 3 | utwardzanie i porównanie: korpus wrogi (K6), `tools/compare` z czarnymi skrzynkami i `comparison.md` (K3), przypadki patologiczne, archiwum > 4 GB z wejścia syntetycznego, `tools/bench` i pomiary (K7), kampania fuzzingu 24 h na Synology (K5), `methodology.md` | 6–10 h | v0.2.0 | wykonany 2026-11-27 (ADR 0004): K3, K6, K7 zmierzone; K5 spełnione 2026-12-01 (kampania 25 h na `b031405`, Mac mini M5 Pro); **v0.2.0 wydane 2026-12-01** razem z etapem 4 |
| 4 | pisarz: kontener, Stored, kompresor DEFLATE o ustalonym algorytmie (pytanie 2), ZIP64, zapis powrotny czytnik ↔ pisarz, przyjęcie przez czarne skrzynki, te same bajty w dwóch wersjach Go (K8) | 10–15 h | v0.2.0 (razem z etapem 3) | wykonany 2026-11-27 (ADR 0005): `zipwriter`, własny kompresor (`internal/deflate`), ZIP64, zapis powrotny, czarne skrzynki, wzorce bajtów w dwóch wersjach Go; **v0.2.0 obejmuje etapy 3 i 4** (decyzja właściciela z 2026-11-27) i wychodzi po kampanii fuzzingu na commicie kandydata; numeru v0.3.0 nie będzie |
| 5 | odbiór: pomiar K1–K9, pakiet dowodów, próba u pierwszego konsumenta (`godocxgo` na swoim korpusie) | 3–5 h | v1.0.0 po K1–K9, z czytnikiem i pisarzem (decyzja właściciela z 2026-11-27) | — |
| | **razem** | **36–56 h** | | |

Rozmiar docelowy: 2,5–3,5 tys. linii kodu bez testów (kontener ok. 1,0 tys., dekompresja ok. 0,5 tys., pisarz
ok. 0,6 tys., kompresor ok. 0,8 tys.).

## Kolejność i bramki

- przed etapem 2 decyzja w pytaniu 1 (własna dekompresja; rekomendacja: tak);
- **po etapie 2 (v0.1.0)** `godocxgo` może zacząć swój etap 1 (potrzebuje też `goxmlgo` v0.2.0). Etap 3 biegnie
  równolegle z pracą konsumenta, a jego znaleziska wracają tu jako wymagania;
- etap 4 (pisarz) nie blokuje żadnego obecnego konsumenta: powstaje, gdy pojawi się piszący (zapis DOCX albo XLSX,
  paczki JPK). Można go odłożyć za etap 5 dla samego czytnika; wtedy v1.0.0 obejmuje czytnik, a pisarz wchodzi
  w 1.1.0 (decyzja właściciela przy etapie 3);
- repozytorium publiczne od v0.1.0; założenie i pierwsze wypchnięcie na prośbę właściciela.

## Pomysły na wydajność po v0.2.0

Zapisane 2026-11-29 na commicie `c8d05f7`; żaden nie jest decyzją. Każdy zmienia kod biblioteki, więc wymaga nowej
kampanii fuzzingu: warto zebrać je w jedno wydanie. Liczby „robocze” pochodzą z jednorazowego pomiaru poza
repozytorium (Apple M4, go1.26.6) i nie trafiają do README; przed wdrożeniem pomiar powtarza `tools/bench`.

Punkt wyjścia (`results/bench.tsv`, `b031405`): otwarcie archiwum o 100 000 wpisów 40,2 ms wobec 8,7 ms
w `archive/zip`. Profil roboczy: wykrywanie powtórzonych nazw i konfliktu plik/katalog (`checkDuplicates`,
sortowanie nazw) ok. 29 ms, odczyt katalogu centralnego ok. 9 ms, kontrola nazw ok. 3 ms, kontrola układu ok. 2 ms.
Odczyt katalogu jest więc już na poziomie `archive/zip`; różnicę robią kontrole, których tamten nie wykonuje,
głównie jedno sortowanie, które przy każdym porównaniu czyta długi wspólny początek nazw.

| # | Pomysł | Oczekiwany skutek | Standardy |
|---|---|---|---|
| 1 | `checkDuplicates`: sortowanie znak po znaku (trójdzielny quicksort po rangach bajtów, grupy równych kluczy porządkowane numerem wpisu) zamiast `sort.Slice` z porównaniem całych nazw | robocze: sortowanie 100 000 nazw 7,8 ms zamiast 19,8 ms, kolejność identyczna z dzisiejszą; otwarcie szacowane na ok. 20 ms | bez zmian: ten sam wynik i ten sam kod błędu, bez haszowania, pamięć bez zmian. Do sprawdzenia: głębokość rekurencji i czas przy wrogich nazwach (`TestLinearTime`) |
| 2 | szybka ścieżka, gdy nazwy są już w kolejności kontroli (typowe dla spakowanego drzewa katalogów): jedno przejście liniowe i brak sortowania | niezmierzone; szacunek otwarcia ok. 12–13 ms dla takich archiwów. Archiwum z `tools/bench` nie jest posortowane, więc jego wynik się nie zmieni | bez zmian |
| 3 | tablica skrótów zamiast sortowania | robocze: wstawienie 100 000 nazw 1,3 ms; otwarcie szacowane na 14–16 ms | **obniża**: wyszukiwanie katalogów nadrzędnych przy nazwach z tysiącami ukośników przestaje być liniowe (K6), chyba że dojdzie limit głębokości ścieżki. Nierekomendowane |
| 4 | opcja pomijająca kontrolę powtórzeń | zrównanie z `archive/zip` (dolna granica bez niej to ok. 12 ms: tyle kosztują pozostałe kontrole) | **obniża**: nazwane poluzowanie reguły „jedna interpretacja”. Nierekomendowane |
| 5 | pisarz: niższy koszt stały na mały wpis (dziś 128 MB/s z samokontrolą, 174 bez, `klauspost/compress` 299) | niezmierzone; najpierw profil | bez zmian, o ile bajty wyniku zostają; inaczej decyzja i `-update-golden` |
| 6 | pisarz: równoległa kompresja wpisów jako opcja. Wpisy są kompresowane niezależnie, więc bajty archiwum nie zależą od liczby wątków | niezmierzone; jedyna droga do przepustowości powyżej kandydatów jednowątkowych | bez zmian w bajtach i bezpieczeństwie; rośnie pamięć (bufor na każdy wpis w toku), do zmierzenia i opisania wzorem |
| 7 | kompresor: wcześniejsza rezygnacja z szukania powtórzeń w treści niekompresowalnej (dziś 1163 MB/s, `klauspost/compress` 7010) | niezmierzone | bezpieczeństwo bez zmian; kosztem jest współczynnik na danych mieszanych (powtórzenie po długim szumie znajdowane jeszcze później) i nowe wzorce bajtów |

Rozważone i odrzucone 2026-11-29: **przepisanie biblioteki od nowa**. Biblioteka ma 4 202 linie (153 kB) bez
testów; `archive/zip` z `compress/flate` 5 463 linie (155 kB). Miejsca, w których przegrywamy, są punktowe
(jedno sortowanie, koszt na wpis, samokontrola, szukanie w szumie), nie architektoniczne: nowa wersja przy tych
samych zasadach doszłaby do tych samych miejsc, a kosztowałaby kontrakt bajtów, powiązanie wymagań z testami
i historię fuzzingu. Przewagę dałoby dopiero odejście od zasad: asembler, samokontrola domyślnie wyłączona
(25–35% przy zapisie), rezygnacja z dokładnego wyboru bloku.

Rekomendowana kolejność: 1, 2, 5, potem 6 jako opcja.

## Wydania

Tagi podpisane (`git tag -s vX.Y.Z -m vX.Y.Z`, sprawdzenie `git tag -v` przed wypchnięciem), `docs/CHANGELOG.md` od
v0.1.0 z informacją, że wszystkie tagi są podpisane. Wersje 0.x: API może rosnąć, zmiany niezgodne tylko z wpisem
w ADR i w `docs/CHANGELOG.md`.
