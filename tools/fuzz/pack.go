package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Paczka dla serwera bez narzędzi Go (np. Synology NAS), docs/fuzzing.md:
//
//	fuzzpack/
//	  run.sh                       skrypt sh (BusyBox): kolejno każdy fuzzer, dziennik journal.tsv
//	  bin/<goos>-<goarch>/<pkg>.test binarki testów z `go test -c -fuzz=Fuzz` (CGO_ENABLED=0, z instrumentacją pokrycia)
//	  tree/<pakiet>/testdata/fuzz/   wejścia regresji fuzzerów, w układzie repozytorium
//	  tree/testdata/...              dane testowe, które fuzzery czytają jako wejścia startowe
//	fuzzpack.tar.gz                to samo w jednym archiwum
//
// Na serwerze paczka trafia do ~/fuzz/gozipgo/<commit>/ i jest zlecana przez wspólną kolejkę ~/fuzz/queue.sh.
//
// Binarka testu uruchamiana jest w katalogu tree/<pakiet>, więc ścieżki względne z testów (testdata/fuzz,
// ../testdata/..., ../../testdata/...) działają tak samo jak w repozytorium.

// dataDirs to dane czytane przez fuzzery jako wejścia startowe (docs/fuzzing.md): korpus zgodności, manifest
// korpusu wrogiego i zestawy pobrane przez tools/fetch. Czego nie ma w kopii roboczej, tego paczka nie zawiera.
var dataDirs = []string{"testdata/interop", "testdata/hostile.json", "testdata/fetched"}

// sourceFiles to pliki źródłowe, które fuzzery czytają z dysku: FuzzReader bierze z errors.go zbiór znanych kodów
// błędów. Bez nich fuzzer kończy pracę w zerowej sekundzie, więc trafiają do paczki zawsze.
var sourceFiles = []string{"zipreader/errors.go"}

// binName to nazwa binarki testów pakietu w paczce: ścieżka pakietu z myślnikami, żeby dwa pakiety o tej samej
// ostatniej składowej (np. internal/inflate i inflate) nie nadpisały się nawzajem.
func binName(pkg string) string {
	p := path.Clean(strings.TrimPrefix(pkg, "./"))
	if p == "." {
		return "root"
	}
	return strings.ReplaceAll(p, "/", "-")
}

// dirtySuffix oznacza w paczce commit, na którym były niezatwierdzone zmiany.
const dirtySuffix = "-dirty"

func pack(root, dir string, fuzzers []fuzzer, targets []string, withData bool) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	commit, modified := gitState(root)
	if modified {
		// Dopisek trafia przez run.sh do journal.tsv, a -import zamienia go na „(zmiany)” w dzienniku.
		commit += dirtySuffix
		fmt.Println("warning: uncommitted changes; runs from this package will not count towards K5")
	}
	pkgs := map[string]bool{}
	var order []string
	for _, f := range fuzzers {
		if !pkgs[f.pkg] {
			pkgs[f.pkg] = true
			order = append(order, f.pkg)
		}
	}
	for _, t := range targets {
		goos, goarch, ok := strings.Cut(strings.TrimSpace(t), "/")
		if !ok {
			return fmt.Errorf("target %q: want GOOS/GOARCH", t)
		}
		bin := filepath.Join(dir, "bin", goos+"-"+goarch)
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return err
		}
		for _, p := range order {
			out, err := filepath.Abs(filepath.Join(bin, binName(p)+".test"))
			if err != nil {
				return err
			}
			// -fuzz przy budowaniu włącza instrumentację pokrycia; bez niej fuzzer mutuje wejścia na ślepo.
			cmd := exec.Command("go", "test", "-c", "-fuzz=Fuzz", "-o", out, p)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
			if b, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("go test -c %s for %s: %v\n%s", p, t, err, b)
			}
			fmt.Printf("built %s/%s.test\n", goos+"-"+goarch, binName(p))
		}
	}
	tree := filepath.Join(dir, "tree")
	for _, p := range order {
		pkgDir := filepath.Join(tree, filepath.FromSlash(strings.TrimPrefix(p, "./")))
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			return err
		}
		src := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p, "./")), "testdata", "fuzz")
		if _, err := os.Stat(src); err == nil {
			if err := copyTree(src, filepath.Join(pkgDir, "testdata", "fuzz")); err != nil {
				return err
			}
		}
	}
	for _, f := range sourceFiles {
		if err := copyTree(filepath.Join(root, filepath.FromSlash(f)), filepath.Join(tree, filepath.FromSlash(f))); err != nil {
			return err
		}
	}
	if withData {
		for _, d := range dataDirs {
			src := filepath.Join(root, filepath.FromSlash(d))
			if _, err := os.Stat(src); err != nil {
				fmt.Printf("note: %s not present; not packed\n", d)
				continue
			}
			if err := copyTree(src, filepath.Join(tree, filepath.FromSlash(d))); err != nil {
				return err
			}
		}
	}
	if err := rehearse(root, tree, order, fuzzers); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte(runScript(commit, fuzzers)), 0o755); err != nil {
		return err
	}
	archive := strings.TrimSuffix(filepath.Clean(dir), string(filepath.Separator)) + ".tar.gz"
	if err := tarGz(dir, archive); err != nil {
		return err
	}
	fmt.Printf("package: %s (commit %s)\narchive: %s\nserver directory: ~/fuzz/gozipgo/%s/\n", dir, commit, archive, commit)
	return nil
}

