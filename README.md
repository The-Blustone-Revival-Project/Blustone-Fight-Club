# Blustone Fight Club

Private ranking service for one Blustone game world. The [Game Server](https://github.com/The-Blustone-Revival-Project/Blustone-Game-Server) authenticates players, selects real opponents and owns all durable data. It can operate directly against SQLite while this process is unavailable. This project is independent of the cumulative-victory web event.

## Trust boundary

Run one process per world under UID 65532. Only the world and rank process should have access to the shared local socket directory. The socket is mode 0600. There is no TCP listener, player-facing endpoint, account credential, game database mount or reward capability. Requests are trusted internal operations. Never expose this socket through a proxy.

## Order and consistency

Higher points first, then the earliest server timestamp at which the current score was reached, then lower numeric player ID. Priorities only balance the tree. Each subtree stores its population, so a score replacement and rank lookup take expected O(log n) and a page takes expected O(log n + page size). The ID map and tree take O(n) memory. Readers can run concurrently. Mutations are exclusive. A replacement tree builds separately before the swap, so allow space for two trees.

The world supplies a random generation tied to the database transaction. A mismatch yields HTTP 409. The world uses SQL and restores the current generation. A speculative change cannot supply results for a rolled-back generation. The index is never authoritative for payouts, archived rank, inventory or battle results.

## Local protocol

Use HTTP over `FIGHT_SOCKET` (default `/run/club/rank.sock`).

| Request | Contract |
| --- | --- |
| GET /healthz | 204 indicates the process can answer, even before the first snapshot. |
| POST /snapshot | Send headers `X-Version` and `X-Count` with a stream of JSON entries. Each contains numeric `ID`, `Points` and `At` (Unix nanoseconds). IDs are unique and nonzero. A successful atomic replacement returns 204. |
| POST /rank | Send `Version`, optional `ID` and zero-based `Offset` with `Limit` up to 100. Returns `Rank` (one-based, zero if absent) and `IDs`. An optional `Change` entry with a fresh `Next` generation updates the entry before reading. |

## Build and verify

```sh
go vet ./...
go test -race ./...
go test -bench ThreeMillion -benchtime=1s -benchmem
docker build -t blustone-fight-club:local .
```

The benchmark measures parallel rank and 50-ID page reads on three million synthetic entries. It excludes HTTP, SQLite, score changes and season settlement. Use the paired Game Server branch and its production runbook for end-to-end checks. No deployment is triggered by this repository.

GPL-3.0-only.
