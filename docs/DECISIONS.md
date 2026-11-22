# Technical Decisions

Keputusan arsitektur penting yang diterapkan dan terlihat langsung di kode Yggdrasil. Untuk keputusan produk tingkat PRD (D1–D17), lihat [docs/PRD.md](PRD.md#12-decision-log).

| Tanggal | Keputusan | Alasan | Fase |
|---|---|---|---|
| 2026-10-15 | Satu biner pure-Go (`CGO_ENABLED=0`) dengan frontend tertanam (`go:embed`) | Build/install tanpa C compiler (`modernc.org/sqlite`, `web/embed.go`, `Taskfile.yml`); `-race` hanya diizinkan pada `task test:race`, semua dependensi wajib Apache-2.0-compatible (`task license`) | P0 |
| 2026-10-15 | Thin ConPTY/PTY wrapper sendiri daripada `go-pty` (D12) | Spike `go-pty` v0.2.2 membocorkan process handle, menghilangkan output saat close, membuang thread handle untuk job object, dan mewarisi parent env (`internal/platform/pty*.go`, `docs/spikes.md`) | P0 |
| 2026-10-17 | Isolasi penuh kode OS & spawn proses di `internal/platform` + clean env `internal/safety` | Ditegakkan `archtest` (larang `exec.Command`, `runtime.GOOS`, `os.Environ` di luar paket pemilik); semua child via `platform.Start` + Windows Job Objects (`PL-05`, `SF-04`) | P1 |
| 2026-10-17 | Penulisan state atomik bersama audit log lewat `db.Store.Commit` + `audit.Prepare` | Menjaga invariant 4 (redaksi token) & invariant 8 (audit trail konsisten) dalam satu transaksi `BEGIN IMMEDIATE`; query `internal/db/gen` terenkapsulasi di `internal/db` (`internal/db/tx.go`) | P1 |
| 2026-10-17 | Kontrak tipe tunggal di Go dengan codegen `sqlc` + `tygo` | Struct Go & query SQL jadi satu sumber kebenaran (`internal/db/gen/`, `web/src/api/gen/*.gen.ts`); perubahan kontrak langsung gagal saat `task typecheck` daripada diam-diam di runtime | P1 |
| 2026-10-17 | Adapter agent terisolasi (`internal/agents`) + widget frontend terisolasi | Adapter menormalisasi event CLI ke `Event` + `Capabilities` tanpa coupling ke `api`/UI (`archtest`); tiap widget di `web/src/widgets/` dilarang saling impor (`isolation.test.ts`) | P1 |
| 2026-10-17 | Functional Core / Imperative Shell ditegakkan secara statis (`archtest`) | Keputusan & state machine murni di `internal/core/<domain>` (tanpa IO/clock/import sibling) agar mudah diuji deterministik; efek & persistence tinggal di paket shell pemilik | P2 |
| 2026-11-01 | Keamanan lokal berlapis: loopback `127.0.0.1` + Host/Origin + per-launch UI session | Proteksi DNS rebinding & CSRF ditambah cookie `HttpOnly` dari token launch agar proses lokal/`curl` tidak bisa konfirmasi proposal; WS terminal pakai token sekali pakai 30s (`internal/api/`) | P3 |
| 2026-11-01 | Batas non-destruktif & isolasi host writer ke proposal terkonfirmasi | `archtest` melarang delete/force-push/writer host (`ConfirmedHosts`, `RepoHost`, dll.) di `api`/`mcp`/`agents`; hapus disk hanya via `platform.RemoveStaged` di `<worktree-root>/.removing/` pasca-konfirmasi | P3–P4 |
| 2026-11-22 | Repo trust memakai satu hash dari gabungan konfigurasi semua adapter terdaftar (SF-09) | UI persetujuan dan admission menyetujui artefak yang sama. Hash persetujuan lama tetap cocok jika daftar file yang ditemukan dan isinya sama. | P3 |