// rehearse uruchamia każdy fuzzer na samych wejściach startowych (bez -fuzz), binarką tej maszyny, w katalogu
// paczki, czyli tak, jak uruchomi go serwer. Paczka, w której brakuje pliku czytanego przez fuzzer, nie powstaje:
// inaczej brak wyszedłby dopiero po godzinach w kolejce.
func rehearse(root, tree string, order []string, fuzzers []fuzzer) error {
	tmp, err := os.MkdirTemp("", "gozipgo-rehearse-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, p := range order {
		bin := filepath.Join(tmp, binName(p)+".test")
		cmd := exec.Command("go", "test", "-c", "-o", bin, p)
		cmd.Dir = root
		if b, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("go test -c %s: %v\n%s", p, err, b)
		}
		for _, f := range fuzzers {
			if f.pkg != p {
				continue
			}
			run := exec.Command(bin, "-test.run", "^"+f.name+"$")
			run.Dir = filepath.Join(tree, filepath.FromSlash(strings.TrimPrefix(p, "./")))
			if b, err := run.CombinedOutput(); err != nil {
				return fmt.Errorf("%s does not run on its seeds inside the package: %v\n%s", f.name, err, b)
			}
			fmt.Printf("rehearsed %s\n", f.name)
		}
	}
	return nil
}

