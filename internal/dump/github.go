package dump

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type githubError struct {
	Status  int
	Message string
}

func (e *githubError) Error() string {
	return fmt.Sprintf("GitHub respondió %d: %s", e.Status, e.Message)
}

type ghRefResponse struct {
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

type ghCommitResponse struct {
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
}

type ghTreeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

type ghTreeResponse struct {
	Tree      []ghTreeEntry `json:"tree"`
	Truncated bool          `json:"truncated"`
}

type ghBlobResponse struct {
	SHA string `json:"sha"`
}

type ghSHA struct {
	SHA string `json:"sha"`
}

type treeWriteEntry struct {
	Path string  `json:"path"`
	Mode string  `json:"mode"`
	Type string  `json:"type"`
	SHA  *string `json:"sha"`
}

func (s *Service) ghDo(ctx context.Context, method, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.APIBaseURL+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "bisontontos-dump")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 500 {
			msg = msg[:500]
		}
		return resp.StatusCode, &githubError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, fmt.Errorf("respuesta inválida de GitHub: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func gitBlobSHA(data []byte) string {
	h := sha1.New()
	h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func repoPath(repo string, suffix string) string {
	return "/repos/" + repo + suffix
}

func branchRefURL(branch string) string {
	return "/git/refs/heads/" + url.PathEscape(branch)
}

func (s *Service) uploadSnapshot(ctx context.Context, snap *Snapshot, message string) (Result, error) {
	var headSHA, baseTreeSHA string
	existing := map[string]string{}
	emptyRepo := false

	var ref ghRefResponse
	if _, err := s.ghDo(ctx, http.MethodGet, repoPath(s.cfg.Repo, "/git/ref/heads/"+url.PathEscape(s.cfg.Branch)), nil, &ref); err != nil {
		if ge, ok := err.(*githubError); ok && (ge.Status == http.StatusNotFound || ge.Status == http.StatusConflict) {
			emptyRepo = true
		} else {
			return Result{}, err
		}
	} else {
		headSHA = ref.Object.SHA
	}
	if !emptyRepo {
		var commit ghCommitResponse
		if _, err := s.ghDo(ctx, http.MethodGet, repoPath(s.cfg.Repo, "/git/commits/"+headSHA), nil, &commit); err != nil {
			return Result{}, err
		}
		baseTreeSHA = commit.Tree.SHA
		var tree ghTreeResponse
		if _, err := s.ghDo(ctx, http.MethodGet, repoPath(s.cfg.Repo, "/git/trees/"+baseTreeSHA+"?recursive=1"), nil, &tree); err != nil {
			return Result{}, err
		}
		if tree.Truncated {
			return Result{}, fmt.Errorf("el árbol del repositorio %s es demasiado grande (respuesta truncada)", s.cfg.Repo)
		}
		for _, e := range tree.Tree {
			if e.Type == "blob" {
				existing[e.Path] = e.SHA
			}
		}
	}

	files := make(map[string][]byte, len(snap.Figures)+1)
	files["dump.sql"] = snap.SQL
	for p, data := range snap.Figures {
		files[p] = data
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	entries := make([]treeWriteEntry, 0, len(paths))
	var totalBytes int64
	for _, p := range paths {
		data := files[p]
		totalBytes += int64(len(data))
		localSHA := gitBlobSHA(data)
		sha := localSHA
		if existing[p] != localSHA {
			var blob ghBlobResponse
			body := map[string]string{
				"content":  base64.StdEncoding.EncodeToString(data),
				"encoding": "base64",
			}
			if _, err := s.ghDo(ctx, http.MethodPost, repoPath(s.cfg.Repo, "/git/blobs"), body, &blob); err != nil {
				return Result{}, err
			}
			if blob.SHA != "" {
				sha = blob.SHA
			}
		}
		shaCopy := sha
		entries = append(entries, treeWriteEntry{Path: p, Mode: "100644", Type: "blob", SHA: &shaCopy})
	}

	// Borra figuras obsoletas que ya no están en el dump actual.
	managed := map[string]bool{}
	for _, p := range paths {
		managed[p] = true
	}
	var stale []string
	for p := range existing {
		if (p == "dump.sql" || strings.HasPrefix(p, "figuras/")) && !managed[p] {
			stale = append(stale, p)
		}
	}
	sort.Strings(stale)
	for _, p := range stale {
		entries = append(entries, treeWriteEntry{Path: p, Mode: "100644", Type: "blob", SHA: nil})
	}

	treeBody := map[string]any{"tree": entries}
	if baseTreeSHA != "" {
		treeBody["base_tree"] = baseTreeSHA
	}
	var newTree ghSHA
	if _, err := s.ghDo(ctx, http.MethodPost, repoPath(s.cfg.Repo, "/git/trees"), treeBody, &newTree); err != nil {
		return Result{}, err
	}

	commitBody := map[string]any{
		"message": message,
		"tree":    newTree.SHA,
	}
	if headSHA != "" {
		commitBody["parents"] = []string{headSHA}
	}
	var newCommit ghSHA
	if _, err := s.ghDo(ctx, http.MethodPost, repoPath(s.cfg.Repo, "/git/commits"), commitBody, &newCommit); err != nil {
		return Result{}, err
	}

	if emptyRepo {
		refBody := map[string]string{"ref": "refs/heads/" + s.cfg.Branch, "sha": newCommit.SHA}
		if _, err := s.ghDo(ctx, http.MethodPost, repoPath(s.cfg.Repo, "/git/refs"), refBody, nil); err != nil {
			return Result{}, err
		}
	} else {
		refURL := repoPath(s.cfg.Repo, "/git/refs/heads/"+url.PathEscape(s.cfg.Branch))
		if _, err := s.ghDo(ctx, http.MethodPatch, refURL, map[string]any{"sha": newCommit.SHA, "force": false}, nil); err != nil {
			return Result{}, err
		}
	}

	return Result{
		Repo:    s.cfg.Repo,
		Branch:  s.cfg.Branch,
		Commit:  newCommit.SHA,
		Files:   len(paths),
		Figures: len(snap.Figures),
		Bytes:   totalBytes,
		Fecha:   s.now().UTC().Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}
