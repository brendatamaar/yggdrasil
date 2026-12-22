@AGENTS.md

## Catatan Khusus Claude Code

- Workflow per fase mengikuti `AGENTS.md` (blok `repo-playbook`) dan `docs/AGENTS.md` (termasuk 11 safety invariants). Jangan menggantikan workflow ini dengan pola `phase-<n>-log.md` lama.
- Subagent spesialis opsional tersedia di `.claude/agents/` (`go-backend`, `platform-windows`, `frontend`, `test-engineer`, `safety-reviewer`); gunakan hanya bila sesuai scope fase dan aturan `phase-routing`.
- Hemat token: prioritaskan subagent `sonnet` untuk implementasi rutin, brief singkat, dan baca hanya bagian PRD/docs yang dibutuhkan fase.
