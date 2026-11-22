# AGENTS.md

Yggdrasil (`ygg`) adalah local control plane multi-repo (Go + React/TS, single binary `CGO_ENABLED=0`).

## Sumber Kebenaran (Baca Sebelum Mulai)
- **Fase aktif & status:** `docs/PLAN.md` + detail fase terkait di `docs/phases/Pn.md`
- **Requirement & decision log produk:** `docs/PRD.md` (referensikan ID seperti `AG-17`, `SF-06` di commit)
- **Keputusan arsitektur kode:** `DECISIONS.md`
- **Aturan lengkap, konvensi & 11 safety invariants:** `docs/AGENTS.md` (wajib dipatuhi penuh)

## Workflow Per Fase
1. Kerjakan **satu fase** (atau sub-batch sesuai `docs/phases/Pn.md`) pada satu waktu; jangan merambah item di bagian *Out of scope*.
2. Untuk state machine / keputusan baru, pisahkan pure core di `internal/core/<domain>` dan efek di paket shell pemilik (`docs/AGENTS.md` §5.11).
3. Jangan ubah file hasil generate secara manual (`internal/db/gen/`, `web/src/api/gen/`); jalankan `task generate`.
4. Setelah selesai, perbarui checklist di `docs/phases/Pn.md`, status di `docs/PLAN.md`, dan `docs/CHANGELOG.md` (jika user-visible).

## Batas Keras (Tidak Boleh Dilanggar)
- **No cgo** untuk build/ship (`CGO_ENABLED=0`); `-race` hanya untuk `task test:race`.
- **No OS/process escape:** semua spawn proses lewat `internal/platform.Start`, tanpa `runtime.GOOS` di luar `internal/platform`, tanpa `os.Environ` di luar `internal/safety`.
- **Non-destruktif:** jangan implementasikan force push, `reset --hard`, hapus branch, atau hapus file disk (kecuali `platform.RemoveStaged` pasca-konfirmasi).
- **Proposal & audit:** mutasi main checkout/remote wajib proposal terkonfirmasi; penulisan state lewat `db.Store.Commit` + `audit.Prepare`.
- **Tes terisolasi:** jangan memanggil repo nyata, host nyata, atau CLI/API LLM nyata di automated tests (gunakan `t.TempDir()`, fixtures, mock adapter).
- **Nama & privasi:** biner selalu `ygg` (bukan `yggdrasil`); hanya gunakan data fiktif (`acme-shop`).

## Perintah Verifikasi (DoD Dasar)
```sh
task generate      # sqlc + tygo
task lint          # golangci-lint + ESLint
task typecheck     # TypeScript strict
task test          # CGO_ENABLED=0 go test ./...
task test:web      # Vitest
```
Jalankan juga perintah DoD spesifik di `docs/phases/Pn.md` (dan `task test:e2e` / `task license` / `task build` bila relevan).
