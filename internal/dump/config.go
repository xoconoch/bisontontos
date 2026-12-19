package dump

import (
	"net/http"
	"os"
	"strings"
	"time"

	"bisontontos/internal/store"
)

// Config contiene la configuración del dump público a GitHub.
type Config struct {
	Repo           string
	Token          string
	Branch         string
	APIBaseURL     string
	HTTPClient     *http.Client
	RetryBaseDelay time.Duration
}

// ConfigFromEnv lee DUMP_REPO y DUMP_TOKEN (y opcionalmente DUMP_BRANCH).
// El dump solo se habilita cuando ambas variables obligatorias están definidas.
func ConfigFromEnv() Config {
	return Config{
		Repo:   strings.TrimSpace(os.Getenv("DUMP_REPO")),
		Token:  strings.TrimSpace(os.Getenv("DUMP_TOKEN")),
		Branch: strings.TrimSpace(os.Getenv("DUMP_BRANCH")),
	}
}

// Enabled indica si el dump está configurado.
func (c Config) Enabled() bool {
	return c.Repo != "" && c.Token != ""
}

func (c Config) normalized() Config {
	c.Repo = strings.TrimSpace(c.Repo)
	c.Repo = strings.TrimPrefix(c.Repo, "https://github.com/")
	c.Repo = strings.TrimPrefix(c.Repo, "http://github.com/")
	c.Repo = strings.Trim(c.Repo, "/")
	c.Token = strings.TrimSpace(c.Token)
	c.Branch = strings.TrimSpace(c.Branch)
	if c.Branch == "" {
		c.Branch = "main"
	}
	c.APIBaseURL = strings.TrimRight(strings.TrimSpace(c.APIBaseURL), "/")
	if c.APIBaseURL == "" {
		c.APIBaseURL = "https://api.github.com"
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if c.RetryBaseDelay <= 0 {
		c.RetryBaseDelay = 5 * time.Second
	}
	return c
}

func newService(st *store.Store, cfg Config) *Service {
	cfg = cfg.normalized()
	return &Service{st: st, cfg: cfg, now: time.Now}
}
