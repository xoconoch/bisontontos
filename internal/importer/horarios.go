package importer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"bisontontos/internal/store"

	"github.com/ledongthuc/pdf"
)

type HorarioRow struct {
	Code     string `json:"code"`
	Subject  string `json:"subject"`
	Modality string `json:"modality"`
	Teacher  string `json:"teacher"`
	Schedule string `json:"schedule"`
	Freq     string `json:"freq"`
	Group    string `json:"group"`
	Room     string `json:"room"`
	SemNum   string `json:"sem_num"`
	Section  string `json:"section"`
}

type HorariosResult struct {
	Semester       string   `json:"semester"`
	Rows           int      `json:"rows"`
	Teachers       []string `json:"teachers"`
	NewTeachers    []string `json:"new_teachers"`
	LinkedTeachers []string `json:"linked_teachers"`
	Courses        int      `json:"courses"`
	Applied        bool     `json:"applied"`
}

var (
	schedRe = regexp.MustCompile(`^\d{1,2}:\d{2}\s*-\s*\d{1,2}:\d{2}$`)
	code3Re = regexp.MustCompile(`^\d{3}$`)
)

func ExtractPDFText(data []byte) ([]string, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var lines []string
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		for _, ln := range strings.Split(text, "\n") {
			ln = strings.TrimSpace(strings.ReplaceAll(ln, "\u00a0", " "))
			if ln != "" {
				lines = append(lines, ln)
			}
		}
	}
	return lines, nil
}

func cleanTeacher(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.LastIndex(s, ","); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.Join(strings.Fields(s), " ")
	return titleCaseSpanish(strings.ToLower(s))
}

func titleCaseSpanish(s string) string {
	small := map[string]bool{"de": true, "del": true, "la": true, "las": true, "los": true, "y": true, "e": true, "da": true, "di": true, "van": true, "von": true}
	words := strings.Fields(s)
	for i, w := range words {
		rs := []rune(w)
		if len(rs) == 0 {
			continue
		}
		if i > 0 && small[w] {
			continue
		}
		if unicode.IsLetter(rs[0]) {
			rs[0] = unicode.ToUpper(rs[0])
		}
		words[i] = string(rs)
	}
	return strings.Join(words, " ")
}

func ParseHorariosPDF(data []byte) ([]HorarioRow, error) {
	lines, err := ExtractPDFText(data)
	if err != nil {
		return nil, err
	}
	var rows []HorarioRow
	section := ""
	for i := 0; i < len(lines); i++ {
		up := strings.ToUpper(lines[i])
		if strings.Contains(up, "SEMESTRE") && !strings.Contains(up, "CVE") {
			section = lines[i]
			continue
		}
		if i+9 >= len(lines) {
			continue
		}
		if !code3Re.MatchString(lines[i]) || !code3Re.MatchString(lines[i+1]) {
			continue
		}
		if !schedRe.MatchString(lines[i+5]) {
			continue
		}
		if !strings.Contains(lines[i+4], ",") {
			continue
		}
		teacher := cleanTeacher(lines[i+4])
		if teacher == "" {
			continue
		}
		row := HorarioRow{
			Code:     lines[i] + lines[i+1],
			Subject:  strings.Join(strings.Fields(lines[i+2]), " "),
			Modality: strings.Join(strings.Fields(lines[i+3]), " "),
			Teacher:  teacher,
			Schedule: strings.ReplaceAll(lines[i+5], " ", ""),
			Freq:     lines[i+6],
			Group:    lines[i+7],
			Room:     lines[i+8],
			SemNum:   lines[i+9],
			Section:  section,
		}
		rows = append(rows, row)
		i += 9
	}
	return rows, nil
}

