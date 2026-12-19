package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"bisontontos/internal/store"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/unicode/norm"
)

const mpBase = "https://www.misprofesores.com"

type MPTeacher struct {
	ID         string `json:"i"`
	Name       string `json:"n"`
	LastName   string `json:"a"`
	Department string `json:"d"`
	RatingCnt  string `json:"m"`
	Average    string `json:"c"`
}

func (t MPTeacher) FullName() string {
	return strings.TrimSpace(t.Name + " " + t.LastName)
}

type MPReview struct {
	SourceID       string
	Date           string
	Rating         *int
	Difficulty     *int
	WouldTakeAgain *int
	Comment        string
	Subject        string
	Period         string
	Tags           []string
	Raw            map[string]any
	SourceURL      string
}

var dataSetRe = regexp.MustCompile(`(?s)var\s+dataSet\s*=\s*(\[.*?\]);`)

func FetchMisProfesoresList(ctx context.Context, client *http.Client) ([]MPTeacher, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mpBase+"/escuelas/UANL-FCFM_2263", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Bisontontos/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	m := dataSetRe.FindSubmatch(body)
	if len(m) < 2 {
		return nil, fmt.Errorf("no se encontro dataSet en MisProfesores")
	}
	var raw []map[string]string
	if err := json.Unmarshal(m[1], &raw); err != nil {
		return nil, err
	}
	out := make([]MPTeacher, 0, len(raw))
	for _, r := range raw {
		out = append(out, MPTeacher{
			ID:         strings.TrimSpace(r["i"]),
			Name:       strings.TrimSpace(r["n"]),
			LastName:   strings.TrimSpace(r["a"]),
			Department: strings.TrimSpace(r["d"]),
			RatingCnt:  strings.TrimSpace(r["m"]),
			Average:    strings.TrimSpace(r["c"]),
		})
	}
	return out, nil
}

