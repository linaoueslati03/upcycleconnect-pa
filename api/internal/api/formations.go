package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Formation représente une formation proposée par UpcycleConnect (table formations).
//
// Le statut suit le circuit de validation des offres : brouillon, en_attente (soumise
// à un responsable), publie ; la base autorise aussi refuse (avec MotifRefus), annule et termine.
// Tarif est en euros : une formation payante passe par le paiement (POST /api/commandes).
// ValideParID désigne le responsable qui l'a publiée.
type Formation struct {
	ID                 int        `json:"id"`
	Titre              string     `json:"titre"`
	Description        string     `json:"description"`
	DateDebut          time.Time  `json:"date_debut"`
	DateFin            *time.Time `json:"date_fin,omitempty"`
	Lieu               string     `json:"lieu"`
	NbPlaces           *int       `json:"nb_places,omitempty"`
	Tarif              float64    `json:"tarif"`
	MaterielNecessaire string     `json:"materiel_necessaire"`
	Statut             string     `json:"statut"`
	CreateurID         int        `json:"createur_id"`
	ValideParID        *int       `json:"valide_par_id,omitempty"`
	MotifRefus         *string    `json:"motif_refus,omitempty"`
}

// FormationEntree est le corps JSON de POST /api/formations et PUT /api/formations/{id}.
// Statut n'est retenu que s'il vaut brouillon ou en_attente : on ne peut pas publier soi-même.
type FormationEntree struct {
	Titre              string     `json:"titre"`
	Description        string     `json:"description"`
	DateDebut          time.Time  `json:"date_debut"`
	DateFin            *time.Time `json:"date_fin"`
	Lieu               string     `json:"lieu"`
	NbPlaces           *int       `json:"nb_places"`
	Tarif              float64    `json:"tarif"`
	MaterielNecessaire string     `json:"materiel_necessaire"`
	Statut             string     `json:"statut"`
}

// colonnesFormation liste les colonnes lues par [scannerFormation], dans le même ordre.
const colonnesFormation = `
	id, titre, description, date_debut, date_fin, lieu,
	nb_places, tarif, materiel_necessaire, statut,
	createur_id, valide_par_id, motif_refus
`

// scannerFormation lit dans f une ligne sélectionnée avec [colonnesFormation]. Les textes NULL
// deviennent des chaînes vides, les autres colonnes NULL des pointeurs nil.
func scannerFormation(ligne interface{ Scan(...any) error }, f *Formation) error {
	var description, lieu, materiel sql.NullString
	var dateFin sql.NullTime
	var nbPlaces sql.NullInt64
	var valideParID sql.NullInt64
	var motifRefus sql.NullString

	err := ligne.Scan(
		&f.ID,
		&f.Titre,
		&description,
		&f.DateDebut,
		&dateFin,
		&lieu,
		&nbPlaces,
		&f.Tarif,
		&materiel,
		&f.Statut,
		&f.CreateurID,
		&valideParID,
		&motifRefus,
	)
	if err != nil {
		return err
	}

	f.Description = description.String
	f.Lieu = lieu.String
	f.MaterielNecessaire = materiel.String

	if dateFin.Valid {
		f.DateFin = &dateFin.Time
	}
	if nbPlaces.Valid {
		v := int(nbPlaces.Int64)
		f.NbPlaces = &v
	}
	if valideParID.Valid {
		v := int(valideParID.Int64)
		f.ValideParID = &v
	}
	if motifRefus.Valid {
		f.MotifRefus = &motifRefus.String
	}

	return nil
}

// validerFormation contrôle les champs saisis (titre et date de début obligatoires, dates
// cohérentes, au moins une place, tarif positif) et renvoie un message d'erreur,
// ou une chaîne vide si tout est correct.
func validerFormation(f FormationEntree) string {
	if strings.TrimSpace(f.Titre) == "" {
		return "titre obligatoire"
	}
	if f.DateDebut.IsZero() {
		return "date_debut obligatoire"
	}
	if f.DateFin != nil && f.DateFin.Before(f.DateDebut) {
		return "date_fin doit être postérieure à date_debut"
	}
	if f.NbPlaces != nil && *f.NbPlaces < 1 {
		return "nb_places doit être supérieur à zéro"
	}
	if f.Tarif < 0 {
		return "tarif ne peut pas être négatif"
	}
	return ""
}

// gererListeFormations traite GET /api/formations, ouvert à tous, triée par date de début.
// Les visiteurs et les membres ne voient que les formations publiées ; les salariés et
// les administrateurs les voient toutes, brouillons compris.
func (s *Serveur) gererListeFormations(w http.ResponseWriter, r *http.Request) {
	requete := `SELECT ` + colonnesFormation + `
		FROM formations WHERE statut = 'publie'
		ORDER BY date_debut ASC`

	if _, role := s.roleConnecte(r); role == roleSalarie || role == roleAdministrateur {
		requete = `SELECT ` + colonnesFormation + `
			FROM formations ORDER BY date_debut ASC`
	}

	lignes, err := s.db.Query(requete)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	formations := make([]Formation, 0)
	for lignes.Next() {
		var f Formation
		if err := scannerFormation(lignes, &f); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		formations = append(formations, f)
	}

	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, formations)
}

