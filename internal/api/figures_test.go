package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFigureUploadAndExerciseFigures(t *testing.T) {
	srv := newTestServer(t, func() {
		t.Setenv("ML_URL", "")
	})
	h := srv.Routes()
	token, _, err := srv.Store.CreateAPIToken("pusher", "ejercicios:escribir")
	if err != nil {
		t.Fatal(err)
	}

	var pngBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.NRGBA{R: 200, G: 40, B: 80, A: 255})
		}
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("archivo", "grafica.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pngBuf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/figuras", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload figure status=%d body=%s", rec.Code, rec.Body.String())
	}
	var uploaded struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		Ancho int    `json:"ancho"`
		Alto  int    `json:"alto"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &uploaded)
	if uploaded.ID == "" || uploaded.URL != "/api/figuras/"+uploaded.ID || uploaded.Ancho != 64 || uploaded.Alto != 32 {
		t.Fatalf("respuesta de figura inesperada: %s", rec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, uploaded.URL, nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || getRec.Header().Get("Content-Type") != "image/webp" ||
		!strings.Contains(getRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("get figure status=%d headers=%v", getRec.Code, getRec.Header())
	}

	payload := exercisePayload(`Resuelve \(x^2=1\) con la figura {{figura:fig-1}}.`)
	payload["id_externo"] = "fig-exercise-1"
	payload["figuras"] = []map[string]any{{
		"id": "fig-1", "figura_id": uploaded.ID, "alt": "Gráfica de prueba", "leyenda": "Figura 1",
	}}
	postBody, _ := json.Marshal(map[string]any{"ejercicios": []any{payload}})
	postReq := httptest.NewRequest(http.MethodPost, "/api/admin/ejercicios", bytes.NewReader(postBody))
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Authorization", "Bearer "+token)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("create exercise with figure status=%d body=%s", postRec.Code, postRec.Body.String())
	}
	var created struct {
		Elementos []struct {
			ID string `json:"id"`
		} `json:"elementos"`
	}
	_ = json.Unmarshal(postRec.Body.Bytes(), &created)
	if len(created.Elementos) != 1 {
		t.Fatalf("creación inesperada: %s", postRec.Body.String())
	}
	exReq := httptest.NewRequest(http.MethodGet, "/api/ejercicios/"+created.Elementos[0].ID, nil)
	exRec := httptest.NewRecorder()
	h.ServeHTTP(exRec, exReq)
	if exRec.Code != http.StatusOK {
		t.Fatalf("get exercise status=%d", exRec.Code)
	}
	var ex struct {
		Figuras []struct {
			ID      string `json:"id"`
			URL     string `json:"url"`
			Alt     string `json:"alt"`
			Leyenda string `json:"leyenda"`
		} `json:"figuras"`
	}
	_ = json.Unmarshal(exRec.Body.Bytes(), &ex)
	if len(ex.Figuras) != 1 || ex.Figuras[0].URL != uploaded.URL || ex.Figuras[0].Alt != "Gráfica de prueba" ||
		ex.Figuras[0].Leyenda != "Figura 1" {
		t.Fatalf("figuras de respuesta inesperadas: %s", exRec.Body.String())
	}

	// El token ejercicios:escribir también puede administrar relaciones manuales.
	targetPayload := exercisePayload(`Objetivo relacionado.`)
	targetPayload["id_externo"] = "fig-exercise-target"
	targetBody, _ := json.Marshal(map[string]any{"ejercicios": []any{targetPayload}})
	targetReq := httptest.NewRequest(http.MethodPost, "/api/admin/ejercicios", bytes.NewReader(targetBody))
	targetReq.Header.Set("Content-Type", "application/json")
	targetReq.Header.Set("Authorization", "Bearer "+token)
	targetRec := httptest.NewRecorder()
	h.ServeHTTP(targetRec, targetReq)
	if targetRec.Code != http.StatusOK {
		t.Fatalf("create target status=%d body=%s", targetRec.Code, targetRec.Body.String())
	}
	_ = json.Unmarshal(targetRec.Body.Bytes(), &created)
	if len(created.Elementos) != 1 {
		t.Fatalf("target inesperado: %s", targetRec.Body.String())
	}
	relationBody, _ := json.Marshal(map[string]any{
		"destino_id": created.Elementos[0].ID, "texto": "", "ocurrencia": 1,
	})
	// Usamos el ejercicio original como origen; recuperamos su id del create anterior.
	var createdSource struct {
		Elementos []struct {
			ID string `json:"id"`
		} `json:"elementos"`
	}
	_ = json.Unmarshal(postRec.Body.Bytes(), &createdSource)
	relReq := httptest.NewRequest(http.MethodPost,
		"/api/admin/ejercicios/"+createdSource.Elementos[0].ID+"/relaciones", bytes.NewReader(relationBody))
	relReq.Header.Set("Content-Type", "application/json")
	relReq.Header.Set("Authorization", "Bearer "+token)
	relRec := httptest.NewRecorder()
	h.ServeHTTP(relRec, relReq)
	if relRec.Code != http.StatusCreated {
		t.Fatalf("create relation with token status=%d body=%s", relRec.Code, relRec.Body.String())
	}
	listReq := httptest.NewRequest(http.MethodGet,
		"/api/admin/ejercicios/"+createdSource.Elementos[0].ID+"/relaciones", nil)
	listReq.Header.Set("Authorization", "Bearer "+token)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"origen":"manual"`) {
		t.Fatalf("list relations with token status=%d body=%s", listRec.Code, listRec.Body.String())
	}
}
