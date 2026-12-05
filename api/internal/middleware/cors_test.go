package middleware

import "testing"

// TestOrigineAutorisee vérifie que seul le front servi par la même machine (ou FRONTEND_URL) est accepté.
func TestOrigineAutorisee(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://upcycleconnect.fr/")
	cas := []struct {
		origine, hote string
		attendu       bool
	}{
		{"http://localhost:8082", "localhost:8081", true},
		{"http://192.168.100.10", "192.168.100.10:8081", true},
		{"https://upcycleconnect.fr", "api.upcycleconnect.fr", true},
		{"https://site-pirate.com", "localhost:8081", false},
		{"http://localhost.pirate.com", "localhost:8081", false},
		{"", "localhost:8081", false},
	}
	for _, c := range cas {
		if obtenu := origineAutorisee(c.origine, c.hote); obtenu != c.attendu {
			t.Errorf("origineAutorisee(%q, %q) = %v ; attendu %v", c.origine, c.hote, obtenu, c.attendu)
		}
	}
}

// TestOrigineAutoriseeProxy vérifie le cas de la production : derrière le reverse proxy Nginx,
// l'API reçoit l'hôte « localhost:8081 » (ou celui du serveur) et la page a l'origine HTTPS du proxy,
// acceptée grâce à FRONTEND_URL.
func TestOrigineAutoriseeProxy(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://192.168.100.10")
	cas := []struct {
		origine, hote string
		attendu       bool
	}{
		{"https://192.168.100.10", "localhost:8081", true},
		{"https://192.168.100.10", "192.168.100.10", true},
		{"http://localhost:8082", "localhost:8081", true},
		{"https://site-pirate.com", "localhost:8081", false},
	}
	for _, c := range cas {
		if obtenu := origineAutorisee(c.origine, c.hote); obtenu != c.attendu {
			t.Errorf("origineAutorisee(%q, %q) = %v ; attendu %v", c.origine, c.hote, obtenu, c.attendu)
		}
	}
}
