package store

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// NotifyProviderConfig is the persisted SMTP configuration. Password never
// appears in JSON responses: use NotifyProviderView.PasswordSet instead.
type NotifyProviderConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
	Password string `json:"-"`
	From     string `json:"from"`
	TLS      string `json:"tls"`
}

// NotifyProviderConfigInput is the write shape; it is the only type that
// accepts a plaintext password.
type NotifyProviderConfigInput struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	TLS      string `json:"tls"`
}

// NotifyProvider is the internal representation (including the password for
// delivery). Its Config password is still excluded from JSON by the tag.
type NotifyProvider struct {
	ID         uuid.UUID            `json:"id"`
	Name       string               `json:"name"`
	Type       string               `json:"type"`
	PlatformID *uuid.UUID           `json:"platform_id"`
	Config     NotifyProviderConfig `json:"config"`
	Enabled    bool                 `json:"enabled"`
	CreatedBy  string               `json:"created_by"`
	CreatedAt  time.Time            `json:"created_at"`
	UpdatedAt  time.Time            `json:"updated_at"`
}

// NotifyProviderView is safe to return from the API. PasswordSet tells
// operators whether a credential is stored without disclosing it.
type NotifyProviderView struct {
	ID          uuid.UUID            `json:"id"`
	Name        string               `json:"name"`
	Type        string               `json:"type"`
	PlatformID  *uuid.UUID           `json:"platform_id"`
	Config      NotifyProviderConfig `json:"config"`
	PasswordSet bool                 `json:"password_set"`
	Enabled     bool                 `json:"enabled"`
	CreatedBy   string               `json:"created_by"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

type CreateNotifyProviderInput struct {
	Name       string                    `json:"name"`
	Type       string                    `json:"type"`
	PlatformID *uuid.UUID                `json:"platform_id"`
	Config     NotifyProviderConfigInput `json:"config"`
	Enabled    *bool                     `json:"enabled"`
}

// UpdateNotifyProviderInput uses pointers for partial PATCH semantics. When
// Config.Password is empty the existing password is preserved; use
// ClearPassword to remove it explicitly.
type UpdateNotifyProviderInput struct {
	Name          *string                    `json:"name"`
	Type          *string                    `json:"type"`
	Config        *NotifyProviderConfigInput `json:"config"`
	Enabled       *bool                      `json:"enabled"`
	ClearPassword bool                       `json:"clear_password"`
}

const notifyProviderColumns = `id, name, type, platform_id, config, enabled, created_by, created_at, updated_at`

func (p NotifyProvider) View() NotifyProviderView {
	cfg := p.Config
	cfg.Password = "" // defense in depth: views never carry the credential
	return NotifyProviderView{
		ID: p.ID, Name: p.Name, Type: p.Type, PlatformID: p.PlatformID,
		Config: cfg, PasswordSet: p.Config.Password != "",
		Enabled: p.Enabled, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func (s *Store) scanNotifyProvider(row pgx.Row) (NotifyProvider, error) {
	var p NotifyProvider
	var raw []byte
	err := row.Scan(&p.ID, &p.Name, &p.Type, &p.PlatformID, &raw, &p.Enabled,
		&p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, mapError(err)
	}
	if len(raw) > 0 {
		var stored struct {
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Username string `json:"username"`
			Password string `json:"password"`
			From     string `json:"from"`
			TLS      string `json:"tls"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil {
			return p, fmt.Errorf("decode notify provider %s config: %w", p.ID, err)
		}
		password, derr := decodeSecret(s.notifyKey, stored.Password)
		if derr != nil {
			return p, derr
		}
		p.Config = NotifyProviderConfig{
			Host: stored.Host, Port: stored.Port, Username: stored.Username,
			Password: password, From: stored.From, TLS: stored.TLS,
		}
	}
	return p, nil
}

func normalizeNotifyProviderType(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		t = "smtp"
	}
	if t != "smtp" {
		return "", fmt.Errorf("%w: type must be smtp", ErrValidation)
	}
	return t, nil
}

func normalizeNotifyProviderName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: name is required", ErrValidation)
	}
	if len(name) > 100 {
		return "", fmt.Errorf("%w: name must be at most 100 characters", ErrValidation)
	}
	return name, nil
}

