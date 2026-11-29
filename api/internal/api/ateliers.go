package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Atelier représente un atelier pratique organisé par UpcycleConnect (table ateliers).
//
// Le statut suit le même circuit de validation que les formations et les événements.
// ResponsableID désigne le responsable qui a publié l'atelier (équivalent de valide_par_id
// dans les deux autres tables).
type Atelier struct {
	ID            int        `json:"id"`
	Titre         string     `json:"titre"`
	Description   *string    `json:"description"`
	DateDebut     time.Time  `json:"date_debut"`
	DateFin       *time.Time `json:"date_fin"`
	Lieu          *string    `json:"lieu"`
	Statut        string     `json:"statut"`
	CreateurID    int        `json:"createur_id"`
	ResponsableID *int       `json:"responsable_id"`
	MotifRefus    *string    `json:"motif_refus,omitempty"`
}

// AtelierEntree est le corps JSON de POST /api/ateliers et PUT /api/ateliers/{id}.
// Statut n'est retenu que s'il vaut brouillon ou en_attente.
type AtelierEntree struct {
	Titre       string     `json:"titre"`
	Description string     `json:"description"`
	DateDebut   time.Time  `json:"date_debut"`
	DateFin     *time.Time `json:"date_fin"`
	Lieu        string     `json:"lieu"`
	Statut      string     `json:"statut"`
}

// colonnesAtelier liste les colonnes lues par [scannerAtelier], dans le même ordre.
const colonnesAtelier = `id, titre, description, date_debut, date_fin, lieu, statut, createur_id, responsable_id, motif_refus`

// scannerAtelier lit dans a une ligne sélectionnée avec [colonnesAtelier], en transformant
// les colonnes NULL en pointeurs nil.
func scannerAtelier(ligne interface{ Scan(...any) error }, a *Atelier) error {
	var description, lieu sql.NullString
	var dateFin sql.NullTime
	var responsableID sql.NullInt64

	err := ligne.Scan(&a.ID, &a.Titre, &description, &a.DateDebut, &dateFin, &lieu, &a.Statut, &a.CreateurID, &responsableID, &a.MotifRefus)
	if err != nil {
		return err
	}
	if description.Valid {
		a.Description = &description.String
	}
	if dateFin.Valid {
		a.DateFin = &dateFin.Time
	}
	if lieu.Valid {
		a.Lieu = &lieu.String
	}
	if responsableID.Valid {
		v := int(responsableID.Int64)
		a.ResponsableID = &v
	}
	return nil
}

// gererListeAteliers traite GET /api/ateliers, ouvert à tous, triée par date de début.
// Les visiteurs et les membres ne voient que les ateliers publiés ; les salariés et
// les administrateurs les voient tous.
func (s *Serveur) gererListeAteliers(w http.ResponseWriter, r *http.Request) {

	requete := `SELECT ` + colonnesAtelier + ` FROM ateliers WHERE statut = 'publie' ORDER BY date_debut ASC`
	if _, role := s.roleConnecte(r); role == roleSalarie || role == roleAdministrateur {
		requete = `SELECT ` + colonnesAtelier + ` FROM ateliers ORDER BY date_debut ASC`
	}
	lignes, err := s.db.Query(requete)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	ateliers := make([]Atelier, 0)
	for lignes.Next() {
		var a Atelier
		if err := scannerAtelier(lignes, &a); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		ateliers = append(ateliers, a)
	}

	envoyerJSON(w, http.StatusOK, ateliers)
}

