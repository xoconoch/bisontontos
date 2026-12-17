package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bisontontos/internal/api"
	"bisontontos/internal/embedder"
	"bisontontos/internal/importer"
	"bisontontos/internal/store"
	"bisontontos/internal/totp"
)

//go:embed all:web/build
var embeddedWeb embed.FS

// version se puede sobrescribir en compilación con -ldflags "-X main.version=...".
var version = "1.0.0"

func main() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	showVersion := flag.Bool("version", false, "mostrar la versión y salir")
	dbPath := flag.String("db", envOr("DB_PATH", "./data/bisontontos.db"), "ruta de la base sqlite")
	port := flag.String("port", envOr("PORT", "8080"), "puerto http")
	importMP := flag.Bool("import-misprofesores", false, "importar resenas de MisProfesores y salir")
	importMPLimit := flag.Int("limit", 0, "limite de profesores a importar (0 = todos)")
	importMPOnlyVerified := flag.Bool("only-verified", false, "con -import-misprofesores, importar solo profesores verificados")
	importHor := flag.String("import-horarios", "", "URL o ruta local del PDF de horarios a importar y salir")
	horSemester := flag.String("semester", "", "etiqueta de semestre para la importacion de horarios")
	horApply := flag.Bool("apply", false, "aplicar cambios de la importacion de horarios")
	horActivate := flag.Bool("activate", false, "marcar el semestre importado como activo en aulas libres")
	totpSetup := flag.Bool("totp-setup", false, "generar un secreto TOTP nuevo y mostrar la URI otpauth para el autenticador")
	totpURI := flag.Bool("totp-uri", false, "mostrar la URI otpauth del ADMIN_TOTP_SECRET actual")
	tokenCreate := flag.String("token-create", "", "crear un token de API con este nombre y salir")
	tokenScopes := flag.String("token-scopes", "ejercicios:escribir", "scopes separados por espacio para -token-create")
	tokenList := flag.Bool("token-list", false, "listar tokens de API y salir")
	tokenRevoke := flag.Int64("token-revoke", 0, "revocar el token de API con este id y salir")
	flag.Parse()

	if *showVersion {
		fmt.Printf("bisontontos v%s\n", version)
		return
	}

	if *totpSetup {
		secret, err := totp.GenerateSecret()
		if err != nil {
			log.Fatalf("no se pudo generar el secreto TOTP: %v", err)
		}
		fmt.Printf("ADMIN_TOTP_SECRET=%s\n", secret)
		fmt.Printf("URI=%s\n", totp.URI(envOr("ADMIN_TOTP_ISSUER", "Bisontontos"), envOr("ADMIN_TOTP_ACCOUNT", "admin"), secret))
		return
	}
	if *totpURI {
		secret := totp.NormalizeSecret(os.Getenv("ADMIN_TOTP_SECRET"))
		if err := totp.ValidateSecret(secret); err != nil {
			log.Fatalf("ADMIN_TOTP_SECRET inválido: %v", err)
		}
		fmt.Printf("URI=%s\n", totp.URI(envOr("ADMIN_TOTP_ISSUER", "Bisontontos"), envOr("ADMIN_TOTP_ACCOUNT", "admin"), secret))
		return
	}

	if dir := filepath.Dir(*dbPath); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.DB.Close()

	if *tokenCreate != "" {
		plain, tok, err := st.CreateAPIToken(*tokenCreate, *tokenScopes)
		if err != nil {
			log.Fatalf("no se pudo crear el token: %v", err)
		}
		fmt.Printf("id=%d name=%q scopes=%q\n", tok.ID, tok.Name, tok.Scopes)
		fmt.Printf("token=%s\n", plain)
		fmt.Println("Guarda este token: no se volverá a mostrar.")
		return
	}
	if *tokenList {
		tokens, err := st.ListAPITokens()
		if err != nil {
			log.Fatalf("no se pudieron listar los tokens: %v", err)
		}
		for _, t := range tokens {
			status := "activo"
			if t.RevokedAt != "" {
				status = "revocado " + t.RevokedAt
			}
			fmt.Printf("%d\t%s\t%s\t%s\t%s\n", t.ID, t.Name, t.Scopes, status, t.CreatedAt)
		}
		return
	}
	if *tokenRevoke > 0 {
		if err := st.RevokeAPIToken(*tokenRevoke); err != nil {
			log.Fatalf("no se pudo revocar el token: %v", err)
		}
		fmt.Printf("token %d revocado\n", *tokenRevoke)
		return
	}

	if *importMP {
		client := importer.NewSafeHTTPClient(45 * time.Second)
		sum, err := importer.ImportMisProfesores(context.Background(), client, st, *importMPLimit, *importMPOnlyVerified, func(done, total int, msg string) {
			if done%10 == 0 || done == total {
				fmt.Printf("[%d/%d] %s\n", done, total, msg)
			}
		})
		if err != nil {
			log.Fatalf("error importando MisProfesores: %v", err)
		}
		fmt.Printf("profesores %d, resenas nuevas %d, omitidas %d, nuevos %d, vinculados %d, pendientes %d, no verificados omitidos %d, errores %d\n",
			sum.Processed, sum.ReviewsImported, sum.ReviewsSkipped, sum.NewProfessors, sum.LinkedOfficial, sum.PendingLinks, sum.SkippedUnverified, sum.Errors)
		return
	}

	if *importHor != "" {
		var data []byte
		if strings.HasPrefix(*importHor, "http://") || strings.HasPrefix(*importHor, "https://") {
			client := importer.NewSafeHTTPClient(45 * time.Second)
			data, err = importer.FetchHorariosPDF(context.Background(), client, *importHor, importer.ImportAllowedHostsFromEnv())
			if err != nil {
				log.Fatalf("no se pudo descargar el PDF: %v", err)
			}
		} else {
			data, err = os.ReadFile(*importHor)
			if err != nil {
				log.Fatalf("no se pudo leer el PDF: %v", err)
			}
		}
		rows, err := importer.ParseHorariosPDF(data)
		if err != nil {
			log.Fatalf("error leyendo PDF: %v", err)
		}
		sourceURL := ""
		if strings.HasPrefix(*importHor, "http://") || strings.HasPrefix(*importHor, "https://") {
			sourceURL = *importHor
		}
		res, err := importer.ImportHorarios(st, rows, importer.ImportOptions{
			Semester: *horSemester, Apply: *horApply, SourceURL: sourceURL, Activate: *horActivate,
		})
		if err != nil {
			log.Fatalf("error importando horarios: %v", err)
		}
		fmt.Printf("semestre %s, clases %d, profesores %d, nuevos %d, vinculados %d, sesiones %d, aulas %d, advertencias %d, aplicado %v, activo %v\n",
			res.Semester, res.Rows, len(res.Teachers), len(res.NewTeachers), len(res.LinkedTeachers), res.Sessions, len(res.Rooms), len(res.Warnings), res.Applied, res.Activated)
		if len(res.Warnings) > 0 {
			for _, w := range res.Warnings {
				fmt.Printf("advertencia: %s\n", w)
			}
		}
		return
	}

	srv, err := api.NewServer(st)
	if err != nil {
		log.Fatalf("configuración inválida: %v", err)
	}
	srv.Version = version
	go embedder.NewWorker(st, srv.ML).Run(context.Background())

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
	go func() {
		run := func() {
			if err := st.CleanupRetention(retentionDays); err != nil {
				log.Printf("limpieza de retención falló: %v", err)
			}
		}
		run()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()

	addr := ":" + *port
	log.Printf("Bisontontos v%s escuchando en http://localhost%s", version, addr)
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      300 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatal(err)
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
		var content fs.FS = embedded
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
					defer f.Close()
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
