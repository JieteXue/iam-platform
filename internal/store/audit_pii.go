package store

import (
	"context"
	"encoding/json"
	"strings"
)

// auditEmailFields are the audit detail keys that historically carried a
// personal address in clear text.
var auditEmailFields = []string{"email", "from", "to"}

// MaskAuditEmails rewrites audit rows that still store a personal address in
// clear text. Rows written after the masking change already hold j***@domain
// and are left alone, so a second run reports masked=0. dryRun scans and counts
// without writing.
func (s *Store) MaskAuditEmails(ctx context.Context, dryRun bool) (scanned, masked int, err error) {
	rows, err := s.pool.Query(ctx, `SELECT id, detail FROM iam.iam_audit_log
		WHERE detail ? 'email' OR detail ? 'from' OR detail ? 'to'
		ORDER BY id`)
	if err != nil {
		return 0, 0, mapError(err)
	}
	type rewrite struct {
		id     int64
		detail map[string]any
	}
	var pending []rewrite
	for rows.Next() {
		var id int64
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return scanned, masked, mapError(err)
		}
		scanned++
		var detail map[string]any
		if err := json.Unmarshal(raw, &detail); err != nil {
			continue // malformed detail is not ours to guess at
		}
		changed := false
		for _, key := range auditEmailFields {
			value, ok := detail[key].(string)
			if !ok {
				continue
			}
			if maskedValue, ok := maskPlaintextEmails(value); ok {
				detail[key] = maskedValue
				changed = true
			}
		}
		if changed {
			pending = append(pending, rewrite{id: id, detail: detail})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return scanned, masked, mapError(err)
	}
	if dryRun || len(pending) == 0 {
		return scanned, len(pending), nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return scanned, 0, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, r := range pending {
		if _, err := tx.Exec(ctx, `UPDATE iam.iam_audit_log SET detail=$2::jsonb WHERE id=$1`, r.id, jsonBytes(r.detail)); err != nil {
			return scanned, masked, mapError(err)
		}
		masked++
	}
	if err := tx.Commit(ctx); err != nil {
		return scanned, masked, mapError(err)
	}
	return scanned, masked, nil
}

// maskPlaintextEmails masks every address in a value that may be a single
// address, a display form (Name <addr>) or a recipient list. It reports whether
// anything changed. Addresses that are already masked (j***@example.edu) are
// left alone so the rewrite stays idempotent.
func maskPlaintextEmails(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' })
	changed := false
	for i, part := range parts {
		addr, prefix, suffix := splitDisplayAddress(strings.TrimSpace(part))
		if !strings.Contains(addr, "@") || strings.Contains(addr, "***") {
			continue
		}
		masked := maskedAuditEmail(addr)
		if masked == addr {
			continue
		}
		parts[i] = prefix + masked + suffix
		changed = true
	}
	if !changed {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

// splitDisplayAddress separates "Name <addr>" into the address and the
// surrounding decoration, so only the address itself is rewritten.
func splitDisplayAddress(s string) (addr, prefix, suffix string) {
	if lt := strings.IndexByte(s, '<'); lt >= 0 {
		if gt := strings.LastIndexByte(s, '>'); gt > lt {
			return strings.TrimSpace(s[lt+1 : gt]), s[:lt+1], s[gt:]
		}
	}
	return s, "", ""
}