// gererCreationAtelier traite POST /api/ateliers, réservé aux salariés et aux administrateurs.
// Le titre et la date de début sont obligatoires. L'atelier est créé en brouillon (ou en_attente
// si c'est demandé), avec l'appelant comme créateur, et renvoyé avec le code 201.
func (s *Serveur) gererCreationAtelier(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	var entree AtelierEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if strings.TrimSpace(entree.Titre) == "" {
		envoyerErreur(w, http.StatusBadRequest, "titre obligatoire")
		return
	}
	if entree.DateDebut.IsZero() {
		envoyerErreur(w, http.StatusBadRequest, "date_debut obligatoire")
		return
	}

	if entree.Statut != "brouillon" && entree.Statut != "en_attente" {
		entree.Statut = "brouillon"
	}

	var a Atelier
	ligne := s.db.QueryRow(`
		INSERT INTO ateliers (titre, description, date_debut, date_fin, lieu, statut, createur_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+colonnesAtelier,
		entree.Titre, entree.Description, entree.DateDebut, entree.DateFin, entree.Lieu, entree.Statut, salarieID,
	)
	if err := scannerAtelier(ligne, &a); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, a)
}

// gererDetailAtelier traite GET /api/ateliers/{id}. Un atelier non publié n'est visible
// que des salariés et des administrateurs : les autres reçoivent 404.
func (s *Serveur) gererDetailAtelier(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var a Atelier
	err = scannerAtelier(s.db.QueryRow(`SELECT `+colonnesAtelier+` FROM ateliers WHERE id = $1`, id), &a)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "atelier introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if a.Statut != "publie" {
		if _, role := s.roleConnecte(r); role != roleSalarie && role != roleAdministrateur {
			envoyerErreur(w, http.StatusNotFound, "introuvable")
			return
		}
	}

	envoyerJSON(w, http.StatusOK, a)
}

// gererModificationAtelier traite PUT /api/ateliers/{id}, réservé au créateur et aux
// responsables (voir [Serveur.verifierDroitOffre]). Le statut est recalculé par
// [statutApresModificationOffre] ; si l'atelier reste publié, une nouvelle fiche PDF est archivée.
func (s *Serveur) gererModificationAtelier(w http.ResponseWriter, r *http.Request) {
	salarieID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var entree AtelierEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if strings.TrimSpace(entree.Titre) == "" || entree.DateDebut.IsZero() {
		envoyerErreur(w, http.StatusBadRequest, "titre et date_debut obligatoires")
		return
	}

	statutActuel, autorise := s.verifierDroitOffre(w, "ateliers", id, salarieID, estResponsable)
	if !autorise {
		return
	}

	var a Atelier
	err = scannerAtelier(s.db.QueryRow(`
		UPDATE ateliers SET titre = $1, description = $2, date_debut = $3, date_fin = $4, lieu = $5,
		    statut = $6, updated_at = now()
		WHERE id = $7
		RETURNING `+colonnesAtelier,
		entree.Titre, entree.Description, entree.DateDebut, entree.DateFin, entree.Lieu, statutApresModificationOffre(statutActuel, entree.Statut, estResponsable), id,
	), &a)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "atelier introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if a.Statut == "publie" {
		s.archiverFicheOffre("atelier", a.ID, salarieID)
	}

	envoyerJSON(w, http.StatusOK, a)
}

// gererSuppressionAtelier traite DELETE /api/ateliers/{id}, réservé au créateur et aux
// responsables. Il renvoie 204 sans contenu, ou 404 si l'atelier n'existe pas.
func (s *Serveur) gererSuppressionAtelier(w http.ResponseWriter, r *http.Request) {
	salarieID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	if _, autorise := s.verifierDroitOffre(w, "ateliers", id, salarieID, estResponsable); !autorise {
		return
	}

	resultat, err := s.db.Exec("DELETE FROM ateliers WHERE id = $1", id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "atelier introuvable")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// gererValidationAtelier traite POST /api/ateliers/{id}/valider, réservé aux salariés
// responsables et aux administrateurs. Il publie un atelier en_attente (409 sinon),
// enregistre le responsable, archive la fiche PDF et notifie le créateur.
func (s *Serveur) gererValidationAtelier(w http.ResponseWriter, r *http.Request) {
	responsableID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}
	if !estResponsable {
		envoyerErreur(w, http.StatusForbidden, "seul un responsable peut valider un atelier")
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var a Atelier
	err = scannerAtelier(s.db.QueryRow(`
		UPDATE ateliers SET statut = 'publie', responsable_id = $1, motif_refus = NULL, updated_at = now()
		WHERE id = $2 AND statut = 'en_attente'
		RETURNING `+colonnesAtelier,
		responsableID, id,
	), &a)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusConflict, "atelier introuvable ou pas en attente de validation")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	s.archiverFicheOffre("atelier", a.ID, responsableID)
	notifierUtilisateur(a.CreateurID, "Atelier publié !", "Ton offre « "+a.Titre+" » a été validée et publiée.")

	envoyerJSON(w, http.StatusOK, a)
}
