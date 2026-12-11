# Test log

For every release: its date and commit, every fuzzing campaign on its code and every run of the test corpora.
Entries are appended, never corrected; a later finding about an earlier entry is a new entry that points back.
The per-run fuzzing journal, in Polish, with every short local run as well, is
[docs/fuzzing.md](fuzzing.md) (table "Przebiegi"); the dated measurements are in [docs/testing.md](testing.md).

How fuzzing time is counted:

- **Core-hours, per fuzzer**: wall-clock time of the fuzzer times the number of processes it ran with, on a
  station where every process has a core of its own (the Mac mini stations; at most 12 processes per campaign on
  the M5 Pro, 6 on the M6). "18.75 core-h (6 h 15 min × 3)" is one fuzzer that ran 6 h 15 min with 3 processes.
- **Wall-clock**: the same campaign counted by the clock only. On the Synology server time is counted by the
  clock only, without multiplying by processes, because its four slow cores are shared.
- The release criterion K5 (ADR 0001, ADR 0009) requires 24 core-hours **for each fuzzer** on the candidate's
  library code, counted by `tools/evidence`; a run that fails on that code resets it. Up to 2026-12-03, K5
  counted the sum of the wall-clock times of all fuzzers (24 h in total); v0.2.0 was released under that rule.
- Only binaries built with coverage instrumentation count. Campaigns on the Synology server up to 2026-11-30 ran
  without it (a fault of the old packing command) and are listed as "blind".

## v0.2.0 (2026-12-01, commit `4049fb3`)

Library code identical to `b031405`, on which the campaign below ran.

### Fuzzing

Campaign on `b031405`, Mac mini M5 Pro (Apple M5 Pro, 15 cores, darwin/arm64, go1.26.6), all four fuzzers at
once, 2026-11-30 22:02 – 2026-12-01 04:17, coverage-guided. The corpus started from the seeds in the repository
only; "new inputs" is the number of inputs the fuzzer kept because they reached new code.

| Fuzzer | Wall-clock | Processes | Core-hours | Executions | New inputs | Findings |
|---|---|---|---|---|---|---|
| `FuzzReader` | 6 h 15 min | 3 | 18.75 (6 h 15 min × 3) | 1,550,006,440 | 913 | none |
| `FuzzInflate` | 6 h 15 min | 3 | 18.75 (6 h 15 min × 3) | 1,397,909,954 | 393 | none |
| `FuzzRoundTrip` | 6 h 15 min | 3 | 18.75 (6 h 15 min × 3) | 681,823,568 | 1,009 | none |
| `FuzzDeflate` | 6 h 15 min | 3 | 18.75 (6 h 15 min × 3) | 62,476,509 | 539 | none |
| **total** | 25 h (K5 as counted at release: met) | | 75 | 3,692,216,471 | 2,854 | none |

Blind campaign on `b031405` (not counted), Synology StormSyn (DS224+, Celeron J4125, 4 cores, linux/amd64),
fuzzers one after another, 3 processes each, 2026-11-30 06:18 – 2026-12-01 07:18: 6 h 15 min of wall-clock per
fuzzer, 25 h in total, 2,091,250,586 executions, no finding.

Blind campaigns on earlier candidates, superseded by `b031405` (not counted, no finding): `1469779`
(2026-11-27, `FuzzDeflate` only, stopped by the owner) and `3bb5a06` (2026-11-28, three fuzzers; `FuzzReader` did
not start because the package lacked a file it reads).

Campaigns after the release, on `350de44` (library code identical to `b031405` and to v0.2.0), Mac mini M5 Pro
(Apple M5 Pro, 15 cores, darwin/arm64, go1.26.6), all four fuzzers at once, coverage-guided, no finding.

Top-up to 24 core-hours per fuzzer under the rule of ADR 0009, 2026-12-05 21:52 – 23:37. The corpus started from
the one the `b031405` campaign left on the station.