// gererDetailFormation traite GET /api/formations/{id}. Une formation non publiée n'est visible
// que des salariés et des administrateurs : les autres reçoivent 404, comme si elle n'existait pas.
func (s *Serveur) gererDetailFormation(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var f Formation
	err = scannerFormation(
		s.db.QueryRow(
			`SELECT `+colonnesFormation+` FROM formations WHERE id = $1`,
			id,
		),
		&f,
	)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "formation introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if f.Statut != "publie" {
		_, role := s.roleConnecte(r)
		if role != roleSalarie && role != roleAdministrateur {
			envoyerErreur(w, http.StatusNotFound, "introuvable")
			return
		}
	}

	envoyerJSON(w, http.StatusOK, f)
}

// gererCreationFormation traite POST /api/formations, réservé aux salariés et aux administrateurs.
// La formation est créée en brouillon (ou en_attente si c'est demandé), avec l'appelant comme
// créateur, et renvoyée avec le code 201.
func (s *Serveur) gererCreationFormation(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	var entree FormationEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	if message := validerFormation(entree); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	if entree.Statut != "brouillon" && entree.Statut != "en_attente" {
		entree.Statut = "brouillon"
	}

	var f Formation
	err := scannerFormation(s.db.QueryRow(`
		INSERT INTO formations (
			titre, description, date_debut, date_fin, lieu,
			nb_places, tarif, materiel_necessaire, statut, createur_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+colonnesFormation,
		entree.Titre,
		entree.Description,
		entree.DateDebut,
		entree.DateFin,
		entree.Lieu,
		entree.NbPlaces,
		entree.Tarif,
		entree.MaterielNecessaire,
		entree.Statut,
		salarieID,
	), &f)

	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, f)
}

// gererModificationFormation traite PUT /api/formations/{id}.
//
// Seuls le créateur et les responsables (administrateurs compris) peuvent modifier la formation
// (voir [Serveur.verifierDroitOffre]). Le nouveau statut est calculé par
// [statutApresModificationOffre] : une formation publiée modifiée par un salarié non responsable
// repasse en attente de validation. Si elle reste publiée, une nouvelle fiche PDF est archivée.
func (s *Serveur) gererModificationFormation(w http.ResponseWriter, r *http.Request) {
	salarieID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var entree FormationEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	if message := validerFormation(entree); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	statutActuel, autorise := s.verifierDroitOffre(
		w, "formations", id, salarieID, estResponsable,
	)
	if !autorise {
		return
	}

	statut := statutApresModificationOffre(
		statutActuel, entree.Statut, estResponsable,
	)

	var f Formation
	err = scannerFormation(s.db.QueryRow(`
		UPDATE formations
		SET titre = $1,
			description = $2,
			date_debut = $3,
			date_fin = $4,
			lieu = $5,
			nb_places = $6,
			tarif = $7,
			materiel_necessaire = $8,
			statut = $9,
			updated_at = now()
		WHERE id = $10
		RETURNING `+colonnesFormation,
		entree.Titre,
		entree.Description,
		entree.DateDebut,
		entree.DateFin,
		entree.Lieu,
		entree.NbPlaces,
		entree.Tarif,
		entree.MaterielNecessaire,
		statut,
		id,
	), &f)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "formation introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if f.Statut == "publie" {
		s.archiverFicheOffre("formation", f.ID, salarieID)
	}

	envoyerJSON(w, http.StatusOK, f)
}

// gererSuppressionFormation traite DELETE /api/formations/{id}, réservé au créateur et aux
// responsables (administrateurs compris). Il renvoie 204 sans contenu, ou 404 si la formation
// n'existe pas.
func (s *Serveur) gererSuppressionFormation(w http.ResponseWriter, r *http.Request) {
	salarieID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	if _, autorise := s.verifierDroitOffre(
		w, "formations", id, salarieID, estResponsable,
	); !autorise {
		return
	}

	resultat, err := s.db.Exec(`DELETE FROM formations WHERE id = $1`, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	lignes, err := resultat.RowsAffected()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "formation introuvable")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// gererValidationFormation traite POST /api/formations/{id}/valider, réservé aux salariés
// responsables et aux administrateurs (403 pour un salarié non responsable).
//
// Il publie une formation en attente de validation (409 si elle n'existe pas ou n'est pas
// en_attente), enregistre le responsable, archive la fiche PDF et notifie le créateur.
func (s *Serveur) gererValidationFormation(w http.ResponseWriter, r *http.Request) {
	responsableID, estResponsable, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}
	if !estResponsable {
		envoyerErreur(w, http.StatusForbidden, "seul un responsable peut valider une formation")
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var f Formation
	err = scannerFormation(s.db.QueryRow(`
		UPDATE formations
		SET statut = 'publie',
			valide_par_id = $1,
			motif_refus = NULL,
			updated_at = now()
		WHERE id = $2 AND statut = 'en_attente'
		RETURNING `+colonnesFormation,
		responsableID, id,
	), &f)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusConflict, "formation introuvable ou pas en attente de validation")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	s.archiverFicheOffre("formation", f.ID, responsableID)
	notifierUtilisateur(f.CreateurID, "Formation publiée !", "Ton offre « "+f.Titre+" » a été validée et publiée.")

	envoyerJSON(w, http.StatusOK, f)
}