// copyTree kopiuje drzewo plików albo pojedynczy plik; dowiązania do katalogów danych (w kopii roboczej) są
// rozwijane.
func copyTree(src, dst string) error {
	src, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func tarGz(dir, archive string) error {
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	base := filepath.Base(filepath.Clean(dir))
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		name := path.Join(base, filepath.ToSlash(rel))
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = name
		if d.IsDir() {
			hdr.Name += "/"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if d.Type().IsRegular() {
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, in)
			in.Close()
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// runScript zwraca run.sh: zwykły sh bez rozszerzeń bash (BusyBox ash, dash).
func runScript(commit string, fuzzers []fuzzer) string {
	var list strings.Builder
	for _, f := range fuzzers {
		fmt.Fprintf(&list, "%s %s %s\n", path.Clean(strings.TrimPrefix(f.pkg, "./")), binName(f.pkg), f.name)
	}
	return `#!/bin/sh
# Kampania fuzzingu gozipgo bez narzędzi Go (docs/fuzzing.md). Commit: ` + commit + `
#
# Użycie: ./run.sh [MINUTY_ŁĄCZNIE] [WORKERY]   (domyślnie 1500 min = 25 h, czyli ponad 24 h wymagane przez K5, workery: liczba CPU - 1, najwyżej 4)
#         przez wspólną kolejkę serwera: ~/fuzz/queue.sh ~/fuzz/gozipgo/` + commit + `   (jedna kampania naraz, nice 19)
#         WORK=/volume1/fuzz/work ./run.sh 480 2
#
# Każdy fuzzer dostaje równą część czasu. Dziennik: $WORK/journal.tsv (data, commit, pakiet, fuzzer, sekundy,
# wykonania, wynik); przebieg skryptu: run.log obok skryptu; pełne wyjście fuzzerów: $WORK/logs/. Korpus fuzzerów rośnie w $WORK/cache między uruchomieniami.
# Znalezione wejście, które łamie niezmiennik, Go zapisuje w tree/<pakiet>/testdata/fuzz/<Fuzzer>/ — skopiuj je do
# repozytorium. Wiersze dziennika dopisuje do docs/fuzzing.md: go -C tools/fuzz run . -root ../.. -import journal.tsv
set -u
COMMIT=` + commit + `
BASE=$(cd "$(dirname "$0")" && pwd)
WORK=${WORK:-$BASE/work}
TOTAL=${1:-1500}
CPUS=$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)
PAR=${2:-$((CPUS > 1 ? CPUS - 1 : 1))}
if [ "$PAR" -gt 4 ]; then PAR=4; fi
say() { echo "$@"; echo "$(date '+%Y-%m-%d %H:%M:%S') $*" >> "$BASE/run.log"; }
case "$(uname -m)" in
  x86_64|amd64) ARCH=linux-amd64 ;;
  aarch64|arm64) ARCH=linux-arm64 ;;
  *) echo "unsupported machine: $(uname -m)" >&2; exit 2 ;;
esac
mkdir -p "$WORK/logs" "$WORK/cache"
LIST='` + list.String() + `'
N=$(printf '%s' "$LIST" | grep -c .)
PER=$((TOTAL / N))
if [ "$PER" -lt 1 ]; then echo "too little time: $TOTAL min for $N fuzzers" >&2; exit 2; fi
say "gozipgo fuzz: $N fuzzers x $PER min, $PAR workers, $ARCH, commit $COMMIT, work $WORK"
FAILED=0
SUM_S=0
SUM_E=0
printf '%s' "$LIST" | while read -r DIR BIN NAME; do
  [ -n "$NAME" ] || continue
  START=$(date +%s)
  STAMP=$(date '+%Y-%m-%d %H:%M')
  LOG="$WORK/logs/$(date +%Y%m%d-%H%M%S)-$NAME.log"
  ( cd "$BASE/tree/$DIR" && "$BASE/bin/$ARCH/$BIN.test" -test.run '^$' -test.fuzz "^$NAME\$" \
      -test.fuzztime "${PER}m" -test.fuzzminimizetime 10s -test.parallel "$PAR" -test.timeout 0 \
      -test.fuzzcachedir "$WORK/cache/$NAME" ) > "$LOG" 2>&1
  RC=$?
  END=$(date +%s)
  SECS=$((END - START))
  EXECS=$(sed -n 's/.*execs: \([0-9][0-9]*\).*/\1/p' "$LOG" | tail -n 1)
  [ -n "$EXECS" ] || EXECS=0
  if grep -q 'not built with coverage instrumentation' "$LOG"; then
    RESULT="FAIL no coverage instrumentation log=$LOG"
  elif [ "$RC" -eq 0 ]; then
    RESULT=ok
  else
    INPUT=$(sed -n 's/.*Failing input written to \([^ ]*\).*/\1/p' "$LOG" | tail -n 1)
    RESULT="FAIL rc=$RC ${INPUT:+input=$DIR/$INPUT} log=$LOG"
  fi
  printf '%s\t%s\t./%s\t%s\t%s\t%s\t%s\n' "$STAMP" "$COMMIT" "$DIR" "$NAME" "$SECS" "$EXECS" "$RESULT" >> "$WORK/journal.tsv"
  say "$NAME: ${SECS}s, $EXECS execs, $RESULT"
done
echo "summary (journal $WORK/journal.tsv):"
LC_ALL=C awk -F '\t' -v c="$COMMIT" '$2 == c { s += $5; k += $5 * ($8 > 0 ? $8 : 1); e += $6; n++; if ($7 != "ok") f++ }
  END { printf "  %d runs, %.1f h wall-clock, %.1f core-h, %d execs, %d failure(s)\n", n, s / 3600, k / 3600, e, f; exit (f > 0) }' "$WORK/journal.tsv"
`
}

// stationScript zwraca run.sh dla stacji z narzędziami Go (docs/fuzzing.md): źródła commita leżą w src/ obok
// skryptu (git archive), binarki powstają na miejscu z instrumentacją pokrycia, a wszystkie fuzzery biegną
// jednocześnie, każdy przez ten sam czas. Dziennik ma ten sam układ co w paczce dla serwera bez Go.
func stationScript(commit string, fuzzers []fuzzer, minutes, workers int) string {
	var list, start strings.Builder
	for _, f := range fuzzers {
		dir := path.Clean(strings.TrimPrefix(f.pkg, "./"))
		fmt.Fprintf(&list, "%s %s %s\n", dir, binName(f.pkg), f.name)
		fmt.Fprintf(&start, "one %s %s %s &\n", dir, binName(f.pkg), f.name)
	}
	return `#!/bin/sh
# Kampania fuzzingu gozipgo na stacji z Go (docs/fuzzing.md). Commit: ` + commit + `
#
# Użycie: ./run.sh [MINUTY_NA_FUZZER] [PROCESY_NA_FUZZER]   (domyślnie ` + strconv.Itoa(minutes) + ` min i ` + strconv.Itoa(workers) + ` proc.; ` + strconv.Itoa(len(fuzzers)) + ` fuzzery naraz)
#         przez wspólną kolejkę stacji: ~/fuzz/queue.sh ~/fuzz/gozipgo/` + commit + `
#
# Źródła commita leżą w src/ obok skryptu. Wszystkie fuzzery biegną jednocześnie, a kampania trwa tyle, ile jeden
# fuzzer. K5 liczy godziny rdzenia każdego fuzzera (ADR 0009): minuty razy procesy, 24 h na fuzzer. Liczba fuzzerów
# razy liczba procesów: najwyżej 12 na M5 Pro i 6 na M6 (reguła globalna); wartości domyślne ustawia
# tools/fuzz -station (-duration w godzinach rdzenia na fuzzer, -parallel).
# Korpus fuzzerów jest wspólny dla kolejnych kampanii projektu: $CACHE/<Fuzzer> (domyślnie ~/fuzz/cache/gozipgo,
# decyzja właściciela z 2026-12-01). Jego rozmiar na starcie i na końcu trafia do run.log i do docs/fuzzing.md.
# Dziennik: work/journal.tsv (data, commit, pakiet, fuzzer, sekundy, wykonania, wynik, procesy); pełne wyjście: work/logs/.
# Wejście łamiące niezmiennik Go zapisuje w src/<pakiet>/testdata/fuzz/<Fuzzer>/ — skopiuj je do repozytorium.
set -u
COMMIT=` + commit + `
BASE=$(cd "$(dirname "$0")" && pwd)
WORK=$BASE/work
CACHE=${CACHE:-$HOME/fuzz/cache/gozipgo}
PER=${1:-` + strconv.Itoa(minutes) + `}
PAR=${2:-` + strconv.Itoa(workers) + `}
say() { echo "$(date '+%Y-%m-%d %H:%M:%S') $*"; }
mkdir -p "$WORK/logs" "$CACHE" "$BASE/bin"
corpus() { for F in $(printf '%s' "$LIST" | awk '{ print $3 }'); do printf ' %s=%s' "$F" "$(find "$CACHE/$F" -type f 2>/dev/null | wc -l | tr -d ' ')"; done; }
LIST='` + list.String() + `'
say "gozipgo fuzz: ` + strconv.Itoa(len(fuzzers)) + ` fuzzers x $PER min concurrently, $PAR workers each ($((PER * PAR / 60)) core-h per fuzzer), $(uname -s)-$(uname -m), commit $COMMIT, $(go version)"
say "corpus at start ($CACHE):$(corpus)"
printf '%s' "$LIST" | while read -r DIR BIN NAME; do
  [ -n "$NAME" ] || continue
  ( cd "$BASE/src" && go test -c -fuzz=Fuzz -o "$BASE/bin/$BIN.test" "./$DIR" ) || { say "build failed: $DIR"; exit 1; }
done || exit 1
one() { # DIR BIN NAME
  START=$(date +%s)
  STAMP=$(date '+%Y-%m-%d %H:%M')
  LOG="$WORK/logs/$(date +%Y%m%d-%H%M%S)-$3.log"
  ( cd "$BASE/src/$1" && "$BASE/bin/$2.test" -test.run '^$' -test.fuzz "^$3\$" \
      -test.fuzztime "${PER}m" -test.fuzzminimizetime 10s -test.parallel "$PAR" -test.timeout 0 \
      -test.fuzzcachedir "$CACHE/$3" ) > "$LOG" 2>&1
  RC=$?
  SECS=$(( $(date +%s) - START ))
  EXECS=$(sed -n 's/.*execs: \([0-9][0-9]*\).*/\1/p' "$LOG" | tail -n 1)
  [ -n "$EXECS" ] || EXECS=0
  if grep -q 'not built with coverage instrumentation' "$LOG"; then
    RESULT="FAIL no coverage instrumentation log=$LOG"
  elif [ "$RC" -eq 0 ]; then
    RESULT=ok
  else
    INPUT=$(sed -n 's/.*Failing input written to \([^ ]*\).*/\1/p' "$LOG" | tail -n 1)
    RESULT="FAIL rc=$RC ${INPUT:+input=$1/$INPUT} log=$LOG"
  fi
  printf '%s\t%s\t./%s\t%s\t%s\t%s\t%s\t%s\n' "$STAMP" "$COMMIT" "$1" "$3" "$SECS" "$EXECS" "$RESULT" "$PAR" >> "$WORK/journal.tsv"
  say "$3: ${SECS}s, $EXECS execs, $RESULT"
}
` + start.String() + `wait
say "corpus at end ($CACHE):$(corpus)"
echo "summary (journal $WORK/journal.tsv):"
LC_ALL=C awk -F '\t' -v c="$COMMIT" '$2 == c { s += $5; k += $5 * ($8 > 0 ? $8 : 1); e += $6; n++; if ($7 != "ok") f++ }
  END { printf "  %d runs, %.1f h wall-clock, %.1f core-h, %d execs, %d failure(s)\n", n, s / 3600, k / 3600, e, f; exit (f > 0) }' "$WORK/journal.tsv"
`
}

// maxStationWorkers to najwyższa suma procesów kampanii na stacji M5 Pro (reguła globalna; na M6 6).
const maxStationWorkers = 12

// station zapisuje run.sh dla stacji z Go. Commit musi być czysty: stacja dostaje źródła przez git archive,
// więc niezatwierdzone zmiany i tak by na nią nie trafiły.
func station(root, dir string, fuzzers []fuzzer, minutes, workers int) error {
	if n := len(fuzzers) * workers; n > maxStationWorkers {
		return fmt.Errorf("%d fuzzers × %d workers = %d processes; a campaign may use at most %d (M5 Pro), 6 on M6: lower -parallel",
			len(fuzzers), workers, n, maxStationWorkers)
	}
	if minutes < 1 {
		return fmt.Errorf("%d min per fuzzer is too short", minutes)
	}
	commit, modified := gitState(root)
	if modified {
		return fmt.Errorf("uncommitted changes: the station gets the sources of commit %s by git archive, commit first", commit)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte(stationScript(commit, fuzzers, minutes, workers)), 0o755); err != nil {
		return err
	}
	fmt.Printf("script: %s (commit %s)\nstation directory: ~/fuzz/gozipgo/%s/ with the sources in src/ (git archive %s)\n",
		filepath.Join(dir, "run.sh"), commit, commit, commit)
	return nil
}

// importJournal dopisuje do dziennika docs/fuzzing.md wiersze z journal.tsv z serwera. blind oznacza przebiegi
// binarką bez instrumentacji pokrycia: ich wynik „ok” dostaje dopisek i nie liczy się do K5.
func importJournal(src, journal, host string, blind bool) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var rs []result
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 7 {
			continue
		}
		start, err := time.ParseInLocation("2006-01-02 15:04", cols[0], time.Local)
		if err != nil {
			return fmt.Errorf("journal: %q: %w", cols[0], err)
		}
		secs, _ := strconv.ParseInt(cols[4], 10, 64)
		execs, _ := strconv.ParseInt(cols[5], 10, 64)
		r := result{fuzzer: fuzzer{pkg: path.Clean(cols[2]), name: cols[3]}, start: start, elapsed: time.Duration(secs) * time.Second,
			execs: execs, commit: cols[1], ok: cols[6] == "ok"}
		if c, dirty := strings.CutSuffix(r.commit, dirtySuffix); dirty {
			r.commit, r.modified = c, true
		}
		if r.pkg != "." && !strings.HasPrefix(r.pkg, "/") {
			r.pkg = "./" + r.pkg
		}
		if !r.ok {
			r.detail = cols[6]
		}
		r.host, r.blind = host, blind
		if len(cols) > 7 {
			// dziennik stacji podaje liczbę procesów na fuzzer: z niej dziennik testów liczy godziny rdzenia
			if n, err := strconv.Atoi(cols[7]); err == nil && n > 0 {
				r.host += fmt.Sprintf(", procesy: %d", n)
			}
		}
		rs = append(rs, r)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	fmt.Printf("%d row(s) appended to %s\n", len(rs), journal)
	return appendJournal(journal, rs)
}