| Fuzzer | Wall-clock | Processes | Core-hours | Executions | New inputs | Findings |
|---|---|---|---|---|---|---|
| `FuzzReader` | 1 h 45 min | 3 | 5.25 (1 h 45 min × 3) | 471,979,260 | 14 | none |
| `FuzzInflate` | 1 h 45 min | 3 | 5.25 (1 h 45 min × 3) | 385,638,496 | 6 | none |
| `FuzzRoundTrip` | 1 h 45 min | 3 | 5.25 (1 h 45 min × 3) | 164,559,106 | 30 | none |
| `FuzzDeflate` | 1 h 45 min | 3 | 5.25 (1 h 45 min × 3) | 16,609,736 | 4 | none |
| **total** | 7 h | | 21 | 1,038,786,598 | 54 | none |

A full campaign of 24 core-hours per fuzzer, 2026-12-11 09:35 – 17:35, job built with `fuzzboard/mkjob.sh`. This
job started from the seeds in the repository only, not from the corpus on the station; its inputs were added to
that corpus afterwards ([docs/fuzzing.md](fuzzing.md)).

| Fuzzer | Wall-clock | Processes | Core-hours | Executions | New inputs | Findings |
|---|---|---|---|---|---|---|
| `FuzzReader` | 8 h | 3 | 24 (8 h × 3) | 2,096,848,764 | 917 | none |
| `FuzzInflate` | 8 h | 3 | 24 (8 h × 3) | 1,818,172,815 | 400 | none |
| `FuzzRoundTrip` | 8 h | 3 | 24 (8 h × 3) | 683,600,768 | 1,053 | none |
| `FuzzDeflate` | 8 h | 3 | 24 (8 h × 3) | 82,720,453 | 552 | none |
| **total** | 32 h | | 96 | 4,681,342,800 | 2,922 | none |

Coverage-guided fuzzing of the v0.2.0 library code so far: 48 core-hours per fuzzer, 192 in all, 9,412,345,869
executions, longest run 8 h of wall-clock.

### Test corpora

| Date | Commit | Corpus | Result | Raw result |
|---|---|---|---|---|
| 2026-11-29 | `b031405` | interoperability corpus (28 archives of real programs) | 28/28 read in full: entry list and SHA-256 of every entry as in the manifest (18 strict, 10 with the option the manifest names) | `TestInteropCorpus`, [testdata/interop](../testdata/interop/) |
| 2026-11-29 | `b031405` | hostile corpus (40 archives) | 40/40 refused with the expected code | `TestHostileArchives`, [results/compare.tsv](results/compare.tsv) |
| 2026-11-29 | `b031405` | archives written by gozipgo (7) | 7/7 read back by gozipgo, `archive/zip`, klauspost/compress, 7-Zip, Python and bsdtar | [results/compare.tsv](results/compare.tsv) |

## v0.1.1 (2026-11-27, commit `ae95b72`)

Security fix after a finding of `FuzzReader` in a local run of 7 min 39 s (2026-11-27, commit `65eabd7` with
changes): an archive with a second end-of-directory record in the comment of the first was read differently from
other programs. No fuzzing campaign; local checking runs only ([docs/fuzzing.md](fuzzing.md)). The release did
not claim K5.

## v0.1.0 (2026-11-27, commit `4a0326b`)

No fuzzing campaign: a campaign was queued on the Synology server and did not run (the server lost power). Local
checking runs of `FuzzInflate` and `FuzzReader`, 230 s in total, no finding. The release did not claim K5.

| Date | Commit | Corpus | Result | Raw result |
|---|---|---|---|---|
| 2026-11-27 | `4a0326b` | interoperability corpus (22 archives) | 22/22 read in full: entry list and SHA-256 of every entry as in the manifest (12 strict, 10 with the option the manifest names) | `TestInteropCorpus`, [docs/testing.md](testing.md) |
