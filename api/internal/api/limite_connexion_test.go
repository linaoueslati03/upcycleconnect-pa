package api

import "testing"

// TestLimiteConnexion vérifie le blocage après 5 échecs et le déblocage après une réussite.
func TestLimiteConnexion(t *testing.T) {
	email := "test-limite@example.com"
	for i := 0; i < maxEchecsConnexion; i++ {
		if connexionBloquee(email) {
			t.Fatalf("bloqué trop tôt, après %d échecs", i)
		}
		noterEchecConnexion(email)
	}
	if !connexionBloquee(email) {
		t.Fatal("pas bloqué après 5 échecs")
	}
	oublierEchecsConnexion(email)
	if connexionBloquee(email) {
		t.Fatal("toujours bloqué après une connexion réussie")
	}
}