func normalizeNotifyProviderConfig(in NotifyProviderConfigInput) (NotifyProviderConfig, error) {
	host := strings.TrimSpace(in.Host)
	if host == "" {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.host is required", ErrValidation)
	}
	if strings.Contains(host, "://") || strings.ContainsAny(host, " \t\r\n/") {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.host must be a hostname or IP without a scheme, path or whitespace", ErrValidation)
	}
	if in.Port < 1 || in.Port > 65535 {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.port must be between 1 and 65535", ErrValidation)
	}
	from := strings.TrimSpace(in.From)
	if from == "" {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.from is required", ErrValidation)
	}
	if strings.ContainsAny(from, "\r\n") {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.from contains a newline", ErrValidation)
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.from must be a valid email address", ErrValidation)
	}
	tlsMode := strings.ToLower(strings.TrimSpace(in.TLS))
	if tlsMode == "" {
		tlsMode = "starttls"
	}
	switch tlsMode {
	case "starttls", "implicit", "none":
	default:
		return NotifyProviderConfig{}, fmt.Errorf("%w: config.tls must be starttls, implicit or none", ErrValidation)
	}
	return NotifyProviderConfig{
		Host: host, Port: in.Port, Username: strings.TrimSpace(in.Username),
		Password: in.Password, From: from, TLS: tlsMode,
	}, nil
}

func notifyProviderConfigJSON(c NotifyProviderConfig) ([]byte, error) {
	return json.Marshal(struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username,omitempty"`
		Password string `json:"password,omitempty"`
		From     string `json:"from"`
		TLS      string `json:"tls"`
	}{c.Host, c.Port, c.Username, c.Password, c.From, c.TLS})
}

// maskedAuditFrom keeps a sender mailbox out of the audit trail while leaving
// the domain visible (a From header may carry a display name).
func maskedAuditFrom(from string) string {
	if addr, err := mail.ParseAddress(from); err == nil {
		return maskedAuditEmail(addr.Address)
	}
	return maskedAuditEmail(from)
}

func notifyProviderAuditDetail(p NotifyProvider) map[string]any {
	return map[string]any{
		"name": p.Name, "type": p.Type, "platform_id": p.PlatformID,
		"host": p.Config.Host, "from": maskedAuditFrom(p.Config.From), "tls": p.Config.TLS,
		"enabled": p.Enabled, "password_set": p.Config.Password != "",
	}
}

func (s *Store) CreateNotifyProvider(ctx context.Context, in CreateNotifyProviderInput, actor string) (NotifyProvider, error) {
	name, err := normalizeNotifyProviderName(in.Name)
	if err != nil {
		return NotifyProvider{}, err
	}
	typ, err := normalizeNotifyProviderType(in.Type)
	if err != nil {
		return NotifyProvider{}, err
	}
	cfg, err := normalizeNotifyProviderConfig(in.Config)
	if err != nil {
		return NotifyProvider{}, err
	}
	stored := cfg
	stored.Password, err = encodeSecret(s.notifyKey, cfg.Password)
	if err != nil {
		return NotifyProvider{}, fmt.Errorf("encrypt provider password: %w", err)
	}
	rawConfig, err := notifyProviderConfigJSON(stored)
	if err != nil {
		return NotifyProvider{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var out NotifyProvider
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		out, err = s.scanNotifyProvider(tx.QueryRow(ctx, `INSERT INTO iam.iam_notify_provider
			(name, type, platform_id, config, enabled, created_by)
			VALUES ($1,$2,$3,$4::jsonb,$5,$6) RETURNING `+notifyProviderColumns,
			name, typ, in.PlatformID, rawConfig, enabled, actor))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "NOTIFY_PROVIDER_CREATED", "NOTIFY_PROVIDER", out.ID,
			notifyProviderAuditDetail(out))
	})
	if err != nil {
		return NotifyProvider{}, err
	}
	return out, nil
}

// ListNotifyProviders returns safe views. A nil platformID lists all providers
// (global and every platform); a non-nil value lists that platform's providers.
func (s *Store) ListNotifyProviders(ctx context.Context, platformID *uuid.UUID) ([]NotifyProviderView, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+notifyProviderColumns+` FROM iam.iam_notify_provider
		WHERE ($1::uuid IS NULL OR platform_id=$1) ORDER BY name`, platformID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make([]NotifyProviderView, 0)
	for rows.Next() {
		p, err := s.scanNotifyProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p.View())
	}
	return out, mapError(rows.Err())
}

// GetNotifyProvider returns the provider with its password for internal use
// (delivery and test sends). HTTP handlers must return View() instead.
func (s *Store) GetNotifyProvider(ctx context.Context, id uuid.UUID) (NotifyProvider, error) {
	return s.scanNotifyProvider(s.pool.QueryRow(ctx, `SELECT `+notifyProviderColumns+`
		FROM iam.iam_notify_provider WHERE id=$1`, id))
}

