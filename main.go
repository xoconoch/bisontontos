package main

import (
	"context"
	"embed"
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
	"strings"
	"time"

	"bisontontos/internal/api"
	"bisontontos/internal/importer"
	"bisontontos/internal/store"
)

//go:embed all:web/build
var embeddedWeb embed.FS

func main() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	dbPath := flag.String("db", envOr("DB_PATH", "./data/bisontontos.db"), "ruta de la base sqlite")
	port := flag.String("port", envOr("PORT", "8080"), "puerto http")
	importMP := flag.Bool("import-misprofesores", false, "importar resenas de MisProfesores y salir")
	importMPLimit := flag.Int("limit", 0, "limite de profesores a importar (0 = todos)")
	importMPOnlyVerified := flag.Bool("only-verified", false, "con -import-misprofesores, importar solo profesores verificados")
	importHor := flag.String("import-horarios", "", "URL o ruta local del PDF de horarios a importar y salir")
	horSemester := flag.String("semester", "", "etiqueta de semestre para la importacion de horarios")
	horApply := flag.Bool("apply", false, "aplicar cambios de la importacion de horarios")
	horActivate := flag.Bool("activate", false, "marcar el semestre importado como activo en aulas libres")
	flag.Parse()

	if dir := filepath.Dir(*dbPath); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	defer st.DB.Close()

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
	apiHandler := srv.Routes()

	webFS, _ := fs.Sub(embeddedWeb, "web/build")
	staticHandler := spaHandler(webFS, os.Getenv("WEB_DIR"))

	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api" + r.URL.Path
		apiHandler.ServeHTTP(w, r)
	})))
	mux.Handle("/", staticHandler)

	addr := ":" + *port
	log.Printf("Bisontontos escuchando en http://localhost%s", addr)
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

func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self' 'unsafe-inline' https://challenges.cloudflare.com; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self'; connect-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com; worker-src 'self'; manifest-src 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if requestIsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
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
		if info, err := fs.Stat(content, rel); err == nil && !info.IsDir() {
			f, err := content.Open(rel)
			if err == nil {
				defer f.Close()
				if rel == "sw.js" || rel == "index.html" || rel == "manifest.webmanifest" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if rs, ok := f.(io.ReadSeeker); ok {
					http.ServeContent(w, r, rel, info.ModTime(), rs)
					return
				}
			}
		}
		_ = ok
		index, err := fs.ReadFile(content, "index.html")
		if err != nil {
			http.Error(w, "frontend no compilado", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
