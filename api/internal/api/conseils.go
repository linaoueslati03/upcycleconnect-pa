package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Conseil représente un article de conseil (fiche pratique d'upcycling) tel
// qu'il est montré au public. Categorie est un texte libre facultatif (nil si
// absent).
type Conseil struct {
	ID        int       `json:"id"`
	Titre     string    `json:"titre"`
	Contenu   string    `json:"contenu"`
	Categorie *string   `json:"categorie"`
	AuteurID  int       `json:"auteur_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// gererListeConseils traite GET /api/conseils : route publique qui renvoie les
// conseils publiés, du plus récent au plus ancien. Le paramètre facultatif
// ?categorie= limite la liste à une catégorie exacte.
func (s *Serveur) gererListeConseils(w http.ResponseWriter, r *http.Request) {
	requete := `SELECT id, titre, contenu, categorie, auteur_id, created_at, updated_at
		FROM conseils WHERE statut = 'publie' ORDER BY created_at DESC`
	args := []any{}

	if categorie := r.URL.Query().Get("categorie"); categorie != "" {
		requete = `SELECT id, titre, contenu, categorie, auteur_id, created_at, updated_at
			FROM conseils WHERE statut = 'publie' AND categorie = $1 ORDER BY created_at DESC`
		args = append(args, categorie)
	}

	lignes, err := s.db.Query(requete, args...)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	conseils := make([]Conseil, 0)
	for lignes.Next() {
		var c Conseil
		var categorie sql.NullString
		if err := lignes.Scan(&c.ID, &c.Titre, &c.Contenu, &categorie, &c.AuteurID, &c.CreatedAt, &c.UpdatedAt); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if categorie.Valid {
			c.Categorie = &categorie.String
		}
		conseils = append(conseils, c)
	}

	envoyerJSON(w, http.StatusOK, conseils)
}

// gererDetailConseil traite GET /api/conseils/{id} : route publique qui renvoie
// un conseil publié. Un brouillon donne 404, comme un conseil inexistant.
func (s *Serveur) gererDetailConseil(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var c Conseil
	var categorie sql.NullString
	err = s.db.QueryRow(`
		SELECT id, titre, contenu, categorie, auteur_id, created_at, updated_at
		FROM conseils WHERE id = $1 AND statut = 'publie'`, id,
	).Scan(&c.ID, &c.Titre, &c.Contenu, &categorie, &c.AuteurID, &c.CreatedAt, &c.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "conseil introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if categorie.Valid {
		c.Categorie = &categorie.String
	}

	envoyerJSON(w, http.StatusOK, c)
}

// ConseilEntree est le corps attendu à la création et à la modification d'un
// conseil ; Statut vaut "brouillon" ou "publie".
type ConseilEntree struct {
	Titre     string  `json:"titre"`
	Contenu   string  `json:"contenu"`
	Categorie *string `json:"categorie"`
	Statut    string  `json:"statut"`
}

// ConseilRedaction est un [Conseil] vu par son rédacteur, avec son statut de
// publication.
type ConseilRedaction struct {
	Conseil
	Statut string `json:"statut"`
}

// colonnesConseilRedaction liste les colonnes lues par
// [scannerConseilRedaction], dans le même ordre.
const colonnesConseilRedaction = `id, titre, contenu, categorie, auteur_id, created_at, updated_at, statut`

// scannerConseilRedaction lit une ligne de [colonnesConseilRedaction] dans c.
// Elle accepte aussi bien un *sql.Row qu'un *sql.Rows, qui ont tous deux une
// méthode Scan.
func scannerConseilRedaction(ligne interface{ Scan(...any) error }, c *ConseilRedaction) error {
	return ligne.Scan(&c.ID, &c.Titre, &c.Contenu, &c.Categorie, &c.AuteurID, &c.CreatedAt, &c.UpdatedAt, &c.Statut)
}

// validerConseil vérifie qu'un conseil a un titre et un contenu non vides et un
// statut valide. Elle renvoie le message d'erreur à afficher, ou une chaîne vide
// si tout est correct.
func validerConseil(entree ConseilEntree) string {
	if strings.TrimSpace(entree.Titre) == "" || strings.TrimSpace(entree.Contenu) == "" {
		return "titre et contenu obligatoires"
	}
	if entree.Statut != "brouillon" && entree.Statut != "publie" {
		return "statut invalide (brouillon ou publie attendu)"
	}
	return ""
}

// gererMesConseils traite GET /api/salaries/conseils (salarié uniquement) : elle
// renvoie tous les conseils rédigés par le salarié connecté, brouillons compris,
// du plus récemment modifié au plus ancien.
func (s *Serveur) gererMesConseils(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarie(w, r)
	if !ok {
		return
	}

	lignes, err := s.db.Query(`SELECT `+colonnesConseilRedaction+` FROM conseils WHERE auteur_id = $1 ORDER BY updated_at DESC`, salarieID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	conseils := make([]ConseilRedaction, 0)
	for lignes.Next() {
		var c ConseilRedaction
		if err := scannerConseilRedaction(lignes, &c); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		conseils = append(conseils, c)
	}

	envoyerJSON(w, http.StatusOK, conseils)
}

// gererCreationConseil traite POST /api/conseils (salarié ou administrateur) :
// elle crée un conseil, en brouillon ou publié, dont l'utilisateur connecté est
// l'auteur. Elle répond 201 avec le conseil créé, ou 400 si les données sont
// invalides.
func (s *Serveur) gererCreationConseil(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	var entree ConseilEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if message := validerConseil(entree); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	var c ConseilRedaction
	err := scannerConseilRedaction(s.db.QueryRow(`
		INSERT INTO conseils (titre, contenu, categorie, statut, auteur_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+colonnesConseilRedaction,
		entree.Titre, entree.Contenu, entree.Categorie, entree.Statut, salarieID,
	), &c)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, c)
}

// gererModificationConseil traite PUT /api/conseils/{id} (salarié ou
// administrateur) : elle remplace le titre, le contenu, la catégorie et le statut
// d'un conseil. Un salarié ne peut modifier que ses propres articles ; un
// administrateur peut tous les modifier.
//
// L'ancien contenu est d'abord copié dans conseils_historique, dans la même
// transaction que la mise à jour : on garde ainsi chaque version. Elle répond 404
// si le conseil n'existe pas ou n'appartient pas au salarié.
func (s *Serveur) gererModificationConseil(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}
	_, role := s.roleConnecte(r)
	estAdmin := role == roleAdministrateur

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var entree ConseilEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if message := validerConseil(entree); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	// La copie dans l'historique sert aussi de contrôle de droits : elle ne
	// copie rien (0 ligne) si le conseil n'existe pas, ou s'il n'appartient pas
	// au salarié et que l'appelant n'est pas administrateur.
	resultat, err := tx.Exec(`
		INSERT INTO conseils_historique (conseil_id, contenu)
		SELECT id, contenu FROM conseils WHERE id = $1 AND (auteur_id = $2 OR $3)`, id, salarieID, estAdmin)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "conseil introuvable parmi vos articles")
		return
	}

	var c ConseilRedaction
	err = scannerConseilRedaction(tx.QueryRow(`
		UPDATE conseils SET titre = $1, contenu = $2, categorie = $3, statut = $4, updated_at = now()
		WHERE id = $5
		RETURNING `+colonnesConseilRedaction,
		entree.Titre, entree.Contenu, entree.Categorie, entree.Statut, id,
	), &c)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, c)
}