func (s *Store) UpdateNotifyProvider(ctx context.Context, id uuid.UUID, in UpdateNotifyProviderInput, actor string) (NotifyProvider, error) {
	var out NotifyProvider
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		current, err := s.scanNotifyProvider(tx.QueryRow(ctx, `SELECT `+notifyProviderColumns+`
			FROM iam.iam_notify_provider WHERE id=$1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		name := current.Name
		if in.Name != nil {
			name, err = normalizeNotifyProviderName(*in.Name)
			if err != nil {
				return err
			}
		}
		typ := current.Type
		if in.Type != nil {
			typ, err = normalizeNotifyProviderType(*in.Type)
			if err != nil {
				return err
			}
		}
		cfg := current.Config
		if in.Config != nil {
			next := *in.Config
			if next.Password == "" && !in.ClearPassword {
				next.Password = current.Config.Password
			}
			if in.ClearPassword {
				next.Password = ""
			}
			cfg, err = normalizeNotifyProviderConfig(next)
			if err != nil {
				return err
			}
		} else if in.ClearPassword {
			cfg.Password = ""
		}
		enabled := current.Enabled
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		stored := cfg
		stored.Password, err = encodeSecret(s.notifyKey, cfg.Password)
		if err != nil {
			return fmt.Errorf("encrypt provider password: %w", err)
		}
		rawConfig, err := notifyProviderConfigJSON(stored)
		if err != nil {
			return err
		}
		out, err = s.scanNotifyProvider(tx.QueryRow(ctx, `UPDATE iam.iam_notify_provider SET
			name=$2, type=$3, config=$4::jsonb, enabled=$5, updated_at=now()
			WHERE id=$1 RETURNING `+notifyProviderColumns, id, name, typ, rawConfig, enabled))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "NOTIFY_PROVIDER_UPDATED", "NOTIFY_PROVIDER", id,
			notifyProviderAuditDetail(out))
	})
	if err != nil {
		return NotifyProvider{}, err
	}
	return out, nil
}

func (s *Store) DeleteNotifyProvider(ctx context.Context, id uuid.UUID, actor string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var p NotifyProvider
		var err error
		p, err = s.scanNotifyProvider(tx.QueryRow(ctx, `DELETE FROM iam.iam_notify_provider
			WHERE id=$1 RETURNING `+notifyProviderColumns, id))
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "NOTIFY_PROVIDER_DELETED", "NOTIFY_PROVIDER", id,
			notifyProviderAuditDetail(p))
	})
}

// ResolveNotifyProvider picks the enabled SMTP provider for a platform,
// preferring a platform-specific row over the global default. It returns
// (nil, nil) when neither exists so callers can fall back to environment SMTP
// or a logging no-op.
func (s *Store) ResolveNotifyProvider(ctx context.Context, platformID *uuid.UUID) (*NotifyProvider, error) {
	p, err := s.scanNotifyProvider(s.pool.QueryRow(ctx, `SELECT `+notifyProviderColumns+`
		FROM iam.iam_notify_provider
		WHERE enabled=true AND type='smtp' AND (platform_id=$1 OR platform_id IS NULL)
		ORDER BY (platform_id IS NULL), updated_at DESC, name
		LIMIT 1`, platformID))
	if err == ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// NotifyProviderSMTPAddr returns the dial address for a provider.
func NotifyProviderSMTPAddr(p NotifyProvider) string {
	return net.JoinHostPort(p.Config.Host, strconv.Itoa(p.Config.Port))
}

// EncryptNotifyProviderSecrets rewrites legacy plaintext SMTP passwords with
// the configured key. Idempotent: rows already prefixed are skipped.
func (s *Store) EncryptNotifyProviderSecrets(ctx context.Context) (int, error) {
	if s.notifyKey == nil {
		return 0, fmt.Errorf("notify secret key is not configured")
	}
	rows, err := s.pool.Query(ctx, `SELECT id, config FROM iam.iam_notify_provider`)
	if err != nil {
		return 0, mapError(err)
	}
	type row struct {
		id  uuid.UUID
		raw []byte
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.raw); err != nil {
			rows.Close()
			return 0, mapError(err)
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, mapError(err)
	}
	encrypted := 0
	for _, r := range all {
		var stored struct {
			Password string `json:"password"`
		}
		if err := json.Unmarshal(r.raw, &stored); err != nil {
			return encrypted, fmt.Errorf("decode notify provider %s config: %w", r.id, err)
		}
		if stored.Password == "" || stcredHasPrefix(stored.Password) {
			continue
		}
		sealed, err := encodeSecret(s.notifyKey, stored.Password)
		if err != nil {
			return encrypted, err
		}
		var cfg map[string]any
		if err := json.Unmarshal(r.raw, &cfg); err != nil {
			return encrypted, err
		}
		cfg["password"] = sealed
		updated, err := json.Marshal(cfg)
		if err != nil {
			return encrypted, err
		}
		if _, err := s.pool.Exec(ctx, `UPDATE iam.iam_notify_provider SET config=$2::jsonb WHERE id=$1`, r.id, updated); err != nil {
			return encrypted, mapError(err)
		}
		encrypted++
	}
	return encrypted, nil
}

func stcredHasPrefix(v string) bool { return strings.HasPrefix(v, secretPrefix) }
