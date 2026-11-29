package api

import (
	"strings"
	"testing"
)

// TestValiderProjetsPotentiels vérifie les règles des projets potentiels d'une annonce :
// aucun ou jusqu'à trois projets, sans doublon et uniquement parmi la liste autorisée.
func TestValiderProjetsPotentiels(t *testing.T) {
	cas := []struct {
		projets []string
		valide  bool
	}{
		{nil, true},
		{[]string{"meuble"}, true},
		{[]string{"meuble", "luminaire", "jardin"}, true},
		{[]string{"meuble", "luminaire", "jardin", "mode"}, false}, // 4 : trop
		{[]string{"meuble", "meuble"}, false},                      // doublon
		{[]string{"fusee"}, false},                                 // hors liste
	}
	for _, c := range cas {
		if obtenu := validerProjetsPotentiels(c.projets) == ""; obtenu != c.valide {
			t.Errorf("%v : valide = %v, attendu %v", c.projets, obtenu, c.valide)
		}
	}
}

// TestConditionsAnnonces vérifie que les filtres de recherche produisent des paramètres
// SQL numérotés dans l'ordre, que la recherche texte réutilise le même paramètre pour le
// titre et la description, que le caractère % saisi est échappé, et qu'un type d'annonce
// inconnu est ignoré.
func TestConditionsAnnonces(t *testing.T) {
	prix := 50.0
	condition, parametres := filtresAnnonces{Type: "vente", Materiau: "bois", Projet: "meuble", Lieu: "Montreuil",
		Recherche: "50%", PrixMax: &prix}.conditions()
	for _, attendu := range []string{"a.statut = 'en_ligne'", "a.type = $1", "c.code = $2", "$3 = ANY (a.projets_potentiels)",
		"a.localisation = $4", "a.titre ILIKE '%' || $5 || '%' OR a.description ILIKE '%' || $5 || '%'", "COALESCE(a.prix, 0) <= $6"} {
		if !strings.Contains(condition, attendu) {
			t.Errorf("condition sans %q : %s", attendu, condition)
		}
	}
	if len(parametres) != 6 || parametres[4] != `50\%` {
		t.Errorf("paramètres inattendus : %v", parametres)
	}

	condition, parametres = filtresAnnonces{Type: "nimporte"}.conditions()
	if condition != "a.statut = 'en_ligne'" || len(parametres) != 0 {
		t.Errorf("un type inconnu doit être ignoré : %s %v", condition, parametres)
	}
}

// TestMemeContenuProjets vérifie que memeContenu compare les projets potentiels comme
// un ensemble : changer leur ordre ne renvoie pas l'annonce en validation, en retirer un oui.
func TestMemeContenuProjets(t *testing.T) {
	a := Annonce{Titre: "Palettes", Type: "don", ProjetsPotentiels: []string{"meuble", "jardin"}}
	e := AnnonceEntree{Titre: "Palettes", Type: "don", ProjetsPotentiels: []string{"jardin", "meuble"}}
	if !memeContenu(a, e) {
		t.Error("le même ensemble de projets dans un autre ordre ne doit pas renvoyer l'annonce en validation")
	}
	e.ProjetsPotentiels = []string{"meuble"}
	if memeContenu(a, e) {
		t.Error("changer les projets potentiels est une modification du contenu")
	}
}

// TestEtatObjet vérifie l'état affiché dans « Mes objets » : un don réservé, un don remis
// et une vente payée n'ont pas le même état.
func TestEtatObjet(t *testing.T) {
	cas := map[[2]string]string{
		{"don", "reservee"}:   "reserve",
		{"don", "cedee"}:      "recu",
		{"vente", "cedee"}:    "achete",
		{"vente", "reservee"}: "reserve",
	}
	for entree, attendu := range cas {
		if obtenu := etatObjet(entree[0], entree[1]); obtenu != attendu {
			t.Errorf("%v : obtenu %q, attendu %q", entree, obtenu, attendu)
		}
	}
}
