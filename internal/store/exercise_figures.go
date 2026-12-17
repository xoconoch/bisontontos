package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var figureIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func validateExerciseFiguresBasic(figs []ExerciseFigure) error {
	if len(figs) > MaxFiguresPerExercise {
		return fmt.Errorf("máximo %d figuras por ejercicio", MaxFiguresPerExercise)
	}
	seen := map[string]bool{}
	for i, f := range figs {
		id := strings.TrimSpace(f.ID)
		if id == "" {
			return fmt.Errorf("figuras[%d].id es obligatorio", i)
		}
		if !figureIDPattern.MatchString(id) {
			return fmt.Errorf("figuras[%d].id solo puede usar letras, números, guion y guion bajo", i)
		}
		if seen[id] {
			return fmt.Errorf("figuras[%d].id duplicado: %s", i, id)
		}
		seen[id] = true
		if strings.TrimSpace(f.Alt) == "" {
			return fmt.Errorf("figuras[%d].alt es obligatorio", i)
		}
		if strings.TrimSpace(f.FigureID) == "" && strings.TrimSpace(f.URL) == "" {
			return fmt.Errorf("figuras[%d] debe incluir figura_id o url", i)
		}
	}
	return nil
}

func (s *Store) normalizeExerciseFigures(figs []ExerciseFigure) ([]ExerciseFigure, string, error) {
	if err := validateExerciseFiguresBasic(figs); err != nil {
		return nil, "", err
	}
	out := make([]ExerciseFigure, 0, len(figs))
	for i, f := range figs {
		f.ID = strings.TrimSpace(f.ID)
		f.FigureID = strings.TrimSpace(f.FigureID)
		f.URL = strings.TrimSpace(f.URL)
		f.Alt = strings.TrimSpace(f.Alt)
		f.Caption = strings.TrimSpace(f.Caption)
		if f.FigureID != "" {
			fig, err := s.GetFigure(f.FigureID)
			if err != nil {
				if errors.Is(err, ErrFigureNotFound) {
					return nil, "", fmt.Errorf("figuras[%d].figura_id no existe: %s", i, f.FigureID)
				}
				return nil, "", err
			}
			f.URL = fig.URL()
		} else if !isHTTPURL(f.URL) {
			return nil, "", fmt.Errorf("figuras[%d].url debe ser http(s) o usar figura_id", i)
		}
		out = append(out, f)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, "", err
	}
	return out, string(raw), nil
}

func parseExerciseFigures(raw string) []ExerciseFigure {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return []ExerciseFigure{}
	}
	var figs []ExerciseFigure
	if err := json.Unmarshal([]byte(raw), &figs); err != nil || figs == nil {
		return []ExerciseFigure{}
	}
	return figs
}

func (s *Store) AddExerciseFigure(exerciseID string, figure ExerciseFigure) (*Exercise, error) {
	ex, err := s.GetExercise(exerciseID)
	if err != nil {
		return nil, err
	}
	next := append(append([]ExerciseFigure{}, ex.Figures...), figure)
	_, raw, err := s.normalizeExerciseFigures(next)
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(`UPDATE exercises SET figures_json=?, updated_at=? WHERE id=?`,
		raw, time.Now().UTC().Format(time.RFC3339), exerciseID); err != nil {
		return nil, err
	}
	return s.GetExercise(exerciseID)
}

func (s *Store) RemoveExerciseFigure(exerciseID, figureLocalID string) (*Exercise, error) {
	ex, err := s.GetExercise(exerciseID)
	if err != nil {
		return nil, err
	}
	next := make([]ExerciseFigure, 0, len(ex.Figures))
	found := false
	for _, f := range ex.Figures {
		if f.ID == figureLocalID {
			found = true
			continue
		}
		next = append(next, f)
	}
	if !found {
		return nil, errors.New("figura no encontrada en el ejercicio")
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(`UPDATE exercises SET figures_json=?, updated_at=? WHERE id=?`,
		string(raw), time.Now().UTC().Format(time.RFC3339), exerciseID); err != nil {
		return nil, err
	}
	return s.GetExercise(exerciseID)
}