func stripAccents(s string) string {
	t := norm.NFD.String(s)
	var b strings.Builder
	for _, r := range t {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func mpSlug(name string) string {
	s := stripAccents(name)
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func MPProfileURL(t MPTeacher) string {
	return mpBase + "/profesores/" + mpSlug(t.FullName()) + "_" + t.ID
}

func fetchHTML(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Bisontontos/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("http %d en %s", resp.StatusCode, url)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

var (
	dateRe      = regexp.MustCompile(`(\d{1,2})/([A-Za-z]{3})/(\d{4})`)
	commentID   = regexp.MustCompile(`Reportar-Comentario_(\d+)`)
	takeAgain   = regexp.MustCompile(`(?s)Would Take Again:.*?<span class="response">\s*(Yes|No)\s*</span>`)
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
)

var monthES = map[string]time.Month{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

func parseMPDate(s string) string {
	s = strings.TrimSpace(s)
	m := dateRe.FindStringSubmatch(s)
	if len(m) != 4 {
		return time.Now().UTC().Format(time.RFC3339)
	}
	day, _ := strconv.Atoi(m[1])
	mon := monthES[strings.ToLower(m[2][:3])]
	year, _ := strconv.Atoi(m[3])
	if mon == 0 {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return time.Date(year, mon, day, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

func parseScoreFloat(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func ParseMPReviewsHTML(html string, pageURL string) []MPReview {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var out []MPReview
	doc.Find("table.tftable tr").Each(func(_ int, tr *goquery.Selection) {
		ratingTd := tr.Find("td.rating")
		if ratingTd.Length() == 0 {
			return
		}
		commentTd := tr.Find("td.comments")
		comment := strings.Join(strings.Fields(commentTd.Find("p.commentsParagraph").First().Text()), " ")
		if comment == "" {
			return
		}
		sourceID := ""
		if href, ok := commentTd.Find("a.report").Attr("href"); ok {
			if m := commentID.FindStringSubmatch(href); len(m) == 2 {
				sourceID = m[1]
			}
		}
		if sourceID == "" {
			if id, ok := tr.Find(".votar_icon").First().Attr("data-calid"); ok {
				sourceID = strings.TrimSpace(id)
			}
		}
		if sourceID == "" {
			return
		}
		date := parseMPDate(ratingTd.Find(".date").First().Text())
		var quality, ease *float64
		ratingTd.Find(".break").Each(func(_ int, br *goquery.Selection) {
			desc := strings.ToLower(br.Find(".descriptor").Text())
			scoreTxt := br.Find(".score").Text()
			if v, ok := parseScoreFloat(scoreTxt); ok {
				if strings.Contains(desc, "calidad") {
					quality = &v
				} else if strings.Contains(desc, "facilidad") {
					ease = &v
				}
			}
		})
		var rating *int
		if quality != nil {
			r := int(math.Round(*quality))
			if r < 1 {
				r = 1
			}
			if r > 10 {
				r = 10
			}
			rating = &r
		}
		var difficulty *int
		if ease != nil {
			d := int(math.Round((10-*ease)/2)) + 1
			if d < 1 {
				d = 1
			}
			if d > 5 {
				d = 5
			}
			difficulty = &d
		}
		classTd := tr.Find("td.class")
		subject := strings.Join(strings.Fields(classTd.Find("span.name .response").First().Text()), " ")
		if subject == "" {
			subject = strings.Join(strings.Fields(classTd.Find("span.name").First().Text()), " ")
		}
		attendance := strings.Join(strings.Fields(classTd.Find("span.attendance .response").First().Text()), " ")
		grade := strings.Join(strings.Fields(classTd.Find("span.grade .response").First().Text()), " ")
		interest := ""
		classTd.Find("span.grade").Each(func(_ int, s *goquery.Selection) {
			if strings.Contains(strings.ToLower(s.Text()), "interes") || strings.Contains(strings.ToLower(s.Text()), "interés") {
				interest = strings.Join(strings.Fields(s.Find(".response").Text()), " ")
			}
		})
		var tags []string
		commentTd.Find(".tagbox span").Each(func(_ int, s *goquery.Selection) {
			t := strings.TrimSpace(s.Text())
			if t != "" {
				tags = append(tags, t)
			}
		})
		var take *int
		// MisProfesores deja comentado el bloque "Would Take Again" con un valor
		// por defecto de "No"; ignóralo y usa la etiqueta real de la reseña.
		rowHTML, _ := tr.Html()
		rowHTML = htmlComment.ReplaceAllString(rowHTML, "")
		if m := takeAgain.FindStringSubmatch(rowHTML); len(m) == 2 {
			v := 0
			if m[1] == "Yes" {
				v = 1
			}
			take = &v
		}
		if take == nil {
			take = takeAgainFromTags(tags)
		}
		raw := map[string]any{
			"source_id": sourceID, "date": date, "quality_raw": quality, "ease_raw": ease,
			"subject": subject, "attendance": attendance, "grade_received": grade,
			"interest": interest, "tags": tags, "comment": comment, "url": pageURL,
			"would_take_again": take,
		}
		out = append(out, MPReview{
			SourceID: sourceID, Date: date, Rating: rating, Difficulty: difficulty,
			WouldTakeAgain: take, Comment: comment, Subject: subject, Tags: tags,
			Raw: raw, SourceURL: pageURL,
		})
	})
	return out
}

// takeAgainFromTags infers "would take again" from MisProfesores review tags.
// Returns nil when the review has no explicit signal either way.
func takeAgainFromTags(tags []string) *int {
	negative := false
	for _, tag := range tags {
		t := strings.ToLower(stripAccents(strings.TrimSpace(tag)))
		if strings.Contains(t, "no ") && strings.Contains(t, "tomar") && strings.Contains(t, "otra vez") {
			negative = true
			continue
		}
		if strings.Contains(t, "tomar") && strings.Contains(t, "otra vez") {
			v := 1
			return &v
		}
	}
	if negative {
		v := 0
		return &v
	}
	return nil
}

func ScrapeMPProfile(ctx context.Context, client *http.Client, t MPTeacher) ([]MPReview, string, error) {
	base := MPProfileURL(t)
	var all []MPReview
	seen := map[string]bool{}
	for page := 1; page <= 80; page++ {
		url := base
		if page > 1 {
			url = fmt.Sprintf("%s?pag=%d", base, page)
		}
		html, err := fetchHTML(ctx, client, url)
		if err != nil {
			if page == 1 {
				return nil, base, err
			}
			break
		}
		items := ParseMPReviewsHTML(html, url)
		added := 0
		for _, r := range items {
			if !seen[r.SourceID] {
				seen[r.SourceID] = true
				all = append(all, r)
				added++
			}
		}
		if added == 0 {
			break
		}
	}
	return all, base, nil
}

type MPImportSummary struct {
	TotalTeachers     int `json:"total_teachers"`
	Processed         int `json:"processed"`
	ReviewsImported   int `json:"reviews_imported"`
	ReviewsSkipped    int `json:"reviews_skipped"`
	NewProfessors     int `json:"new_professors"`
	LinkedOfficial    int `json:"linked_official"`
	PendingLinks      int `json:"pending_links"`
	SkippedUnverified int `json:"skipped_unverified"`
	Errors            int `json:"errors"`
}

// matchesVerifiedProfessor reports whether a MisProfesores teacher corresponds
// to a verified professor in the store (linked by source ID or unique exact name).
func matchesVerifiedProfessor(st *store.Store, t MPTeacher, all []store.Professor) bool {
	if p, err := st.ProfessorByMisProfesoresID(t.ID); err == nil {
		return p.Verified
	}
	norm := store.NormalizeName(t.FullName())
	var exact *store.Professor
	count := 0
	for i := range all {
		if all[i].NormalizedName == norm {
			count++
			exact = &all[i]
		}
	}
	return count == 1 && exact.Verified
}

func ImportMisProfesores(ctx context.Context, client *http.Client, st *store.Store, limit int, onlyVerified bool, progress func(done, total int, msg string)) (*MPImportSummary, error) {
	list, err := FetchMisProfesoresList(ctx, client)
	if err != nil {
		return nil, err
	}
	allProfs, _ := st.FindAllProfessorsLight()
	sum := &MPImportSummary{}
	if onlyVerified {
		filtered := make([]MPTeacher, 0, len(list))
		for _, t := range list {
			if matchesVerifiedProfessor(st, t, allProfs) {
				filtered = append(filtered, t)
			} else {
				sum.SkippedUnverified++
			}
		}
		list = filtered
	}
	if limit > 0 && limit < len(list) {
		list = list[:limit]
	}
	sum.TotalTeachers = len(list)
	for i, t := range list {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}
		if progress != nil {
			progress(i, len(list), t.FullName())
		}
		sum.Processed++
		p, err := resolveMPProfessor(st, t, &allProfs, sum)
		if err != nil {
			sum.Errors++
			continue
		}
		reviews, baseURL, err := ScrapeMPProfile(ctx, client, t)
		if err != nil {
			sum.Errors++
			continue
		}
		now := time.Now().UTC().Format(time.RFC3339)
		for _, r := range reviews {
			if st.ReviewExists("misprofesores", r.SourceID) {
				sum.ReviewsSkipped++
				continue
			}
			rawJSON, _ := json.Marshal(r.Raw)
			importedAt := now
			_, err := st.CreateReview(store.NewReview{
				ProfessorID:    p.ID,
				Source:         "misprofesores",
				SourceID:       r.SourceID,
				SourceURL:      r.SourceURL,
				Rating:         r.Rating,
				Difficulty:     r.Difficulty,
				WouldTakeAgain: r.WouldTakeAgain,
				Comment:        r.Comment,
				Subject:        r.Subject,
				Tags:           r.Tags,
				RawJSON:        string(rawJSON),
				Alias:          "Anónimo",
				CreatedAt:      r.Date,
				ImportedAt:     &importedAt,
				Status:         "visible",
			})
			if err != nil {
				if store.IsUniqueErr(err) {
					sum.ReviewsSkipped++
				} else {
					sum.Errors++
				}
				continue
			}
			sum.ReviewsImported++
		}
		_ = baseURL
	}
	if progress != nil {
		progress(len(list), len(list), "terminado")
	}
	return sum, nil
}

func resolveMPProfessor(st *store.Store, t MPTeacher, all *[]store.Professor, sum *MPImportSummary) (*store.Professor, error) {
	if p, err := st.ProfessorByMisProfesoresID(t.ID); err == nil {
		return p, nil
	}
	name := t.FullName()
	norm := store.NormalizeName(name)
	var exact []store.Professor
	for _, p := range *all {
		if p.NormalizedName == norm {
			exact = append(exact, p)
		}
	}
	if len(exact) == 1 {
		p := exact[0]
		if err := st.SetMisProfesoresID(p.ID, t.ID); err != nil {
			return nil, err
		}
		_ = st.UpdateDepartmentIfEmpty(p.ID, cleanDepartment(t.Department))
		if p.Verified {
			sum.LinkedOfficial++
		}
		if updated, err := st.GetProfessorByID(p.ID); err == nil {
			p = *updated
			for i := range *all {
				if (*all)[i].ID == p.ID {
					(*all)[i] = p
					break
				}
			}
		}
		return &p, nil
	}
	slug := uniqueSlug(st, store.Slugify(name), t.ID)
	p, err := st.CreateProfessor(name, cleanDepartment(t.Department), "misprofesores", t.ID, slug, false)
	if err != nil {
		if store.IsUniqueErr(err) {
			if existing, e := st.ProfessorByMisProfesoresID(t.ID); e == nil {
				return existing, nil
			}
		}
		return nil, err
	}
	sum.NewProfessors++
	*all = append(*all, *p)
	pid := p.ID
	if len(exact) > 1 {
		for _, cand := range exact {
			cid := cand.ID
			_ = st.AddPendingLink(t.ID, name, &pid, 1.0, "varios candidatos con el mismo nombre: "+cand.Name)
			_ = cid
			sum.PendingLinks++
		}
	} else {
		var best *store.Professor
		bestScore := 0.0
		for i := range *all {
			cand := (*all)[i]
			if cand.ID == p.ID || !cand.Verified {
				continue
			}
			score := store.TokenSimilarity(name, cand.Name)
			if score > bestScore {
				bestScore = score
				c := cand
				best = &c
			}
		}
		if best != nil && bestScore >= 0.6 {
			cid := best.ID
			_ = st.AddPendingLink(t.ID, name, &pid, bestScore, fmt.Sprintf("coincidencia parcial con %s (%.0f%%)", best.Name, bestScore*100))
			_ = cid
			sum.PendingLinks++
		}
	}
	return p, nil
}

func cleanDepartment(d string) string {
	d = strings.Join(strings.Fields(d), " ")
	if len([]rune(d)) > 80 {
		return string([]rune(d)[:80])
	}
	return d
}
