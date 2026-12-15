package importer

import "testing"

func TestParseMPReviewsTakeAgainIgnoresCommentedDefault(t *testing.T) {
	html := `
<table class="tftable">
<tr>
  <td class="rating">
    <div class="date">15/Dic/2026</div>
    <div class="break"><span class="descriptor">Calidad General</span><span class="score">9.0</span></div>
    <div class="break"><span class="descriptor">Facilidad</span><span class="score">8.0</span></div>
  </td>
  <td class="class">
    <span class="name"><span class="response">Materia</span></span>
    <!-- <span class="would-take-again">Would Take Again: <span class="response">No</span></span> -->
  </td>
  <td class="comments">
    <div class="tagbox"><span>Barco</span><span>Tomaría su clase otra vez</span></div>
    <p class="commentsParagraph">Una reseña suficientemente larga para importar.</p>
    <a class="report" href="https://www.misprofesores.com/Reportar-Comentario_101">reportar</a>
  </td>
</tr>
<tr>
  <td class="rating">
    <div class="date">14/Dic/2026</div>
    <div class="break"><span class="descriptor">Calidad General</span><span class="score">6.0</span></div>
  </td>
  <td class="class">
    <span class="name"><span class="response">Materia</span></span>
    <!-- <span class="would-take-again">Would Take Again: <span class="response">No</span></span> -->
  </td>
  <td class="comments">
    <div class="tagbox"><span>Barco</span></div>
    <p class="commentsParagraph">Otra reseña suficientemente larga para importar.</p>
    <a class="report" href="https://www.misprofesores.com/Reportar-Comentario_102">reportar</a>
  </td>
</tr>
<tr>
  <td class="rating">
    <div class="date">13/Dic/2026</div>
    <div class="break"><span class="descriptor">Calidad General</span><span class="score">8.0</span></div>
  </td>
  <td class="class">
    <span class="name"><span class="response">Materia</span></span>
    <span class="would-take-again">Would Take Again: <span class="response">Yes</span></span>
  </td>
  <td class="comments">
    <div class="tagbox"></div>
    <p class="commentsParagraph">Tercera reseña suficientemente larga para importar.</p>
    <a class="report" href="https://www.misprofesores.com/Reportar-Comentario_103">reportar</a>
  </td>
</tr>
</table>`
	reviews := ParseMPReviewsHTML(html, "https://www.misprofesores.com/profesores/x_1")
	if len(reviews) != 3 {
		t.Fatalf("expected 3 reviews, got %d", len(reviews))
	}
	if reviews[0].WouldTakeAgain == nil || *reviews[0].WouldTakeAgain != 1 {
		t.Fatalf("expected first review take again=1 from tag, got %v", reviews[0].WouldTakeAgain)
	}
	if reviews[1].WouldTakeAgain != nil {
		t.Fatalf("expected second review take again=nil without signal, got %v", *reviews[1].WouldTakeAgain)
	}
	if reviews[2].WouldTakeAgain == nil || *reviews[2].WouldTakeAgain != 1 {
		t.Fatalf("expected third review take again=1 from visible field, got %v", reviews[2].WouldTakeAgain)
	}
}
