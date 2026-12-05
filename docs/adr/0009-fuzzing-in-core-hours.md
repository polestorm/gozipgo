# 0009 Fuzzing liczony w godzinach rdzenia

Status: przyjęta · 2026-12-04 (decyzja właściciela; rozstrzyga pytanie otwarte 13)

## Kontekst

K5 (ADR 0001) wymagało fuzzingu ≥ 24 h łącznie na kandydacie, a `tools/evidence` liczyło sumę czasów zegarowych
wszystkich fuzzerów. Reguła globalna rodziny z 2026-12-01 liczy czas w godzinach rdzenia, osobno dla każdego
fuzzera: na stacjach (Mac mini M5 Pro i M6) zaplanowany czas fuzzera wolno podzielić między rdzenie, bo każdy
proces ma rdzeń dla siebie i żaden nie spowalnia drugiego, więc praca odpowiada tej samej dobie na jednym rdzeniu.
Rdzeń stacji jest przy tym wielokrotnie szybszy niż rdzeń Synology.

Kampania, na której wydano v0.2.0 (`b031405`, M5 Pro, cztery fuzzery po 6 h 15 min i 3 procesy), to 25 h
zegarowo łącznie, ale 18,75 h rdzenia na fuzzer: według dawnej miary K5 było spełnione, według nowej nie.

## Decyzja

1. **K5: każdy fuzzer ≥ 24 h rdzenia** na kodzie kandydata, bez paniki i bez naruszenia niezmienników. Godzina
   rdzenia to godzina pracy jednego procesu fuzzera na rdzeniu, którego nie dzieli z innym: 24 h to 24 h przy
   jednym procesie, 12 h przy dwóch, 8 h przy trzech, 6 h przy czterech.
2. **Liczą się rdzenie, nie procesy**: procesów fuzzera jest najwyżej tyle, ile rdzeni dostaje, a suma procesów
   kampanii nie przekracza 12 na M5 Pro i 6 na M6. Nadmiarowe procesy nie dodają godzin.
3. **Synology liczy się zegarowo**, bez mnożenia przez procesy (cztery wolne, wspólne rdzenie). Przebieg bez
   podanej liczby procesów (dawne wiersze, przebiegi lokalne) też liczy się zegarowo: miara może zaniżać, nie
   zawyżać.
4. `tools/evidence` czyta liczbę procesów z kolumny hosta tabeli „Przebiegi” („procesy: 3” albo „3 procesy”),
   sumuje godziny rdzenia osobno dla każdego fuzzera znalezionego w module i uznaje K5 dopiero, gdy każdy ma
   24 h. Przebieg zakończony błędem na kodzie kandydata dalej zeruje licznik.
5. `tools/fuzz -station` bez flag pisze kampanię 24 h rdzenia na fuzzer przy 3 procesach (8 h zegarowo, 12
   procesów na M5 Pro); `-duration` podaje godziny rdzenia na fuzzer, `-parallel` liczbę procesów (na M6
   `-parallel 1`, czyli 24 h zegarowo, w sumie 4 procesy).

## Konsekwencje

- Wydanie v0.2.0 zostaje, jak jest (tagów nie przesuwamy): powstało według dawnej miary, a jego kampania jest
  w `test-log.md` opisana w obu miarach.
- Kod biblioteki na `main` jest ten sam co na `b031405`, więc kampania z 2026-11-30 dalej się liczy: każdemu
  fuzzerowi brakuje 5,25 h rdzenia (1 h 45 min przy 3 procesach na M5 Pro) do K5 według nowej miary.
- Następna zmiana biblioteki potrzebuje kampanii 8 h na M5 Pro zamiast 6 h 15 min.
- Co jakiś czas wolna stacja dostaje kampanię pełną zegarowo (reguła globalna); `test-log.md` odróżnia ją od
  kampanii liczonej w godzinach rdzenia.
