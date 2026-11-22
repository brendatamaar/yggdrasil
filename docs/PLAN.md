# Yggdrasil — Implementation Plan

> Status: Phased workflow · Goal: release **v1.0.0** with the full scope in [docs/PRD.md](PRD.md).
> Approach: clean rewrite in Go (backend) + React/TypeScript (frontend) embedded into one `CGO_ENABLED=0` binary (`ygg`).
> Conventions & safety invariants: [AGENTS.md](../AGENTS.md) · [docs/AGENTS.md](AGENTS.md) · [docs/DECISIONS.md](DECISIONS.md).
> Pure decisions go in `internal/core/<domain>`, effects in the owning shell package (`docs/AGENTS.md` §5.11).

## Arsitektur ringkas

- **Delivery:** Satu biner pure-Go (`ygg`, `CGO_ENABLED=0`) yang menanamkan frontend React/TypeScript (`web/embed.go`).
- **Data flow:** `Project → Repo → Worktree → Task → Change set` (opsional `ParentTaskID` satu level untuk sub-tasks).
- **Backend (`cmd/ygg`, `internal/`):** Functional Core murni di `internal/core/<domain>` (ditegakkan `internal/archtest`) + imperative shells (`repos`, `builds`, `devservers`, `tasks`, `proposals`, `actions`, `mcp`, `api`).
- **Isolasi sistem:** Seluruh kode OS/spawn/PTY berada di `internal/platform` (Windows Job Objects + thin ConPTY), clean env & guards di `internal/safety`.
- **Storage & kontrak:** SQLite pure-Go (`modernc.org/sqlite`), migrasi `goose`, query `sqlc`, transaksi atomik + audit log (`db.Store.Commit` + `audit.Prepare`), WebSocket `coder/websocket`, MCP Go SDK.
- **Frontend (`web/`):** React, TypeScript strict, Vite, TanStack Query & Router, Zustand, Tailwind/Radix, tipe dibangkitkan dari Go via `tygo` (`web/src/api/gen/`).

## Status Fase

