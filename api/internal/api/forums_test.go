package api

import (
	"net/http"
	"strings"
	"testing"
)

// Lecteurs types utilisés par les tests du forum : un visiteur non connecté, deux membres
// (le particulier d'ID 7 est l'auteur des sujets testés) et deux modérateurs.
var (
	visiteur    = lecteurForum{}
	particulier = lecteurForum{ID: 7, Role: roleParticulier}
	pro         = lecteurForum{ID: 8, Role: roleProfessionnel}
	salarie     = lecteurForum{ID: 9, Role: roleSalarie}
	admin       = lecteurForum{ID: 1, Role: roleAdministrateur}
)

// TestAccesSujet vérifie, case par case, le tableau « qui voit quoi » de forums.go :
// le code renvoyé par [accesSujet] pour chaque lecteur selon le statut et la visibilité
// du sujet (0 = lecture permise, 401 = se connecter, 404 = sujet invisible).
func TestAccesSujet(t *testing.T) {
	const auteur = 7 // le particulier est l'auteur des sujets testés
	cas := []struct {
		nom        string
		lecteur    lecteurForum
		statut     string
		visibilite string
		attendu    int
	}{
		{"visiteur, public validé", visiteur, "valide", visibilitePublic, 0},
		{"visiteur, membres validé", visiteur, "valide", visibiliteMembres, http.StatusUnauthorized},
		{"visiteur, en attente", visiteur, "en_attente", visibilitePublic, http.StatusNotFound},
		{"visiteur, refusé", visiteur, "rejete", visibilitePublic, http.StatusNotFound},

		{"pro, public validé", pro, "valide", visibilitePublic, 0},
		{"pro, membres validé", pro, "valide", visibiliteMembres, 0},
		{"pro, en attente d'un autre", pro, "en_attente", visibiliteMembres, http.StatusNotFound},
		{"pro, refusé d'un autre", pro, "rejete", visibilitePublic, http.StatusNotFound},

		{"auteur, son sujet en attente", particulier, "en_attente", visibilitePublic, 0},
		{"auteur, son sujet refusé", particulier, "rejete", visibilitePublic, http.StatusNotFound},

		{"salarié, en attente", salarie, "en_attente", visibiliteMembres, 0},
		{"salarié, refusé", salarie, "rejete", visibilitePublic, 0},
		{"admin, membres validé", admin, "valide", visibiliteMembres, 0},
	}
	for _, c := range cas {
		if obtenu := accesSujet(c.lecteur, c.statut, c.visibilite, auteur); obtenu != c.attendu {
			t.Errorf("%s : obtenu %d, attendu %d", c.nom, obtenu, c.attendu)
		}
	}
}

// TestFiltreSujetsVisibles vérifie que [filtreSujetsVisibles] limite un visiteur aux sujets
// publics validés sans paramètre SQL, et qu'un membre voit aussi les sujets réservés aux
// membres et ses propres sujets en attente, avec son identifiant au numéro de paramètre demandé.
func TestFiltreSujetsVisibles(t *testing.T) {
	filtre, valeurs := filtreSujetsVisibles(visiteur, 4)
	if !strings.Contains(filtre, "f.statut = 'valide'") || !strings.Contains(filtre, "f.visibilite = 'public'") {
		t.Errorf("visiteur : le filtre doit se limiter aux sujets publics validés, obtenu %q", filtre)
	}
	if len(valeurs) != 0 {
		t.Errorf("visiteur : aucun paramètre attendu, obtenu %v", valeurs)
	}

	filtre, valeurs = filtreSujetsVisibles(particulier, 4)
	if strings.Contains(filtre, "visibilite") {
		t.Errorf("membre : les sujets réservés aux membres doivent être listés, obtenu %q", filtre)
	}
	if !strings.Contains(filtre, "f.auteur_utilisateur_id = $4") {
		t.Errorf("membre : ses propres sujets en attente doivent être listés avec le paramètre $4, obtenu %q", filtre)
	}
	if len(valeurs) != 1 || valeurs[0] != particulier.ID {
		t.Errorf("membre : paramètre attendu [%d], obtenu %v", particulier.ID, valeurs)
	}
}

// TestTexteValide vérifie que [texteValide] refuse un texte vide ou trop long et compte les
// caractères accentués comme un seul caractère, et non en octets.
func TestTexteValide(t *testing.T) {
	if texteValide("   ", 10) {
		t.Error("un texte vide (espaces seulement) doit être refusé")
	}
	if !texteValide("Évier en grès", 13) {
		t.Error("13 caractères accentués doivent passer avec une limite de 13 (on compte les caractères, pas les octets)")
	}
	if texteValide(strings.Repeat("a", 11), 10) {
		t.Error("un texte plus long que la limite doit être refusé")
	}
}

// TestEchappementLike vérifie que [echappementLike] échappe %, _ et la barre oblique
// inverse, pour qu'une recherche les prenne au pied de la lettre.
func TestEchappementLike(t *testing.T) {
	if obtenu := echappementLike.Replace(`100%_\`); obtenu != `100\%\_\\` {
		t.Errorf("les caractères spéciaux de LIKE doivent être échappés, obtenu %q", obtenu)
	}
}

// TestFiltreSujetsIndex vérifie que l'index ne compte que les sujets validés, et seulement
// les publics pour un visiteur (les sujets en attente d'un membre n'entrent pas dans les
// chiffres des catégories).
func TestFiltreSujetsIndex(t *testing.T) {
	if f := filtreSujetsIndex(visiteur); !strings.Contains(f, "f.visibilite = 'public'") || !strings.Contains(f, "f.statut = 'valide'") {
		t.Errorf("visiteur : sujets publics validés seulement, obtenu %q", f)
	}
	if f := filtreSujetsIndex(pro); f != "f.statut = 'valide'" {
		t.Errorf("membre : tous les sujets validés, obtenu %q", f)
	}
}
