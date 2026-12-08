// Command iam-maintenance performs periodic housekeeping that does not belong in
// the request path: audit retention, backlog reporting.
//
// Examples:
//
//	iam-maintenance -stats
//	iam-maintenance -purge-audit-older-than 180d
//	iam-maintenance -purge-audit-older-than 180d -dry-run
//	iam-maintenance -mask-audit-pii
//	iam-maintenance -purge-deleted-groups-older-than 30d -dry-run
//	iam-maintenance -purge-sessions-older-than 30d
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	purge := flag.String("purge-audit-older-than", "", "delete audit events older than this window, e.g. 180d or 4320h")
	dryRun := flag.Bool("dry-run", false, "only report what would be deleted")
	stats := flag.Bool("stats", false, "print audit/outbox statistics and exit")
	maskAuditPII := flag.Bool("mask-audit-pii", false, "replace clear-text addresses in historical audit rows with masked forms")
	purgeGroups := flag.String("purge-deleted-groups-older-than", "", "hard-delete soft-deleted group tombstones older than this window, e.g. 30d")
	purgeEmails := flag.String("purge-email-jobs-older-than", "", "delete sent/failed email queue rows older than this window, e.g. 30d")
	encryptNotify := flag.Bool("encrypt-notify-secrets", false, "re-encrypt legacy plaintext notify provider passwords with NOTIFY_SECRET_KEY_FILE")
	purgeSessions := flag.String("purge-sessions-older-than", "", "delete session device rows not seen for this window, e.g. 30d")
	rewriteIssuer := flag.String("rewrite-identity-issuer", "", "move identity rows from OLD issuer to NEW: OLD=NEW (domain change)")
	flag.Parse()

	if *purge == "" && !*stats && !*maskAuditPII && *purgeGroups == "" && *purgeSessions == "" && *purgeEmails == "" && !*encryptNotify && *rewriteIssuer == "" {
		flag.Usage()
		log.Fatal("nothing to do: pass -stats, -purge-audit-older-than, -mask-audit-pii, -purge-deleted-groups-older-than or -purge-sessions-older-than")
	}

	if err := app.RunMaintenance(context.Background(), *purge, *dryRun, *stats, *maskAuditPII, *purgeGroups, *purgeSessions, *purgeEmails, *encryptNotify, *rewriteIssuer); err != nil {
		log.Fatal(err)
	}
}
