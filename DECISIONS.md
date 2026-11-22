# Architectural Decisions

Keputusan arsitektur penting yang telah diterapkan dan terlihat langsung di kode Yggdrasil. Untuk keputusan produk tingkat PRD (D1–D17), lihat [docs/PRD.md](docs/PRD.md#12-decision-log).

## 1. Satu biner pure-Go (`CGO_ENABLED=0`) dengan frontend tertanam (`go:embed`)
- **Bukti kode:** `Taskfile.yml` (`env: CGO_ENABLED: "0"`, task `build`), `web/embed.go` (`//go:embed all:dist`), `go.mod` (`modernc.org/sqlite`, `go tool sqlc`, `go tool tygo`).
- **Keputusan:** Seluruh aplikasi dikirim sebagai satu executable `ygg` tanpa ketergantungan C compiler saat build atau install. `-race` (`task test:race`) adalah satu-satunya tempat `CGO_ENABLED=1` diizinkan, khusus pengujian.
- **Konsekuensi:** Setiap dependensi Go baru wajib pure-Go dan berlisensi kompatibel Apache-2.0 (diverifikasi `task license`).

## 2. Functional Core / Imperative Shell yang ditegakkan secara statis (`archtest`)
- **Bukti kode:** `internal/core/<domain>` (18 subpaket domain), `.functional-effect.json`, `internal/archtest/rules.go` (`corePure`, `coreSubpackages`).
- **Keputusan:** Seluruh keputusan dan state machine ditulis sebagai fungsi murni `(state2, commands) = step(state1, input)` di `internal/core/<domain>`. `archtest` membatasi import core hanya ke allowlist stdlib murni + `internal/core` (tanpa IO, tanpa `time.Now`, tanpa import antar-sibling domain). Efek, persistence, dan eksekusi command tinggal di paket shell pemilik (`internal/builds`, `internal/proposals`, `internal/actions`, dll.).
- **Konsekuensi:** Logika bisnis mudah diuji dengan property tests deterministik; fitur stateful baru wajib memisahkan pure decision sebelum menulis shell.

## 3. Isolasi penuh kode OS & spawn proses di `internal/platform`
- **Bukti kode:** `internal/platform/` (`start_windows.go`, `job_windows.go`, `open_windows.go`, `paths.go`, `resolve.go`), `internal/archtest/rules.go` (`os/exec`, `os.StartProcess`, `syscall.StartProcess`, `windows.CreateProcess`, dan `runtime.GOOS` dilarang di luar `internal/platform`).
- **Keputusan:** Tidak ada paket lain yang boleh memeriksa OS atau memanggil `exec.Command`. Semua proses anak masuk melalui `platform.Start` dengan clean environment (`internal/safety`, `os.Environ` dilarang di luar `internal/safety`) dan Windows Job Objects agar semua child process mati bersama `ygg`, sementara editor/folder diluncurkan di luar job (`PL-05`).
- **Konsekuensi:** Perilaku spesifik Windows (path panjang, `.cmd`/`.bat` wrapper, file locks, blokir `\\wsl$`) terpusat dan teruji lewat contract suite (`internal/platform/platformtest`).

## 4. Wrapper ConPTY/PTY tipis milik sendiri daripada `go-pty` (D12)
- **Bukti kode:** `internal/platform/pty.go`, `internal/platform/pty_windows.go`, `internal/platform/pty_unix.go`, `docs/spikes.md`.
- **Keputusan:** Terminal menggunakan wrapper tipis langsung di atas `golang.org/x/sys/windows` (Windows ConPTY) dan `creack/pty` (Unix), bukan `aymanbagabas/go-pty`, karena spike Phase 0 membuktikan `go-pty` v0.2.2 membocorkan process handle, menghilangkan output saat close, membuang thread handle untuk race-free job assignment, dan mewarisi parent env (`SF-04`).
- **Konsekuensi:** Kode PTY lebih terukur untuk invariant keamanan dan lifecycle, dengan kontrak kecil di `internal/platform` agar implementasi bisa diubah tanpa menyentuh `internal/terminal`.

## 5. Penulisan state atomik bersama audit log lewat `db.Store.Commit` + `audit.Prepare`
- **Bukti kode:** `internal/db/tx.go` (`BEGIN IMMEDIATE`), `internal/db/sqlcschema/`, `internal/db/migrate0000*.go`, `internal/archtest/rules.go` (`storeWrites`, `db/gen only from db`, `AppendAudit`).
- **Keputusan:** Tidak ada paket di luar `internal/db` yang boleh memanggil query `internal/db/gen` secara langsung; `Store` hanya mengekspor read, `AppendTaskEvent`, dan `Commit` agar mutasi state dan entri audit (wajib lewat `audit.Prepare` untuk redaksi token) selalu commit dalam satu transaksi. Migrasi kompleks ditulis dalam Go (`migrate00003/5/7/8.go`) dengan cermin DDL di `internal/db/sqlcschema/` agar `sqlc` tetap sinkron.
- **Konsekuensi:** Audit trail konsisten (invariant 8) dan bebas bocoran token (invariant 4); setiap perubahan skema baru harus memperbarui migrasi + `sqlcschema` + `task generate`.

## 6. Batas keamanan non-destruktif & isolasi host writer ke proposal terkonfirmasi
- **Bukti kode:** `internal/archtest/rules.go` (`proposals and git never delete files`, `phase4NoDelete`, `noConfirmedHostWriters`), `internal/platform/removestaged.go`, `internal/hosts/`.
- **Keputusan:** Operasi destruktif (`os.Remove`, `RemoveAll`, `reset --hard`, `branch -D`, `--force`) dilarang secara statis di lapisan bisnis/API/MCP/git; proposal penghapusan hanya memindahkan file ke `_to_delete/`. Satu-satunya penghapusan disk adalah `platform.RemoveStaged` di bawah `<worktree-root>/.removing/` setelah konfirmasi user. Selain itu, tipe penulis git host (`ConfirmedHosts`, `CommentHost`, `RepoHost`, `PushAuthorizer`) dilarang direferensikan oleh `internal/api`, `internal/mcp`, dan `internal/agents`.
- **Konsekuensi:** Agent maupun request HTTP tidak mungkin memutasi remote atau menghapus file secara langsung tanpa melewati jalur proposal + konfirmasi hash.

## 7. Keamanan lokal berlapis: loopback + Host/Origin + per-launch UI session
- **Bukti kode:** `internal/api/middleware.go` (`guard`, `hostOriginOK`), `internal/api/session.go` (`SessionCookie`), `internal/api/terminal.go` (token WebSocket 30 detik sekali pakai), `Taskfile.yml` (`YGG_WRITE_MODES`).
- **Keputusan:** Server default bind ke `127.0.0.1` dengan cek Host/Origin anti-DNS-rebinding dan anti-CSRF, ditambah token launch acak per eksekusi yang ditukar menjadi cookie `HttpOnly` sehingga proses lokal atau `curl` tanpa Origin tetap tidak bisa mengonfirmasi proposal. Akses terminal membutuhkan token sekali pakai dan tidak dapat dijangkau agent/MCP.
- **Konsekuensi:** Aman untuk pemakaian lokal secara default; mode remote (`P10`) akan menambah autentikasi eksplisit tanpa melemahkan default ini.

## 8. Kontrak tipe tunggal di Go dengan codegen `sqlc` + `tygo`
- **Bukti kode:** `sqlc.yaml`, `tygo.yaml`, `internal/db/gen/`, `web/src/api/gen/*.gen.ts`, `Taskfile.yml` (`task generate`).
- **Keputusan:** Struct Go (DTO API & domain `Event`) dan query SQL menjadi satu-satunya sumber kebenaran; TypeScript dan akses DB dibangkitkan via `task generate` dan dilarang diedit manual.
- **Konsekuensi:** Perubahan kontrak API mematahkan `task typecheck` saat build alih-alih gagal diam-diam di runtime.

## 9. Adapter agent terisolasi + widget frontend terisolasi
- **Bukti kode:** `internal/agents/adapter.go`, `capabilities.go`, `event.go`, `internal/archtest/rules.go` (`agents contract depends on core only`, `api does not import an adapter`), `web/src/widgets/isolation.test.ts`, `web/src/widgets/registry.ts`.
- **Keputusan:** Adapter CLI menormalisasi output ke `Event` (dengan `ParentID` opsional untuk sub-agent) dan mendeklarasikan `Capabilities`; `internal/api` dan UI dilarang bergantung pada format CLI spesifik. Di frontend, server state dikelola TanStack Query, UI-only state di Zustand, dan tiap widget di `web/src/widgets/<name>/` dilarang saling mengimpor (diuji otomatis).
- **Konsekuensi:** Menambah adapter (`P3` OpenCode, `P8` Codex/Gemini) atau widget baru tidak menyebabkan coupling lintas modul.