func ImportHorarios(st *store.Store, rows []HorarioRow, semester string, apply bool) (*HorariosResult, error) {
	if semester == "" {
		semester = "Actual"
	}
	res := &HorariosResult{Semester: semester, Rows: len(rows), Applied: apply, Teachers: []string{}, NewTeachers: []string{}, LinkedTeachers: []string{}}
	seenTeacher := map[string]bool{}
	teacherNames := map[string]string{}
	coursesByTeacher := map[string][]store.Course{}
	for _, r := range rows {
		key := store.NormalizeName(r.Teacher)
		if key == "" {
			continue
		}
		if !seenTeacher[key] {
			seenTeacher[key] = true
			teacherNames[key] = r.Teacher
		}
		coursesByTeacher[key] = append(coursesByTeacher[key], store.Course{
			Subject:   r.Subject,
			GroupName: r.Group,
			Semester:  semester,
			Schedule:  r.Schedule + " " + r.Freq,
			Modality:  r.Modality,
		})
	}
	var keys []string
	for k := range teacherNames {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	existing, err := st.FindAllProfessorsLight()
	if err != nil {
		return nil, err
	}
	byNorm := map[string][]store.Professor{}
	for _, p := range existing {
		byNorm[p.NormalizedName] = append(byNorm[p.NormalizedName], p)
	}
	for _, key := range keys {
		name := teacherNames[key]
		res.Teachers = append(res.Teachers, name)
		courses := dedupeCourses(coursesByTeacher[key])
		res.Courses += len(courses)
		matches := byNorm[key]
		var target *store.Professor
		for i := range matches {
			if matches[i].Verified {
				target = &matches[i]
				break
			}
		}
		if target == nil && len(matches) > 0 {
			target = &matches[0]
			// Reuse existing unverified teacher (from MisProfesores or user submission).
			if target.Origin == "misprofesores" || target.Origin == "user" {
				res.LinkedTeachers = append(res.LinkedTeachers, name)
			}
			if apply {
				if err := st.MarkProfessorVerified(target.ID, ""); err != nil {
					return nil, err
				}
			}
		}
		if target == nil {
			res.NewTeachers = append(res.NewTeachers, name)
			if apply {
				slug := uniqueSlug(st, store.Slugify(name), "")
				p, err := st.CreateProfessor(name, "", "official", "", slug, true)
				if err != nil {
					return nil, err
				}
				target = p
			}
		}
		if apply && target != nil {
			if err := st.ReplaceCoursesForSemester(target.ID, semester, courses); err != nil {
				return nil, err
			}
		}
	}
	return res, nil
}

func dedupeCourses(in []store.Course) []store.Course {
	seen := map[string]bool{}
	var out []store.Course
	for _, c := range in {
		k := strings.ToLower(c.Subject + "|" + c.GroupName + "|" + c.Schedule + "|" + c.Modality)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	return out
}

func uniqueSlug(st *store.Store, base, suffix string) string {
	slug := base
	if suffix != "" {
		slug = base + "-" + suffix
	}
	if _, err := st.GetProfessorBySlug(slug); err != nil {
		return slug
	}
	for i := 2; i < 10000; i++ {
		cand := fmt.Sprintf("%s-%d", slug, i)
		if _, err := st.GetProfessorBySlug(cand); err != nil {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d", slug, len(slug))
}

func ReadAllLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max))
	if err != nil {
		return nil, err
	}
	return data, nil
}

var hrefPDFRe = regexp.MustCompile(`(?i)href=["']([^"']+\.pdf[^"']*)["']`)

func FetchHorariosPDF(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	fetch := func(u string) ([]byte, string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 Bisontontos/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, "", fmt.Errorf("no se pudo descargar (HTTP %d)", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
		if err != nil {
			return nil, "", err
		}
		return data, resp.Header.Get("Content-Type"), nil
	}
	data, _, err := fetch(rawURL)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte("%PDF")) {
		return data, nil
	}
	// The URL may be an aviso page that links to the PDF.
	base, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("url inválida")
	}
	matches := hrefPDFRe.FindAllSubmatch(data, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("el archivo no parece ser un PDF y la pagina no enlaza ningun PDF")
	}
	var links []string
	for _, m := range matches {
		links = append(links, strings.ReplaceAll(string(m[1]), "&amp;", "&"))
	}
	// Prefer the horarios PDF over other PDFs linked in the page (like the privacy notice).
	sort.SliceStable(links, func(i, j int) bool {
		li := strings.ToLower(links[i])
		lj := strings.ToLower(links[j])
		return strings.Contains(li, "horario") && !strings.Contains(lj, "horario")
	})
	var lastErr error
	for _, link := range links {
		next, err := base.Parse(link)
		if err != nil {
			lastErr = err
			continue
		}
		pdfData, _, err := fetch(next.String())
		if err != nil {
			lastErr = err
			continue
		}
		if !bytes.HasPrefix(pdfData, []byte("%PDF")) {
			lastErr = fmt.Errorf("el enlace encontrado no es un PDF")
			continue
		}
		if _, err := ParseHorariosPDF(pdfData); err != nil {
			lastErr = err
			continue
		}
		return pdfData, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("no se encontro un PDF de horarios valido")
}
