package store

import "testing"

func TestNormalizeNameIgnoresAccentsCaseTitlesAndOrder(t *testing.T) {
	a := NormalizeName("Dra. María José Pérez Núñez")
	b := NormalizeName("PEREZ NUNEZ MARIA JOSE")
	if a != b {
		t.Fatalf("expected %q, got %q", b, a)
	}
}

func TestTokenSimilarity(t *testing.T) {
	score := TokenSimilarity("María Pérez Núñez", "Maria Perez Nunez")
	if score != 1 {
		t.Fatalf("expected 1, got %v", score)
	}
	if TokenSimilarity("Ana López", "Carlos Ruiz") > 0.1 {
		t.Fatal("expected low similarity")
	}
}
