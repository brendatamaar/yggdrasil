package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/brendatamaar/yggdrasil/internal/agents"
	"github.com/brendatamaar/yggdrasil/internal/audit"
	"github.com/brendatamaar/yggdrasil/internal/core"
	"github.com/brendatamaar/yggdrasil/internal/core/guard"
	"github.com/brendatamaar/yggdrasil/internal/db"
)

// scanRepoConfig uses the same configuration scope for approval and admission.
func (s *Service) scanRepoConfig(ctx context.Context, dir string) (guard.Scan, error) {
	var paths, names []string
	for _, adapter := range s.c.Adapters.All() {
		if p, ok := adapter.(agents.RepoConfigProvider); ok {
			paths = append(paths, p.ConfigPaths()...)
		}
		if n, ok := adapter.(agents.ConfigNameProvider); ok {
			names = append(names, n.ConfigNames()...)
		}
	}
	slices.Sort(paths)
	slices.Sort(names)
	return s.c.Scanner.Scan(ctx, dir, slices.Compact(paths), slices.Compact(names))
}

// TrustStatus scans a repo's agent config and returns its trust state (SF-09).
// A repo that cannot be scanned completely is Untrusted. A repo that does not
// exist is db.ErrNotFound.
func (s *Service) TrustStatus(ctx context.Context, repo core.RepoID) (guard.Trust, error) {
	return s.trustStep(ctx, repo, nil)
}

// Trust records trust in hash, the config the user was shown. When that hash
// is no longer the repo's config, it returns the unchanged (not Trusted) state
// and a nil error.
func (s *Service) Trust(ctx context.Context, repo core.RepoID, hash string) (guard.Trust, error) {
	return s.trustStep(ctx, repo, func(now time.Time) guard.TrustInput {
		return guard.UserTrusts{Repo: repo, Hash: hash, Now: now}
	})
}

// Revoke withdraws trust from a repo.
func (s *Service) Revoke(ctx context.Context, repo core.RepoID) (guard.Trust, error) {
	return s.trustStep(ctx, repo, func(now time.Time) guard.TrustInput {
		return guard.UserRevokes{Repo: repo, Now: now}
	})
}

// trustStep scans the repo, folds the scan into the stored state, applies the
// user's input (nil for a plain status) and persists the resulting commands
// and audit entries in one Commit.
func (s *Service) trustStep(ctx context.Context, repoID core.RepoID, user func(time.Time) guard.TrustInput) (guard.Trust, error) {
	repo, err := s.c.Store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, fmt.Errorf("find repo %s: %w", repoID, err)
	}
	trusted, hash, err := s.c.Store.GetRepoTrust(ctx, repoID)
	if err != nil {
		return nil, fmt.Errorf("read trust of repo %s: %w", repoID, err)
	}
	now := s.c.Now().UTC()
	var st guard.Trust = guard.Unknown{Repo: repoID}
	if trusted && len(hash) == 64 {
		st = guard.Trusted{Repo: repoID, Hash: hash}
	}
	var scanCmds, userCmds []guard.Command
	readOnly := user == nil // reading the status never writes
	scan, serr := s.scanRepoConfig(ctx, repo.Path)
	if serr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.c.Log.Warn("agent config scan incomplete", "repo", repoID, "err", serr)
		// The core clears nothing on a failed scan; the stored trust is
		// withdrawn here as the admission path does.
		st, _ = guard.StepTrust(st, guard.ScanFailed{Repo: repoID, Why: serr.Error()})
		if trusted && !readOnly {
			scanCmds = append(scanCmds, guard.ClearTrust{Repo: repoID},
				guard.Audit{Entry: guard.AuditEntry{Action: "guard.trust", Outcome: "scan_incomplete", Repo: repoID}})
		}
		// Nothing the user asked can be applied to a config we cannot see.
		return st, s.persistTrust(ctx, scanCmds, nil)
	}
	// Trusted states keep the scan they were computed from, so a revoke can
	// show what was trusted.
	if t, ok := st.(guard.Trusted); ok && t.Hash == scan.Hash {
		t.Scan = scan
		st = t
	}
	var c []guard.Command
	st, c = guard.StepTrust(st, guard.Scanned{Repo: repoID, Scan: scan, Now: now})
	scanCmds = append(scanCmds, c...)
	if readOnly {
		// The status is the view only; a changed config reads as Untrusted
		// and the stored trust is cleared at admission.
		return st, nil
	}
	st, c = guard.StepTrust(st, user(now))
	userCmds = append(userCmds, c...)
	return st, s.persistTrust(ctx, scanCmds, userCmds)
}

// persistTrust applies PersistTrust, ClearTrust and Audit commands in one
// Commit. Audit entries from scanCmds are caused by the system, those from
// userCmds by the user's click. Nothing to do is not an error.
func (s *Service) persistTrust(ctx context.Context, scanCmds, userCmds []guard.Command) error {
	cmds := append(append([]guard.Command{}, scanCmds...), userCmds...)
	if len(cmds) == 0 {
		return nil
	}
	var entries []core.AuditEntry
	for i, c := range cmds {
		a, ok := c.(guard.Audit)
		if !ok {
			continue
		}
		actor := "user"
		if i < len(scanCmds) {
			actor = "system"
		}
		detail := map[string]any{"outcome": a.Entry.Outcome}
		if len(a.Entry.Files) > 0 {
			detail["files"] = a.Entry.Files
		}
		raw, err := json.Marshal(detail)
		if err != nil {
			return fmt.Errorf("encode audit detail: %w", err)
		}
		e, err := audit.Prepare(core.AuditEntry{Actor: actor, Action: a.Entry.Action, Subject: "repo:" + string(a.Entry.Repo), Detail: raw},
			s.c.Redactor, core.AuditID(s.c.NewID("aud")), s.c.Now())
		if err != nil {
			return fmt.Errorf("prepare audit entry: %w", err)
		}
		entries = append(entries, e)
	}
	return s.c.Store.Commit(ctx, func(tx *db.Tx) error {
		for _, c := range cmds {
			switch c := c.(type) {
			case guard.PersistTrust:
				if err := tx.SetRepoTrust(ctx, c.Repo, true, c.Hash); err != nil {
					return err
				}
			case guard.ClearTrust:
				if err := tx.SetRepoTrust(ctx, c.Repo, false, ""); err != nil {
					return err
				}
			}
		}
		for _, e := range entries {
			if err := tx.AppendAudit(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
}
