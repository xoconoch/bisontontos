package dump

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	_ "time/tzdata"

	"bisontontos/internal/store"
)

const (
	// MonterreyTZ es la zona horaria usada para el horario diario del dump.
	MonterreyTZ = "America/Monterrey"
	// DailyHour es la hora local (America/Monterrey) a la que se ejecuta el dump.
	DailyHour = 3
	// DailyInterval es el intervalo mínimo para el catch-up al arrancar.
	DailyInterval = 24 * time.Hour
)

var (
	ErrDisabled = errors.New("dump público deshabilitado: define DUMP_REPO y DUMP_TOKEN")
	ErrBusy     = errors.New("ya hay un dump en curso")
)

// Result describe el resultado de una subida del dump público.
type Result struct {
	Repo    string `json:"repo"`
	Branch  string `json:"rama"`
	Commit  string `json:"commit"`
	Files   int    `json:"archivos"`
	Figures int    `json:"figuras"`
	Bytes   int64  `json:"bytes"`
	Fecha   string `json:"fecha"`
}

// Service genera el dump público y lo sube a un repositorio de GitHub.
type Service struct {
	st          *store.Store
	cfg         Config
	now         func() time.Time
	mu          sync.Mutex
	maxAttempts int
}

// New crea el servicio de dump público.
func New(st *store.Store, cfg Config) *Service {
	svc := newService(st, cfg)
	svc.maxAttempts = 3
	return svc
}

// Enabled indica si el servicio está configurado.
func (s *Service) Enabled() bool {
	return s != nil && s.cfg.Enabled()
}

func retryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ge *githubError
	if errors.As(err, &ge) {
		return ge.Status == 429 || ge.Status >= 500
	}
	return true
}

// Run genera el snapshot y lo sube a GitHub. Si falla por un error transitorio
// reintenta con backoff exponencial.
func (s *Service) Run(ctx context.Context) (Result, error) {
	if !s.Enabled() {
		return Result{}, ErrDisabled
	}
	if !s.mu.TryLock() {
		return Result{}, ErrBusy
	}
	defer s.mu.Unlock()

	snap, err := BuildSnapshot(s.st.Reader(), s.st.FiguresDir)
	if err != nil {
		return Result{}, fmt.Errorf("generar dump: %w", err)
	}
	loc, err := time.LoadLocation(MonterreyTZ)
	if err != nil {
		loc = time.Local
	}
	now := s.now()
	message := "chore: dump público " + now.In(loc).Format("2006-01-02")

	attempts := s.maxAttempts
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		res, err := s.uploadSnapshot(ctx, snap, message)
		if err == nil {
			if err := s.st.SetDumpSuccess(s.now()); err != nil {
				return res, fmt.Errorf("guardar fecha del dump: %w", err)
			}
			return res, nil
		}
		lastErr = err
		if !retryable(err) || attempt == attempts-1 {
			break
		}
		delay := s.cfg.RetryBaseDelay << attempt
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return Result{}, ctx.Err()
		case <-timer.C:
		}
	}
	return Result{}, lastErr
}

func nextScheduled(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	candidate := time.Date(local.Year(), local.Month(), local.Day(), DailyHour, 0, 0, 0, loc)
	if !candidate.After(local) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate
}

func initialWait(now time.Time, lastSuccess time.Time, loc *time.Location) time.Duration {
	if lastSuccess.IsZero() || now.Sub(lastSuccess) >= DailyInterval {
		return 0
	}
	return nextScheduled(now, loc).Sub(now)
}

// RunLoop ejecuta el dump diariamente a las 03:00 America/Monterrey. Al
// arrancar hace catch-up si nunca se ha subido o si pasaron más de 24 horas
// desde el último éxito. Los errores se reportan con logf y no detienen el loop.
func (s *Service) RunLoop(ctx context.Context, logf func(format string, args ...any)) {
	if !s.Enabled() {
		return
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	loc, err := time.LoadLocation(MonterreyTZ)
	if err != nil {
		loc = time.Local
	}
	last, err := s.st.LastDumpSuccess()
	if err != nil {
		logf("dump público: no se pudo leer la fecha del último dump: %v", err)
	}
	wait := initialWait(s.now(), last, loc)
	for {
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		res, err := s.Run(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logf("dump público falló: %v", err)
		} else {
			logf("dump público subido a %s (%s): commit %s, %d archivos, %d figuras", res.Repo, res.Branch, res.Commit, res.Files, res.Figures)
		}
		now := s.now()
		wait = nextScheduled(now, loc).Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
	}
}
