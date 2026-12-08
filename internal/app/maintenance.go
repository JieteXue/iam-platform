package app

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/store"
)

// RunMaintenance performs periodic housekeeping that does not belong in the
// request path: audit retention, backlog reporting and the one-off rewrite of
// historical audit rows that still carry a clear-text address.
func RunMaintenance(ctx context.Context, purge string, dryRun, stats, maskAuditPII bool, purgeGroups, purgeSessions, purgeEmails string, encryptNotify bool, rewriteIssuer string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	st := rt.Store

	if rewriteIssuer != "" {
		oldIssuer, newIssuer, ok := strings.Cut(rewriteIssuer, "=")
		if !ok || oldIssuer == "" || newIssuer == "" {
			return fmt.Errorf("-rewrite-identity-issuer expects OLD=NEW")
		}
		moved, left, err := st.RewriteIdentityIssuer(ctx, oldIssuer, newIssuer)
		if err != nil {
			return err
		}
		log.Printf("identities moved to %s: %d (still on %s: %d)", newIssuer, moved, oldIssuer, left)
	}

	if stats || dryRun {
		if err := reportAudit(ctx, st, purge); err != nil {
			return err
		}
	}
	if purgeGroups != "" {
		window, err := parseWindow(purgeGroups)
		if err != nil {
			return fmt.Errorf("parse group window: %w", err)
		}
		cutoff := time.Now().Add(-window)
		n, err := st.CountDeletedGroupsBefore(ctx, cutoff)
		if err != nil {
			return fmt.Errorf("count deleted groups: %w", err)
		}
		if dryRun {
			log.Printf("would delete %d soft-deleted groups older than %s", n, cutoff.Format(time.RFC3339))
		} else {
			deleted, err := st.PurgeDeletedGroupsBefore(ctx, cutoff)
			if err != nil {
				return fmt.Errorf("purge deleted groups: %w", err)
			}
			log.Printf("deleted %d soft-deleted groups older than %s", deleted, cutoff.Format(time.RFC3339))
		}
	}
	if purgeSessions != "" {
		window, err := parseWindow(purgeSessions)
		if err != nil {
			return fmt.Errorf("parse session window: %w", err)
		}
		cutoff := time.Now().Add(-window)
		if dryRun {
			n, err := st.CountSessionsOlderThan(ctx, cutoff)
			if err != nil {
				return fmt.Errorf("count session devices: %w", err)
			}
			log.Printf("would delete %d session device rows older than %s", n, cutoff.Format(time.RFC3339))
		} else {
			deleted, err := st.DeleteSessionsOlderThan(ctx, cutoff)
			if err != nil {
				return fmt.Errorf("purge session devices: %w", err)
			}
			log.Printf("deleted %d session device rows older than %s", deleted, window)
		}
	}
	if purgeEmails != "" {
		window, err := parseWindow(purgeEmails)
		if err != nil {
			return fmt.Errorf("parse email window: %w", err)
		}
		cutoff := time.Now().Add(-window)
		if dryRun {
			log.Printf("dry-run: would delete terminal email jobs older than %s", cutoff.Format(time.RFC3339))
		} else {
			deleted, err := st.PurgeEmailJobsBefore(ctx, cutoff)
			if err != nil {
				return fmt.Errorf("purge email jobs: %w", err)
			}
			log.Printf("deleted %d email jobs older than %s", deleted, cutoff.Format(time.RFC3339))
		}
	}
	if encryptNotify {
		n, err := st.EncryptNotifyProviderSecrets(ctx)
		if err != nil {
			return fmt.Errorf("encrypt notify secrets: %w", err)
		}
		log.Printf("encrypted %d notify provider password(s)", n)
	}
	if maskAuditPII {
		scanned, masked, err := st.MaskAuditEmails(ctx, dryRun)
		if err != nil {
			return fmt.Errorf("mask audit pii: %w", err)
		}
		log.Printf("audit pii: scanned=%d masked=%d", scanned, masked)
	}
	if purge == "" || dryRun {
		return nil
	}

	window, err := parseWindow(purge)
	if err != nil {
		return fmt.Errorf("parse window: %w", err)
	}
	cutoff := time.Now().Add(-window)
	deleted, err := st.PurgeAuditLogs(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("purge audit logs: %w", err)
	}
	log.Printf("deleted %d audit events older than %s", deleted, cutoff.Format(time.RFC3339))
	return nil
}

func reportAudit(ctx context.Context, st *store.Store, window string) error {
	if _, total, err := st.ListAuditLogsPage(ctx, store.AuditFilter{}, 1, 0); err != nil {
		log.Printf("audit stats: %v", err)
	} else {
		log.Printf("audit events: total=%d", total)
	}
	if window != "" {
		w, err := parseWindow(window)
		if err != nil {
			return fmt.Errorf("parse window: %w", err)
		}
		cutoff := time.Now().Add(-w)
		if _, matching, err := st.ListAuditLogsPage(ctx, store.AuditFilter{To: &cutoff}, 1, 0); err != nil {
			log.Printf("purge preview: %v", err)
		} else {
			log.Printf("would delete %d audit events older than %s", matching, cutoff.Format(time.RFC3339))
		}
	}
	if outbox, err := st.ListOutboxEvents(ctx, 200, "failed"); err == nil {
		log.Printf("failed outbox events (most recent 200): %d", len(outbox))
	}
	return nil
}

func parseWindow(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("empty window")
	}
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil {
			return 0, err
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	return time.ParseDuration(raw)
}