| ID | Nama | Status | Depends on | Parallel-safe with | Detail |
|---|---|---|---|---|---|
| `P0` | Spikes & project setup (`v0.1.0`) | `done` | — | — | [Ringkasan](#p0--spikes-and-project-setup--v010) · [log](phases/phase-0.md) |
| `P1` | Foundations (`v0.2.0`) | `done` | `P0` | — | [Ringkasan](#p1--foundations--v020) · [log](phases/phase-1.md) |
| `P2` | Workspace parity (`v0.3.0`) | `done` | `P1` | — | [Ringkasan](#p2--workspace-parity--v030) · [log](phases/phase-2.md) |
| `P3` | Agents & safety (`v0.4.0`) | `in-progress` | `P1`, `P2` | `P7`, `P9`, `P10` | [docs/phases/P3.md](phases/P3.md) · [log](phases/phase-3.md) |
| `P4` | Complete the core loop (`v0.5.0`) | `done` | `P2`, `P3` | — | [Ringkasan](#p4--complete-the-core-loop--v050) · [log](phases/phase-4.md) |
| `P5` | Dev servers, terminal, env & toolchains (`v0.6.0`) | `done` | `P2`, `P4` | — | [Ringkasan](#p5--dev-servers-terminal-worktree-env-and-toolchains--v060) · [log](phases/phase-5.md) |
| `P6` | Workspace → agent actions, notices & new repos (`v0.7.0`) | `done` | `P2`, `P3`, `P4` | — | [Ringkasan](#p6--workspace--agent-actions-notifications-new-repos--v070) · [log](phases/phase-6.md) |
| `P7` | Agent power features (`v0.8.0`) | `todo` | `P3`, `P4` | `P3` (sisa), `P8`, `P10` | [docs/phases/P7.md](phases/P7.md) |
| `P8` | Community adapters (`v0.9.0`) | `todo` | `P1`, `P3` | `P7`, `P9`, `P10` | [docs/phases/P8.md](phases/P8.md) |
| `P9` | Automation & cross-repo intelligence (`v0.10.0`) | `todo` | `P2`, `P3`, `P4`, `P6` | `P3` (sisa), `P8`, `P10` | [docs/phases/P9.md](phases/P9.md) |
| `P10` | Remote access mode (`v0.11.0`) | `todo` | `P1`, `P3` | `P3` (sisa), `P7`, `P8`, `P9` | [docs/phases/P10.md](phases/P10.md) |
| `P11` | Launch (`v1.0.0`) | `todo` | `P3` (sisa), `P7`, `P8`, `P9`, `P10` | — | [docs/phases/P11.md](phases/P11.md) |

> Catatan paralelisme: fase yang ditandai parallel-safe memiliki paket domain terpisah, tetapi tetap perlu koordinasi saat menyentuh titik temu bersama (`internal/db/` nomor migrasi, `cmd/ygg` wiring, `internal/api` route table). `P3` (sisa OpenCode) dan `P8` sama-sama menyentuh `internal/agents/` dan `cmd/ygg/doctor.go`, sehingga disarankan berurutan.

---

## Fase Selesai (`done`)

### P0 — Spikes and project setup → `v0.1.0`
- **Goal:** Buktikan komponen berisiko di Windows (ConPTY, Job Objects, agent streaming, pure-Go SQLite) dan bangun kerangka repo publik yang siap build satu biner.
- **Handoff notes (git log):** Tag `v0.1.0` (`de39ff9`), `eb6feb8` (tick CI boxes). Keempat spike lulus di `spikes/` dengan temuan di [docs/spikes.md](spikes.md) (D12 memilih thin ConPTY wrapper sendiri di atas `x/sys/windows` daripada `go-pty`). Repo publik `brendatamaar/yggdrasil`, `LICENSE`/`NOTICE` (Apache-2.0), `Taskfile.yml`, `.goreleaser.yaml`, `web/embed.go` (`go:embed all:dist`), CI Windows (`CGO_ENABLED=0`), dan `fixtures/demo-gen` selesai. Catatan terbuka minor: pemilihan domain proyek (PRD open question 1) ditangguhkan hingga `P11`. Detail historis: [phase-0.md](phases/phase-0.md).

### P1 — Foundations → `v0.2.0`
- **Goal:** Bangun fondasi lintas fitur: skema awal, `platform`, `safety`, `git`, `api`, `audit`, pipeline `sqlc`/`tygo`, kontrak adapter + mock/Claude Code, shell frontend, widget grid, dan `ygg doctor`.
- **Handoff notes (git log):** Tag `v0.2.0` (`eb6feb8`), termasuk `e9fd794`/`680b465` (`task smoke` di CI) dan `76a6490`/`d172b30` (verifikasi manual Claude Code real CLI). Fondasi utama tersedia di `internal/{core,db,platform,safety,git,api,audit,archtest,agents/{claudecode,mock}}`, `web/src/{api,components,widgets}`, dan migrasi `00001_init.sql` (sudah memuat `parent_task_id` untuk `P7`). Detail historis: [phase-1.md](phases/phase-1.md).

### P2 — Workspace parity → `v0.3.0`
- **Goal:** Samakan kemampuan sisi workspace dengan alat personal: tracking repo, status & filter, halaman repo, git actions aman, git hosts (GitLab/GitHub/Gitea), toolchain & build queue, code search, home hero, widgets, dan tema.
- **Handoff notes (git log):** Ditutup di `b0d6342` (belum ditag `v0.3.0`), setelah `a4322d4` (adopsi functional core model), `a9ceb56` (shared contracts & migrasi `00003`), dan `c2b26ba`. Paket utama: `internal/{repos,hosts/{gitlab,github,gitea},builds,builds/toolchains/{node,maven,gradle,custom},search}` + `internal/core/{repos,hosts,builds,search}`. `GH-03` (MR via push options) dipindahkan ke `P3` (`adc59f2`). Perf gate 50 repos terukur ~8.0–8.4s (<10s, `task perf`). Detail historis: [phase-2.md](phases/phase-2.md).

### P4 — Complete the core loop → `v0.5.0`
- **Goal:** Tutup loop inti lintas repo: prompt → kerja terisolasi di worktree → auto-verify → review diff + catatan inline → change set + merge order → local `--no-ff` merge & safe worktree removal.
- **Handoff notes (git log):** Ditutup di `0edb96c` (belum ditag `v0.5.0`; `b42d7f5` merge ke `main`), termasuk `e2f38dd` (migrasi `00005`), `bd123c9` (wiring), `9fbff84`/`56495e9` (invariant 1 & 8 tests), dan `87d60f5` (multi-repo e2e). Paket utama: `internal/{verify,changesets,core/{verify,review,changesets,landing}}`, `platform.RemoveStaged` untuk penghapusan worktree terkonfirmasi dengan deteksi file lock Windows, dan `web/src/features/{review,changesets}`. Detail historis: [phase-4.md](phases/phase-4.md).

### P5 — Dev servers, terminal, worktree env and toolchains → `v0.6.0`
- **Goal:** Memungkinkan banyak worktree paralel menjalankan aplikasi masing-masing tanpa bentrok port pada seluruh ekosistem v1 (Go, .NET, Python uv/Poetry/pip+venv) beserta terminal dock, bootstrap profiles, dan compose opsional.
- **Handoff notes (git log):** Tag `v0.6.0` (`2f96629`), termasuk migrasi `00006_devservers_env.sql`, `be344e4` (wiring), `c3d2e15` (e2e + smoke), serta hardening rounds `9b09874`..`a990b38` (idempotent audit queues, restart-safe audit IDs, time-bounded quarantine). Paket utama: `internal/{devservers,terminal,worktreeenv,builds/toolchains/{golang,dotnet,python}}` dan `web/src/features/{devservers,terminal,repoenv}`. Detail historis: [phase-5.md](phases/phase-5.md).

### P6 — Workspace → agent actions, notifications, new repos → `v0.7.0`
- **Goal:** Menjadikan dashboard sebagai daftar aksi agent: CI logs & issues, setiap item "Needs attention" punya aksi agent, noise detection, notifikasi in-app + browser minimal, standup widget, new repo + publish GitHub, dan empty states.
- **Handoff notes (git log):** Tag `v0.7.0` (`6a64d1a`), ditutup di `a2c438f` dan catatan rilis Windows CI fixes di `c5ca962` (`f450411` COM heap safety, `7a4dedf` deterministic quarantine test, `d3bd5cf`/`36f4e0f` demo Python/uv fixes). Paket utama: `internal/{actions,notify,standup,newrepos}`, migrasi `00007`/`00008`, `web/src/features/{actions,notifications,standup,newrepo,noise}`, dan Playwright specs `web/e2e/05..60`. Detail historis: [phase-6.md](phases/phase-6.md).

---

## Fase Tersisa (`in-progress` / `todo`)

Detail lengkap tiap fase (Tasks, DoD berupa perintah, Out of scope, Handoff notes) dipisah ke `docs/phases/Pn.md`:

- **P3 (`in-progress`) — Agents & safety (sisa: OpenCode reference adapter):** Inti Phase 3 telah rilis di tag `v0.4.0` (`be76e60`); tersisa implementasi & verifikasi `internal/agents/opencode` (`AG-03`, `D6`). Lihat [docs/phases/P3.md](phases/P3.md).
- **P7 (`todo`) — Agent power features (`v0.8.0`):** Plan mode, checkpoints/rewind, budgets, overlap warnings, dan sub-tasks satu tingkat (`AG-16`–`AG-19`, `AG-23`–`AG-26`). Lihat [docs/phases/P7.md](phases/P7.md).
- **P8 (`todo`) — Community adapters (`v0.9.0`):** Codex CLI, Gemini CLI, Claude Code alt backends, `ygg doctor` adapter checks, dan panduan kontributor (`AG-03`–`AG-05`). Lihat [docs/phases/P8.md](phases/P8.md).
- **P9 (`todo`) — Automation & cross-repo intelligence (`v0.10.0`):** Scheduled tasks, release notes, `XR-02` API contracts (`oasdiff` + evaluasi `gotreesitter`), `DB-02` read-only DB, dan `NR-05` publish GitLab. Lihat [docs/phases/P9.md](phases/P9.md).
- **P10 (`todo`) — Remote access mode (`v0.11.0`):** Login, session expiry, explicit bind (off by default), docs jaringan privat, dan update threat model (`RA-01`–`RA-03`). Lihat [docs/phases/P10.md](phases/P10.md).
- **P11 (`todo`) — Launch (`v1.0.0`):** Audit PRD v1, privacy audit, README/demo assets, contributor guides, final license & clean Windows install check, rilis `v1.0.0`. Lihat [docs/phases/P11.md](phases/P11.md).

---

## Risks

| Risk | Mitigation |
|---|---|
| `gotreesitter` is pre-1.0 | `XR-02` is advisory only; re-check maturity before `P9` (`D13`); `oasdiff` layer works independently. |
| Sub-tasks add scheduling complexity & token spend | One level only, child cap, shared `maxAgents` queue, split budget; `parent_task_id` already exists from `00001_init.sql`. |
| Agent CLIs change output formats / sub-agent schemas | Normalized `Event` with optional `ParentID`, capability flags, recorded fixtures per adapter; community adapters isolated. |
| Enforcement gaps for adapters without permission hooks | Honest `"limited enforcement"` capability; restricted to worktree-only Code mode (`SF-06`). |
| Dependency needing cgo or incompatible license | `CGO_ENABLED=0` enforced in `Taskfile.yml`/CI; `task license` checks Go + npm production dependencies. |
| Leaking private data | Fictional fixtures (`acme-shop`) only; full privacy audit in `P11` before `v1.0.0`. |
