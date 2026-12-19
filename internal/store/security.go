package store

import (
	"strings"
	"time"
)

type SecurityEvent struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Actor     string `json:"actor"`
	IPHash    string `json:"ip_hash,omitempty"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) LogSecurityEvent(kind, actor, ipHash, detail string) {
	detail = strings.TrimSpace(detail)
	if len(detail) > 500 {
		detail = detail[:500]
	}
	_, _ = s.DB.Exec(`INSERT INTO security_events (kind, actor, ip_hash, detail, created_at) VALUES (?,?,?,?,?)`,
		kind, actor, ipHash, detail, now())
}

func (s *Store) ListSecurityEvents(limit int) ([]SecurityEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.reader().Query(`SELECT id, kind, actor, ip_hash, detail, created_at FROM security_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SecurityEvent{}
	for rows.Next() {
		var e SecurityEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.Actor, &e.IPHash, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ConsumeTOTPStep records step as used if it is strictly newer than the last
// accepted TOTP step, preventing replay of a previously used code.
func (s *Store) ConsumeTOTPStep(step int64) (bool, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO admin_totp_state (id, last_step) VALUES (1, 0)`); err != nil {
		return false, err
	}
	var last int64
	if err := tx.QueryRow(`SELECT last_step FROM admin_totp_state WHERE id=1`).Scan(&last); err != nil {
		return false, err
	}
	if step <= last {
		return false, nil
	}
	res, err := tx.Exec(`UPDATE admin_totp_state SET last_step=? WHERE id=1 AND last_step < ?`, step, step)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

// CleanupRetention applies the data retention policy: removes expired admin
// sessions, prunes old security events, deletes resolved requests/reports and
// clears old IP hashes.
func (s *Store) CleanupRetention(days int) error {
	if days <= 0 {
		return nil
	}
	current := now()
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	if _, err := s.DB.Exec(`DELETE FROM admin_sessions WHERE expires_at <= ?`, current); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM security_events WHERE created_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM requests WHERE status != 'open' AND created_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM reports WHERE status != 'open' AND created_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM aula_reports WHERE status != 'pending' AND created_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`UPDATE reviews SET ip_hash='' WHERE ip_hash != '' AND created_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`UPDATE aula_reports SET ip_hash='' WHERE ip_hash != '' AND created_at < ?`, cutoff); err != nil {
		return err
	}
	return nil
}
