# Load test results

`k6-case-flow.js`, shortened run (15 s ramp + 30 s at 50 new cases/s, plus 20 VUs reading the inbox).
Single API process (MODE=all) and PostgreSQL 16 on the same laptop (Apple M1, 16 GB).

| Date | Commit | Requests | Errors | start p95 | complete p95 | inbox p95 | Notes |
|---|---|---|---|---|---|---|---|
| 2026-11-26 | b8e397d+ | 26,292 | 0 % | 1.34 s ✗ | 512 ms ✗ | 239 ms | inbox returned every open item |
| 2026-11-26 | this commit | 34,196 | 0 % | 401 ms ✓ | 179 ms ✓ | 104 ms ✓ | inbox paged (200, most urgent first) + queue indexes |

| 2026-11-30 | round 0 (split services) | 111,543 | 0 % | 679 ms ✗ | 228 ms ✓ | 213 ms ✓ | full run (1 min ramp + 3 min at 50 new cases/s + 20 inbox VUs); api + 2 engine + integration + 2 scheduler + notify + Postgres in Docker on one laptop that was already at load average 14–27 from other work |

Targets for round 0: 5,000 concurrent users, 200,000 cases a day (about 2.3 new
cases/s on average, so 25/s at a 10× peak), 50 organisations. The run above
drives 50 new cases/s, twice that peak, with no errors. Starting a case missed
its 500 ms p95 goal on the shared laptop. Repeat on dedicated hardware (API and
Postgres on separate machines) before sizing production.

Engine-only benchmark (`go test ./internal/engine -bench Steps`): ~228,000 steps/s.
End-to-end on Postgres (`TestParallelCasesThroughput`, 200 parallel cases): ~950 steps/s.
