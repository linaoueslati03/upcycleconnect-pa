package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Prestation représente une prestation du catalogue (table prestations), avec
// le libellé de sa catégorie. Statut vaut "brouillon" ou "publie". La même
// structure sert de corps de requête en création et en modification ; ID et
// Categorie y sont alors ignorés.
type Prestation struct {
	ID          int     `json:"id"`
	Titre       string  `json:"titre"`
	CategorieID int     `json:"categorie_id"`
	Categorie   string  `json:"categorie"`
	Tarif       float64 `json:"tarif"`
	Statut      string  `json:"statut"`
}

// selectionPrestations est le début commun des requêtes de lecture des
// prestations ; les colonnes sont dans l'ordre attendu par les Scan.
const selectionPrestations = `
	SELECT p.id, p.titre, p.categorie_id, c.libelle, p.tarif, p.statut
	FROM prestations p JOIN categories_prestations c ON c.id = p.categorie_id`

// validerPrestation vérifie qu'une prestation a un titre et une catégorie, un
// tarif positif ou nul et un statut valide. Elle renvoie le message d'erreur à
// afficher, ou une chaîne vide si tout est correct.
func validerPrestation(p Prestation) string {
	if strings.TrimSpace(p.Titre) == "" || p.CategorieID <= 0 {
		return "titre et catégorie obligatoires"
	}
	if p.Tarif < 0 {
		return "le tarif ne peut pas être négatif"
	}
	if p.Statut != "brouillon" && p.Statut != "publie" {
		return "statut invalide (brouillon ou publie attendu)"
	}
	return ""
}

// gererListePrestations traite GET /api/prestations : sans connexion ou pour un
// non-administrateur, elle renvoie seulement les prestations publiées ; un
// administrateur voit aussi les brouillons.
func (s *Serveur) gererListePrestations(w http.ResponseWriter, r *http.Request) {
	requete := selectionPrestations + " WHERE p.statut = 'publie' ORDER BY p.id"
	if _, role := s.roleConnecte(r); role == roleAdministrateur {
		requete = selectionPrestations + " ORDER BY p.id"
	}
	lignes, err := s.db.Query(requete)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	prestations := make([]Prestation, 0)
	for lignes.Next() {
		var p Prestation
		if err := lignes.Scan(&p.ID, &p.Titre, &p.CategorieID, &p.Categorie, &p.Tarif, &p.Statut); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		prestations = append(prestations, p)
	}

	envoyerJSON(w, http.StatusOK, prestations)
}

// gererCreationPrestation traite POST /api/prestations (administrateur) : elle
// crée une prestation et répond 201, ou 400 si les données sont invalides ou si
// la catégorie est inconnue ou désactivée.
func (s *Serveur) gererCreationPrestation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	var p Prestation
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if message := validerPrestation(p); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	libelle, message, err := s.verifierCategorie(tableCategoriesPrestations, p.CategorieID, 0)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}
	p.Categorie = libelle

	err = s.db.QueryRow(
		"INSERT INTO prestations (titre, categorie_id, tarif, statut) VALUES ($1, $2, $3, $4) RETURNING id",
		p.Titre, p.CategorieID, p.Tarif, p.Statut,
	).Scan(&p.ID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, p)
}

// gererModificationPrestation traite PUT /api/prestations/{id} (administrateur) :
// elle remplace le titre, la catégorie, le tarif et le statut. Garder la
// catégorie actuelle reste permis même si elle a été désactivée depuis. Elle
// répond 404 si la prestation n'existe pas.
func (s *Serveur) gererModificationPrestation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var p Prestation
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if message := validerPrestation(p); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	var categorieActuelle int
	err = s.db.QueryRow("SELECT categorie_id FROM prestations WHERE id = $1", id).Scan(&categorieActuelle)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "prestation introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	libelle, message, err := s.verifierCategorie(tableCategoriesPrestations, p.CategorieID, categorieActuelle)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}
	p.Categorie = libelle

	err = s.db.QueryRow(
		"UPDATE prestations SET titre = $1, categorie_id = $2, tarif = $3, statut = $4 WHERE id = $5 RETURNING id",
		p.Titre, p.CategorieID, p.Tarif, p.Statut, id,
	).Scan(&p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "prestation introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, p)
}

// gererSuppressionPrestation traite DELETE /api/prestations/{id}
// (administrateur) : elle supprime définitivement la prestation et répond 204,
// ou 404 si elle n'existe pas.
func (s *Serveur) gererSuppressionPrestation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	resultat, err := s.db.Exec("DELETE FROM prestations WHERE id = $1", id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "prestation introuvable")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
