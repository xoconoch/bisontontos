package store

import (
	"database/sql"
	"errors"
)

func (s *Store) CreateAdminSession(tokenHash, passwordTag, expiresAt string) error {
	t := now()
	if _, err := s.DB.Exec(`DELETE FROM admin_sessions WHERE expires_at <= ?`, t); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO admin_sessions (token_hash, password_tag, created_at, expires_at) VALUES (?,?,?,?)`,
		tokenHash, passwordTag, t, expiresAt)
	return err
}

func (s *Store) GetAdminSession(tokenHash string) (passwordTag, expiresAt string, ok bool, err error) {
	err = s.reader().QueryRow(`SELECT password_tag, expires_at FROM admin_sessions WHERE token_hash=?`, tokenHash).Scan(&passwordTag, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return passwordTag, expiresAt, true, nil
}

func (s *Store) DeleteAdminSession(tokenHash string) error {
	_, err := s.DB.Exec(`DELETE FROM admin_sessions WHERE token_hash=?`, tokenHash)
	return err
}

func (s *Store) ReviewExistsByID(id int64) (bool, error) {
	var exists int
	if err := s.reader().QueryRow(`SELECT EXISTS(SELECT 1 FROM reviews WHERE id=?)`, id).Scan(&exists); err != nil {
		return false, err
	}
	return exists == 1, nil
}
