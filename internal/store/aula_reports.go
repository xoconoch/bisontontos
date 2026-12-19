package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var ErrAulaReportNotPending = errors.New("el reporte ya fue revisado")

func scanAulaReport(row interface{ Scan(...any) error }) (AulaReport, error) {
	var r AulaReport
	var reviewed sql.NullString
	if err := row.Scan(&r.ID, &r.Semester, &r.Room, &r.Day, &r.StartMin, &r.EndMin, &r.Note, &r.Status, &r.CreatedAt, &reviewed); err != nil {
		return r, err
	}
	if reviewed.Valid {
		r.ReviewedAt = reviewed.String
	}
	return r, nil
}

const aulaReportSelect = `SELECT id, semester, room, day, start_min, end_min, note, status, created_at, reviewed_at FROM aula_reports`

func (s *Store) GetAulaReport(id int64) (*AulaReport, error) {
	r, err := scanAulaReport(s.reader().QueryRow(aulaReportSelect+` WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) CreateAulaReport(semester, room string, day, startMin, endMin int, note, ipHash string) (bool, error) {
	var existing int64
	err := s.DB.QueryRow(`SELECT id FROM aula_reports
		WHERE semester=? AND room=? AND day=? AND start_min=? AND end_min=? AND status='pending' LIMIT 1`,
		semester, room, day, startMin, endMin).Scan(&existing)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	_, err = s.DB.Exec(`INSERT INTO aula_reports
		(semester, room, day, start_min, end_min, note, status, created_at, ip_hash)
		VALUES (?,?,?,?,?,?,'pending',?,?)`,
		semester, room, day, startMin, endMin, note, now(), ipHash)
	return false, err
}

func (s *Store) ListAulaReports(status string, limit int) ([]AulaReport, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	q := aulaReportSelect
	args := []any{}
	switch status {
	case "pending":
		q += ` WHERE status='pending'`
	case "resolved":
		q += ` WHERE status!='pending'`
	}
	q += ` ORDER BY CASE WHEN status='pending' THEN 0 ELSE 1 END, created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.reader().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []AulaReport{}
	for rows.Next() {
		r, err := scanAulaReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Status != "pending" {
			continue
		}
		warning, err := s.aulaReportOverlapWarning(out[i])
		if err != nil {
			return nil, err
		}
		out[i].OverlapWarning = warning
	}
	return out, nil
}

func (s *Store) aulaReportOverlapWarning(r AulaReport) (string, error) {
	var occID int64
	err := s.reader().QueryRow(`SELECT id FROM aula_occupancies
		WHERE semester=? AND room=? AND day=? AND start_min<? AND end_min>? LIMIT 1`,
		r.Semester, r.Room, r.Day, r.EndMin, r.StartMin).Scan(&occID)
	if err == nil {
		return fmt.Sprintf("Ya existe una ocupación manual que se traslapa (#%d).", occID), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var reportID int64
	err = s.reader().QueryRow(`SELECT id FROM aula_reports
		WHERE semester=? AND room=? AND day=? AND start_min<? AND end_min>? AND status='pending' AND id!=? LIMIT 1`,
		r.Semester, r.Room, r.Day, r.EndMin, r.StartMin, r.ID).Scan(&reportID)
	if err == nil {
		return fmt.Sprintf("Se traslapa con otro reporte pendiente (#%d).", reportID), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return "", nil
}

func (s *Store) ApproveAulaReport(id int64, room string, day, startMin, endMin int, note string) (*AulaOccupancy, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var semester, status string
	if err := tx.QueryRow(`SELECT semester, status FROM aula_reports WHERE id=?`, id).Scan(&semester, &status); err != nil {
		return nil, err
	}
	if status != "pending" {
		return nil, ErrAulaReportNotPending
	}
	t := now()
	var reportRef any = id
	res, err := tx.Exec(`INSERT INTO aula_occupancies
		(semester, room, day, start_min, end_min, note, report_id, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, semester, room, day, startMin, endMin, note, reportRef, t, t)
	if err != nil {
		return nil, err
	}
	occID, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE aula_reports SET room=?, day=?, start_min=?, end_min=?, note=?, status='approved', reviewed_at=? WHERE id=?`,
		room, day, startMin, endMin, note, t, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &AulaOccupancy{
		ID: occID, Semester: semester, Room: room, Day: day, StartMin: startMin, EndMin: endMin,
		Note: note, ReportID: &id, CreatedAt: t, UpdatedAt: t,
	}, nil
}

func (s *Store) RejectAulaReport(id int64) error {
	res, err := s.DB.Exec(`UPDATE aula_reports SET status='rejected', reviewed_at=? WHERE id=? AND status='pending'`, now(), id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrAulaReportNotPending
	}
	return nil
}

func scanAulaOccupancy(row interface{ Scan(...any) error }) (AulaOccupancy, error) {
	var o AulaOccupancy
	var reportID sql.NullInt64
	if err := row.Scan(&o.ID, &o.Semester, &o.Room, &o.Day, &o.StartMin, &o.EndMin, &o.Note, &reportID, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return o, err
	}
	if reportID.Valid {
		v := reportID.Int64
		o.ReportID = &v
	}
	return o, nil
}

const aulaOccSelect = `SELECT id, semester, room, day, start_min, end_min, note, report_id, created_at, updated_at FROM aula_occupancies`

func (s *Store) GetAulaOccupancy(id int64) (*AulaOccupancy, error) {
	o, err := scanAulaOccupancy(s.reader().QueryRow(aulaOccSelect+` WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *Store) ListAulaOccupancies() ([]AulaOccupancy, error) {
	rows, err := s.reader().Query(aulaOccSelect + ` ORDER BY semester COLLATE NOCASE ASC, day, start_min, room COLLATE NOCASE ASC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []AulaOccupancy{}
	for rows.Next() {
		o, err := scanAulaOccupancy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) CreateAulaOccupancy(o AulaOccupancy) (*AulaOccupancy, error) {
	t := now()
	res, err := s.DB.Exec(`INSERT INTO aula_occupancies
		(semester, room, day, start_min, end_min, note, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)`,
		o.Semester, o.Room, o.Day, o.StartMin, o.EndMin, o.Note, t, t)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetAulaOccupancy(id)
}

func (s *Store) UpdateAulaOccupancy(id int64, room string, day, startMin, endMin int, note string) (*AulaOccupancy, error) {
	room = strings.TrimSpace(room)
	res, err := s.DB.Exec(`UPDATE aula_occupancies SET room=?, day=?, start_min=?, end_min=?, note=?, updated_at=? WHERE id=?`,
		room, day, startMin, endMin, note, now(), id)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return s.GetAulaOccupancy(id)
}

func (s *Store) DeleteAulaOccupancy(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM aula_occupancies WHERE id=?`, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}
