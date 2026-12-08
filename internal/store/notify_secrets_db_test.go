package store

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Platform SMTP passwords are sealed at rest; legacy plaintext stays readable
// and is rewritten by the maintenance sweep.
func TestNotifyProviderPasswordEncryptedAtRest(t *testing.T) {
	st := openMailStore(t)
	ctx := context.Background()
	name := "enc-provider-" + uuid.NewString()[:8]
	p, err := st.CreateNotifyProvider(ctx, CreateNotifyProviderInput{
		Name: name, Type: "smtp",
		Config: NotifyProviderConfigInput{Host: "smtp.example.edu", Port: 587, Username: "u", Password: "s3cret!", From: "IAM <no-reply@example.edu>", TLS: "starttls"},
	}, "test")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var raw string
	if err := st.pool.QueryRow(ctx, `SELECT config->>'password' FROM iam.iam_notify_provider WHERE id=$1`, p.ID).Scan(&raw); err != nil {
		t.Fatalf("read raw: %v", err)
	}
	if raw == "s3cret!" || !strings.HasPrefix(raw, secretPrefix) {
		t.Fatalf("password not sealed at rest: %q", raw)
	}
	got, err := st.GetNotifyProvider(ctx, p.ID)
	if err != nil || got.Config.Password != "s3cret!" {
		t.Fatalf("decrypt on read: %+v err=%v", got.Config.Password, err)
	}
	if got.View().Config.Password != "" || !got.View().PasswordSet {
		t.Fatalf("view must not expose the password: %+v", got.View().Config)
	}
}

func TestEncryptNotifyProviderSecretsRewritesLegacy(t *testing.T) {
	st := openMailStore(t)
	ctx := context.Background()
	id := uuid.New()
	name := "legacy-provider-" + uuid.NewString()[:8]
	// Insert a legacy row exactly as the old code wrote it: plaintext json.
	if _, err := st.pool.Exec(ctx, `INSERT INTO iam.iam_notify_provider(id, name, type, config, enabled, created_by)
		VALUES ($1,$2,'smtp',$3::jsonb,true,'test')`, id, name,
		`{"host":"smtp.example.edu","port":587,"username":"u","password":"legacy-pw","from":"IAM <no-reply@example.edu>","tls":"starttls"}`); err != nil {
		t.Fatalf("insert legacy: %v", err)
	}
	got, err := st.GetNotifyProvider(ctx, id)
	if err != nil || got.Config.Password != "legacy-pw" {
		t.Fatalf("legacy read: %+v err=%v", got.Config.Password, err)
	}
	n, err := st.EncryptNotifyProviderSecrets(ctx)
	if err != nil || n < 1 {
		t.Fatalf("encrypt sweep: n=%d err=%v", n, err)
	}
	var raw string
	if err := st.pool.QueryRow(ctx, `SELECT config->>'password' FROM iam.iam_notify_provider WHERE id=$1`, id).Scan(&raw); err != nil {
		t.Fatalf("read raw: %v", err)
	}
	if !strings.HasPrefix(raw, secretPrefix) {
		t.Fatalf("legacy password not rewritten: %q", raw)
	}
	again, err := st.EncryptNotifyProviderSecrets(ctx)
	if err != nil {
		t.Fatalf("second sweep: %v", err)
	}
	if again != 0 {
		t.Fatalf("sweep is not idempotent: rewrote %d more", again)
	}
}
