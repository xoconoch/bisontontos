package embedder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"bisontontos/internal/store"
)

const (
	queryCacheMax = 512
	queryCacheTTL = 15 * time.Minute
)

type queryCacheEntry struct {
	vec     []float32
	expires time.Time
}

// Client habla con el servicio externo de machine learning (bisontontos-ml).
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client

	cacheMu    sync.Mutex
	queryCache map[string]queryCacheEntry
	queryOrder []string
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:     strings.TrimSpace(apiKey),
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// Embed embebe textos como pasajes/documentos.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return c.embed(ctx, texts, "passage")
}

// EmbedQuery embebe una consulta de búsqueda (prefijo query en modelos E5).
// Cachea consultas normalizadas para evitar repetir inferencia en búsquedas
// frecuentes (autocompletado, misma búsqueda tras recargar, paginación).
func (c *Client) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	key := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if key != "" {
		now := time.Now()
		c.cacheMu.Lock()
		if entry, ok := c.queryCache[key]; ok && now.Before(entry.expires) {
			vec := append([]float32(nil), entry.vec...)
			c.cacheMu.Unlock()
			return vec, nil
		}
		c.cacheMu.Unlock()
	}
	vectors, err := c.embed(ctx, []string{text}, "query")
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("el servicio devolvió %d embeddings para la consulta", len(vectors))
	}
	vec := vectors[0]
	if key != "" {
		c.cacheMu.Lock()
		if c.queryCache == nil {
			c.queryCache = map[string]queryCacheEntry{}
		}
		if _, exists := c.queryCache[key]; !exists {
			c.queryOrder = append(c.queryOrder, key)
		}
		c.queryCache[key] = queryCacheEntry{vec: append([]float32(nil), vec...), expires: time.Now().Add(queryCacheTTL)}
		for len(c.queryOrder) > queryCacheMax {
			oldest := c.queryOrder[0]
			c.queryOrder = c.queryOrder[1:]
			delete(c.queryCache, oldest)
		}
		c.cacheMu.Unlock()
	}
	return vec, nil
}

func (c *Client) embed(ctx context.Context, texts []string, inputType string) ([][]float32, error) {
	if c == nil || c.BaseURL == "" {
		return nil, errors.New("servicio de embeddings no configurado")
	}
	body, err := json.Marshal(map[string]any{"texts": texts, "input_type": inputType})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("servicio de embeddings respondió %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("respuesta inválida del servicio de embeddings: %w", err)
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("el servicio devolvió %d embeddings para %d textos", len(out.Embeddings), len(texts))
	}
	return out.Embeddings, nil
}

// Worker procesa en segundo plano los ejercicios pendientes de embedding.
type Worker struct {
	Store    *store.Store
	Client   *Client
	Interval time.Duration
	Batch    int
}

func NewWorker(st *store.Store, client *Client) *Worker {
	return &Worker{
		Store:    st,
		Client:   client,
		Interval: 5 * time.Second,
		Batch:    16,
	}
}

func (w *Worker) Run(ctx context.Context) {
	if w == nil || w.Client == nil || w.Client.BaseURL == "" {
		return
	}
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		processed, err := w.ProcessOnce(ctx)
		wait := w.Interval
		if err != nil {
			wait = 30 * time.Second
			log.Printf("embedder: %v", err)
		} else if processed > 0 {
			wait = time.Second
		}
		timer.Reset(wait)
	}
}

// ProcessOnce intenta embeber un lote de ejercicios pendientes.
func (w *Worker) ProcessOnce(ctx context.Context) (int, error) {
	pending, err := w.Store.ListPendingEmbeddings(w.Batch)
	if err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, nil
	}
	texts := make([]string, len(pending))
	for i, p := range pending {
		texts[i] = p.Text
	}
	vectors, err := w.Client.Embed(ctx, texts)
	if err != nil {
		return 0, err
	}
	done := 0
	for i, p := range pending {
		if err := w.Store.SetExerciseEmbedding(p.ExerciseID, p.ContentHash, vectors[i]); err != nil {
			if errors.Is(err, store.ErrExerciseNotFound) {
				continue
			}
			return done, err
		}
		done++
	}
	return done, nil
}
