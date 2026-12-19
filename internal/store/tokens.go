package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

type APIToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Scopes     string `json:"scopes"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	RevokedAt  string `json:"revoked_at,omitempty"`
}

var ErrTokenNotFound = errors.New("token no encontrado")

func HashAPIToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateAPIToken genera un token nuevo; devuelve el valor en claro una sola vez.
func (s *Store) CreateAPIToken(name, scopes string) (string, *APIToken, error) {
	name = strings.TrimSpace(name)
	scopes = strings.TrimSpace(scopes)
	if name == "" {
		return "", nil, errors.New("el nombre del token es obligatorio")
	}
	if scopes == "" {
		return "", nil, errors.New("los scopes del token son obligatorios")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	plain := "bt_" + hex.EncodeToString(buf)
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.DB.Exec(`INSERT INTO api_tokens (name, token_hash, scopes, created_at) VALUES (?,?,?,?)`,
		name, HashAPIToken(plain), scopes, now)
	if err != nil {
		return "", nil, err
	}
	id, _ := res.LastInsertId()
	return plain, &APIToken{ID: id, Name: name, Scopes: scopes, CreatedAt: now}, nil
}

func (s *Store) ListAPITokens() ([]APIToken, error) {
	rows, err := s.reader().Query(`SELECT id, name, scopes, created_at, COALESCE(last_used_at,''), COALESCE(revoked_at,'')
		FROM api_tokens ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []APIToken{}
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.Scopes, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIToken(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.DB.Exec(`UPDATE api_tokens SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		err = s.DB.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE id=?`, id).Scan(&exists)
		if err != nil {
			return err
		}
		if exists == 0 {
			return ErrTokenNotFound
		}
	}
	return nil
}

// ValidateAPIToken comprueba el token y que tenga el scope requerido.
func (s *Store) ValidateAPIToken(plain, requiredScope string) (*APIToken, bool, error) {
	if plain == "" {
		return nil, false, nil
	}
	var t APIToken
	err := s.DB.QueryRow(`SELECT id, name, scopes, created_at, COALESCE(last_used_at,''), COALESCE(revoked_at,'')
		FROM api_tokens WHERE token_hash=?`, HashAPIToken(plain)).
		Scan(&t.ID, &t.Name, &t.Scopes, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if t.RevokedAt != "" {
		return nil, false, nil
	}
	allowed := requiredScope == ""
	for _, sc := range strings.Fields(t.Scopes) {
		if sc == requiredScope || sc == "*" {
			allowed = true
			break
		}
	}
	if !allowed {
		return &t, false, nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.DB.Exec(`UPDATE api_tokens SET last_used_at=? WHERE id=?`, now, t.ID)
	return &t, true, nil
}

// ValidAPIToken indica si el token existe y está activo, sin evaluar scopes.
func (s *Store) ValidAPIToken(plain string) bool {
	if plain == "" {
		return false
	}
	var revoked sql.NullString
	err := s.reader().QueryRow(`SELECT revoked_at FROM api_tokens WHERE token_hash=?`, HashAPIToken(plain)).Scan(&revoked)
	if err != nil {
		return false
	}
	return !revoked.Valid || revoked.String == ""
}
