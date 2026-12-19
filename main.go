package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"bisontontos/internal/api"
	"bisontontos/internal/embedder"
	"bisontontos/internal/store"
)

//go:embed all:web/build
var embeddedWeb embed.FS

// version se puede sobrescribir en compilación con -ldflags "-X main.version=...".
var version = "1.5.2"

const (
	retentionInitialDelay = 5 * time.Minute
	retentionInterval     = 24 * time.Hour
)

func main() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPath := envOr("DB_PATH", "./data/bisontontos.db")
	port := envOr("PORT", "8080")
	if dir := filepath.Dir(dbPath); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}

	srv, err := api.NewServer(st)
	if err != nil {
		_ = st.Close()
		log.Fatalf("configuración inválida: %v", err)
	}
	srv.Version = version
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		embedder.NewWorker(st, srv.ML).Run(ctx)
	}()

	apiHandler := srv.Routes()

	webFS, _ := fs.Sub(embeddedWeb, "web/build")
	staticHandler := spaHandler(webFS, os.Getenv("WEB_DIR"))

	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api" + r.URL.Path
		apiHandler.ServeHTTP(w, r)
	})))
	mux.Handle("/", staticHandler)

	retentionDays := 180
	if raw := strings.TrimSpace(os.Getenv("DATA_RETENTION_DAYS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			retentionDays = n
		}
	}
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		retentionCleanupLoop(ctx, st, retentionDays, retentionInitialDelay, retentionInterval)
	}()
	dumpDone := make(chan struct{})
	if srv.Dump != nil && srv.Dump.Enabled() {
		go func() {
			defer close(dumpDone)
			srv.Dump.RunLoop(ctx, log.Printf)
		}()
	} else {
		close(dumpDone)
	}

	addr := ":" + port
	log.Printf("Bisontontos v%s escuchando en http://localhost%s", version, addr)
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      300 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- httpSrv.ListenAndServe() }()

	var serveErr error
	select {
	case serveErr = <-serveErrCh:
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("apagado del servidor: %v", err)
			_ = httpSrv.Close()
		}
		cancel()
	}
	stop()
	<-workerDone
	<-cleanupDone
	<-dumpDone
	if err := st.Close(); err != nil {
		log.Printf("error al cerrar la base de datos: %v", err)
	}
	if serveErr != nil {
		log.Fatal(serveErr)
	}
}

func retentionCleanupLoop(ctx context.Context, st *store.Store, days int, initialDelay, interval time.Duration) {
	timer := time.NewTimer(initialDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := st.CleanupRetention(days); err != nil {
				log.Printf("limpieza de retención falló: %v", err)
			}
			timer.Reset(interval)
		}
	}
}

func requestIsHTTPS(r *http.Request) bool {
	return r.TLS != nil ||
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") ||
		strings.EqualFold(r.Header.Get("X-Forwarded-Protocol"), "https")
}

type nonceContextKey struct{}

func nonceFromContext(ctx context.Context) string {
	v, _ := ctx.Value(nonceContextKey{}).(string)
	return v
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonceBytes := make([]byte, 16)
		_, _ = rand.Read(nonceBytes)
		nonce := base64.StdEncoding.EncodeToString(nonceBytes)
		csp := "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; " +
			"script-src 'self' 'nonce-" + nonce + "' https://challenges.cloudflare.com; " +
			"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self'; " +
			"connect-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com; " +
			"worker-src 'self'; manifest-src 'self'"
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("X-Permitted-Cross-Domain-Policies", "none")
		if requestIsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if _, err := r.Cookie("csrf_token"); err != nil {
			tokenBytes := make([]byte, 32)
			_, _ = rand.Read(tokenBytes)
			http.SetCookie(w, &http.Cookie{
				Name:     "csrf_token",
				Value:    base64.RawURLEncoding.EncodeToString(tokenBytes),
				Path:     "/",
				SameSite: http.SameSiteLaxMode,
				Secure:   requestIsHTTPS(r),
				MaxAge:   12 * 60 * 60,
			})
		}
		ctx := context.WithValue(r.Context(), nonceContextKey{}, nonce)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

var scriptTagRe = regexp.MustCompile(`(?i)<script(?:\s[^>]*)?>`)

func injectNonce(html, nonce string) string {
	if nonce == "" {
		return html
	}
	locs := scriptTagRe.FindAllStringIndex(html, -1)
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range locs {
		tag := html[loc[0]:loc[1]]
		lower := strings.ToLower(tag)
		if strings.Contains(lower, "src=") || strings.Contains(lower, "nonce=") {
			continue
		}
		b.WriteString(html[last:loc[0]])
		b.WriteString(tag[:len(tag)-1])
		b.WriteString(` nonce="` + nonce + `">`)
		last = loc[1]
		changed = true
	}
	if !changed {
		return html
	}
	b.WriteString(html[last:])
	return b.String()
}

func spaHandler(embedded fs.FS, liveDir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		rel := strings.TrimPrefix(clean, "/")
		content := embedded
		var ok bool
		if liveDir != "" {
			if st, err := os.Stat(liveDir); err == nil && st.IsDir() {
				content = os.DirFS(liveDir)
			}
		}
		if rel == "" {
			rel = "index.html"
		}
		if rel != "index.html" {
			if info, err := fs.Stat(content, rel); err == nil && !info.IsDir() {
				f, err := content.Open(rel)
				if err == nil {
					defer func() { _ = f.Close() }()
					if rel == "sw.js" || rel == "manifest.webmanifest" {
						w.Header().Set("Cache-Control", "no-cache")
					}
					if rs, ok := f.(io.ReadSeeker); ok {
						http.ServeContent(w, r, rel, info.ModTime(), rs)
						return
					}
				}
			}
		}
		_ = ok
		index, err := fs.ReadFile(content, "index.html")
		if err != nil {
			http.Error(w, "frontend no compilado", 500)
			return
		}
		html := injectNonce(string(index), nonceFromContext(r.Context()))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = io.WriteString(w, html)
	})
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
