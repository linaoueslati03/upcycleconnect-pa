package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Depot représente une demande de dépôt d'objet dans un conteneur (table depots).
//
// Le statut avance dans l'ordre demande, validee, deposee, recuperee (voir [ordreStatutsDepot]).
// CodeOuverture et CodeBarre sont générés à la validation : le premier ouvre le conteneur,
// le second permet au professionnel de retirer l'objet. ProfessionnelRecuperateurID et
// DateRecuperation sont remplis au statut recuperee. CategorieID désigne le matériau.
// PoidsEstime vaut true quand le poids a été estimé (données reprises par la migration 026)
// et repasse à false dès qu'un salarié saisit le poids à la validation.
type Depot struct {
	ID                          int        `json:"id"`
	UtilisateurID               int        `json:"utilisateur_id"`
	ConteneurID                 *int       `json:"conteneur_id"`
	DescriptionObjet            string     `json:"description_objet"`
	CodeOuverture               *string    `json:"code_ouverture"`
	CodeBarre                   *string    `json:"code_barre"`
	Statut                      string     `json:"statut"`
	ProfessionnelRecuperateurID *int       `json:"professionnel_recuperateur_id"`
	DateDemande                 time.Time  `json:"date_demande"`
	DateValidation              *time.Time `json:"date_validation"`
	DateRecuperation            *time.Time `json:"date_recuperation"`
	CategorieID                 *int       `json:"categorie_id"`
	PoidsKg                     *float64   `json:"poids_kg"`
	PoidsEstime                 bool       `json:"poids_estime"`
}

// DepotEntree est le corps JSON de POST /api/depots. Le conteneur est facultatif à la création,
// mais il devient obligatoire pour valider le dépôt.
type DepotEntree struct {
	ConteneurID      *int     `json:"conteneur_id"`
	DescriptionObjet string   `json:"description_objet"`
	CategorieID      *int     `json:"categorie_id"`
	PoidsKg          *float64 `json:"poids_kg"`
}

// DepotChangementStatut est le corps JSON de PUT /api/depots/{id}/statut.
// ProfessionnelRecuperateurID désigne le professionnel quand un salarié ou un administrateur
// enregistre la récupération ; il est ignoré pour un professionnel, qui est lui-même le récupérateur.
type DepotChangementStatut struct {
	Statut                      string `json:"statut"`
	ProfessionnelRecuperateurID *int   `json:"professionnel_recuperateur_id"`
	// À la validation, le salarié peut corriger le poids annoncé par le particulier
	PoidsKg *float64 `json:"poids_kg"`
}

// poidsMaximumDepot est le poids maximal accepté pour un dépôt, en kilogrammes.
const poidsMaximumDepot = 1000

// poidsValide indique si un poids facultatif est acceptable : absent, ou strictement positif
// et au plus égal à [poidsMaximumDepot].
func poidsValide(poids *float64) bool {
	return poids == nil || (*poids > 0 && *poids <= poidsMaximumDepot)
}

// ordreStatutsDepot donne le rang de chaque statut de dépôt. Un changement de statut n'est accepté
// que vers le rang suivant : on ne saute pas d'étape et on ne revient pas en arrière.
var ordreStatutsDepot = map[string]int{
	"demande":   0,
	"validee":   1,
	"deposee":   2,
	"recuperee": 3,
}

// scannerDepot lit dans d une ligne sélectionnée avec [colonnesDepot], en transformant les colonnes
// NULL en pointeurs nil. Il accepte aussi bien un *sql.Row qu'un *sql.Rows.
func scannerDepot(ligne interface{ Scan(...any) error }, d *Depot) error {
	var conteneurID, professionnelID sql.NullInt64
	var codeOuverture, codeBarre sql.NullString
	var dateValidation, dateRecuperation sql.NullTime

	err := ligne.Scan(
		&d.ID, &d.UtilisateurID, &conteneurID, &d.DescriptionObjet,
		&codeOuverture, &codeBarre, &d.Statut, &professionnelID,
		&d.DateDemande, &dateValidation, &dateRecuperation,
		&d.CategorieID, &d.PoidsKg, &d.PoidsEstime,
	)
	if err != nil {
		return err
	}
	if conteneurID.Valid {
		v := int(conteneurID.Int64)
		d.ConteneurID = &v
	}
	if professionnelID.Valid {
		v := int(professionnelID.Int64)
		d.ProfessionnelRecuperateurID = &v
	}
	if codeOuverture.Valid {
		d.CodeOuverture = &codeOuverture.String
	}
	if codeBarre.Valid {
		d.CodeBarre = &codeBarre.String
	}
	if dateValidation.Valid {
		d.DateValidation = &dateValidation.Time
	}
	if dateRecuperation.Valid {
		d.DateRecuperation = &dateRecuperation.Time
	}
	return nil
}

// colonnesDepot liste les colonnes lues par [scannerDepot], dans le même ordre.
const colonnesDepot = `id, utilisateur_id, conteneur_id, description_objet, code_ouverture, code_barre,
	statut, professionnel_recuperateur_id, date_demande, date_validation, date_recuperation,
	categorie_id, poids_kg, poids_estime`

// gererCreationDepot traite POST /api/depots : un particulier (ou un administrateur) demande
// à déposer un objet.
//
// La description et le matériau sont obligatoires, le poids est facultatif. Le conteneur choisi
// doit exister (400 sinon) et ne pas être en maintenance (409). Le dépôt est créé au statut
// demande et renvoyé avec le code 201.
func (s *Serveur) gererCreationDepot(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleParticulier, roleAdministrateur)
	if !ok {
		return
	}

	var entree DepotEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if entree.DescriptionObjet == "" {
		envoyerErreur(w, http.StatusBadRequest, "description_objet obligatoire")
		return
	}
	if entree.CategorieID == nil {
		envoyerErreur(w, http.StatusBadRequest, "matériau obligatoire")
		return
	}
	if _, message, err := s.verifierCategorie(tableCategoriesMateriaux, *entree.CategorieID, 0); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	} else if message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}
	if !poidsValide(entree.PoidsKg) {
		envoyerErreur(w, http.StatusBadRequest, "le poids doit être compris entre 0 et 1000 kg")
		return
	}
	if entree.ConteneurID != nil {
		var statutConteneur string
		err := s.db.QueryRow("SELECT statut FROM conteneurs WHERE id = $1", *entree.ConteneurID).Scan(&statutConteneur)
		if errors.Is(err, sql.ErrNoRows) {
			envoyerErreur(w, http.StatusBadRequest, "conteneur introuvable")
			return
		} else if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if statutConteneur == "maintenance" {
			envoyerErreur(w, http.StatusConflict, "ce conteneur est en maintenance, choisissez-en un autre")
			return
		}
	}

	var d Depot
	ligne := s.db.QueryRow(`
		INSERT INTO depots (utilisateur_id, conteneur_id, description_objet, categorie_id, poids_kg)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+colonnesDepot,
		utilisateurID, entree.ConteneurID, entree.DescriptionObjet, entree.CategorieID, entree.PoidsKg,
	)
	if err := scannerDepot(ligne, &d); err != nil {
		gererErreurPostgres(w, err)
		return
	}

	envoyerJSON(w, http.StatusCreated, d)
}

// gererMesDepots traite GET /api/moi/depots : il renvoie les dépôts de l'utilisateur connecté,
// quel que soit son rôle, du plus récent au plus ancien (401 sans session).
func (s *Serveur) gererMesDepots(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	lignes, err := s.db.Query(`SELECT `+colonnesDepot+` FROM depots WHERE utilisateur_id = $1 ORDER BY date_demande DESC`, utilisateurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	depots := make([]Depot, 0)
	for lignes.Next() {
		var d Depot
		if err := scannerDepot(lignes, &d); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		depots = append(depots, d)
	}

	envoyerJSON(w, http.StatusOK, depots)
}

// gererDetailDepot traite GET /api/depots/{id}, codes d'ouverture et de récupération compris.
//
// Le dépôt est visible par son déposant, par le professionnel qui l'a récupéré, et par les salariés
// et administrateurs ; les autres reçoivent 403. Il renvoie 401 sans session et 404 si le dépôt
// n'existe pas.
func (s *Serveur) gererDetailDepot(w http.ResponseWriter, r *http.Request) {
	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var d Depot
	ligne := s.db.QueryRow(`SELECT `+colonnesDepot+` FROM depots WHERE id = $1`, id)
	if err := scannerDepot(ligne, &d); errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "dépôt introuvable")
		return
	} else if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	estProprietaire := d.UtilisateurID == utilisateurID
	estRecuperateur := d.ProfessionnelRecuperateurID != nil && *d.ProfessionnelRecuperateurID == utilisateurID
	estEquipe := role == roleSalarie || role == roleAdministrateur
	if !estProprietaire && !estRecuperateur && !estEquipe {
		envoyerErreur(w, http.StatusForbidden, "accès non autorisé à ce dépôt")
		return
	}

	envoyerJSON(w, http.StatusOK, d)
}

// genererCodeDepot tire longueurOctets octets aléatoires avec crypto/rand et les renvoie
// en hexadécimal : 3 octets donnent le code d'ouverture (6 caractères), 8 octets le code-barre
// (16 caractères).
func genererCodeDepot(longueurOctets int) (string, error) {
	octets := make([]byte, longueurOctets)
	if _, err := rand.Read(octets); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", octets), nil
}

// gererChangementStatutDepot traite PUT /api/depots/{id}/statut : il fait avancer un dépôt
// d'une seule étape.
//
// Salariés et administrateurs peuvent faire toutes les étapes ; un professionnel peut seulement
// enregistrer la récupération, et il est alors lui-même le récupérateur.
//   - validee : le conteneur doit être libre et hors maintenance ; génère les codes, enregistre
//     le poids éventuellement corrigé, puis archive le bon de dépôt en PDF.
//   - deposee : le conteneur passe à occupe et les alertes de collecte des professionnels
//     sont déclenchées.
//   - recuperee : le conteneur redevient vide et le déposant gagne des points.
//
// Le déposant reçoit une notification. Codes d'erreur : 400 pour un statut inconnu ou une étape
// sautée, 403 si un professionnel demande autre chose que la récupération, 404 si le dépôt
// n'existe pas, 409 si le conteneur n'est pas disponible ou si le dépôt a changé entre-temps.
func (s *Serveur) gererChangementStatutDepot(w http.ResponseWriter, r *http.Request) {

	appelantID, ok := s.exigerRole(w, r, roleSalarie, roleAdministrateur, roleProfessionnel)
	if !ok {
		return
	}
	_, roleAppelant := s.roleConnecte(r)

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var entree DepotChangementStatut
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	nouvelIndex, statutConnu := ordreStatutsDepot[entree.Statut]
	if !statutConnu {
		envoyerErreur(w, http.StatusBadRequest, "statut invalide")
		return
	}

	// Un professionnel enregistre la récupération à son propre nom ; un salarié ou un administrateur
	// qui l'enregistre doit désigner un vrai compte professionnel.
	if roleAppelant == roleProfessionnel {
		if entree.Statut != "recuperee" {
			envoyerErreur(w, http.StatusForbidden, "un professionnel peut seulement enregistrer la récupération")
			return
		}

		entree.ProfessionnelRecuperateurID = &appelantID
	} else if entree.Statut == "recuperee" && entree.ProfessionnelRecuperateurID != nil {
		var roleRecuperateur string
		err := s.db.QueryRow("SELECT r.code FROM utilisateurs u JOIN roles r ON r.id = u.role_id WHERE u.id = $1",
			*entree.ProfessionnelRecuperateurID).Scan(&roleRecuperateur)
		if err != nil || roleRecuperateur != roleProfessionnel {
			envoyerErreur(w, http.StatusBadRequest, "professionnel_recuperateur_id doit désigner un compte professionnel")
			return
		}
	}

	var statutActuel string
	if err := s.db.QueryRow("SELECT statut FROM depots WHERE id = $1", id).Scan(&statutActuel); errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "dépôt introuvable")
		return
	} else if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Seule l'étape suivante est acceptée (voir ordreStatutsDepot).
	if nouvelIndex != ordreStatutsDepot[statutActuel]+1 {
		envoyerErreur(w, http.StatusBadRequest, "transition de statut invalide (l'ordre est demande -> validee -> deposee -> recuperee)")
		return
	}

	// Le dépôt, le conteneur et les points sont mis à jour dans une même transaction. Chaque UPDATE
	// vérifie aussi l'ancien statut : si une autre requête a fait la transition entre-temps, aucune
	// ligne n'est renvoyée et la réponse est 409.
	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var d Depot
	var ligne *sql.Row

	switch entree.Statut {
	case "validee":
		if message := verifierConteneurDisponible(tx, id); message != "" {
			envoyerErreur(w, http.StatusConflict, message)
			return
		}
		codeOuverture, err1 := genererCodeDepot(3)
		codeBarre, err2 := genererCodeDepot(8)
		if err1 != nil || err2 != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if !poidsValide(entree.PoidsKg) {
			envoyerErreur(w, http.StatusBadRequest, "le poids doit être compris entre 0 et 1000 kg")
			return
		}
		ligne = tx.QueryRow(`
			UPDATE depots SET statut = 'validee', code_ouverture = $1, code_barre = $2, date_validation = now(),
			    poids_kg = COALESCE($4, poids_kg), poids_estime = CASE WHEN $4::numeric IS NULL THEN poids_estime ELSE false END
			WHERE id = $3 AND statut = 'demande'
			RETURNING `+colonnesDepot,
			codeOuverture, codeBarre, id, entree.PoidsKg,
		)
	case "deposee":
		ligne = tx.QueryRow(`
			UPDATE depots SET statut = 'deposee' WHERE id = $1 AND statut = 'validee'
			RETURNING `+colonnesDepot, id)
	case "recuperee":
		if entree.ProfessionnelRecuperateurID == nil {
			envoyerErreur(w, http.StatusBadRequest, "professionnel_recuperateur_id obligatoire")
			return
		}
		ligne = tx.QueryRow(`
			UPDATE depots SET statut = 'recuperee', professionnel_recuperateur_id = $1, date_recuperation = now()
			WHERE id = $2 AND statut = 'deposee'
			RETURNING `+colonnesDepot,
			entree.ProfessionnelRecuperateurID, id,
		)
	}

	if err := scannerDepot(ligne, &d); errors.Is(err, sql.ErrNoRows) {

		envoyerErreur(w, http.StatusConflict, "le dépôt a déjà changé de statut")
		return
	} else if err != nil {
		gererErreurPostgres(w, err)
		return
	}

	if d.ConteneurID != nil {
		nouveauStatutConteneur := ""
		switch entree.Statut {
		case "deposee":
			nouveauStatutConteneur = "occupe"
		case "recuperee":
			nouveauStatutConteneur = "vide"
		}
		if nouveauStatutConteneur != "" {
			if err := changerStatutConteneur(tx, *d.ConteneurID, nouveauStatutConteneur, d.ID, appelantID); err != nil {
				envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
				return
			}
		}
	}

	if entree.Statut == "recuperee" {
		if err := ajouterPointsScore(tx, d.UtilisateurID, pointsDepotRecupere, "Dépôt récupéré"); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Après la validation de la transaction : actions annexes dont l'échec ne doit pas annuler
	// le changement de statut (alertes, PDF, notification).
	if entree.Statut == "deposee" {
		s.declencherAlertesCollecte(d)
	}
	if entree.Statut == "validee" {
		archiverAutomatiquement(fmt.Sprintf("bon du dépôt %d", d.ID), func() (int, error) {
			return s.genererBonDepot(d.ID, appelantID)
		})
	}

	titresStatut := map[string]string{
		"validee":   "Dépôt validé",
		"deposee":   "Objet déposé",
		"recuperee": "Objet récupéré",
	}
	messagesStatut := map[string]string{
		"validee":   "Ta demande de dépôt a été validée.",
		"deposee":   "Ton objet a bien été enregistré comme déposé.",
		"recuperee": "Ton objet a été récupéré. Tes points ont été ajoutés.",
	}
	notifierAvecLien(d.UtilisateurID, titresStatut[entree.Statut], messagesStatut[entree.Statut], "depots")

	envoyerJSON(w, http.StatusOK, d)
}

// verifierConteneurDisponible vérifie, dans la transaction de validation, que le dépôt a
// un conteneur qui n'est ni en maintenance ni déjà réservé ou occupé par un autre dépôt
// (validé ou déposé). Il renvoie un message d'erreur, ou une chaîne vide si le conteneur est libre.
//
// La ligne du conteneur est verrouillée (FOR UPDATE) jusqu'à la fin de la transaction, pour que
// deux validations simultanées ne puissent pas réserver le même conteneur.
func verifierConteneurDisponible(tx *sql.Tx, depotID int) string {
	var conteneurID sql.NullInt64
	if err := tx.QueryRow("SELECT conteneur_id FROM depots WHERE id = $1", depotID).Scan(&conteneurID); err != nil {
		return "dépôt introuvable"
	}
	if !conteneurID.Valid {
		return "aucun conteneur n'est associé à ce dépôt"
	}

	var statut string
	if err := tx.QueryRow("SELECT statut FROM conteneurs WHERE id = $1 FOR UPDATE", conteneurID.Int64).Scan(&statut); err != nil {
		return "conteneur introuvable"
	}
	if statut == "maintenance" {
		return "ce conteneur est en maintenance"
	}

	var occupe bool
	err := tx.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM depots WHERE conteneur_id = $1 AND statut IN ('validee', 'deposee'))`,
		conteneurID.Int64).Scan(&occupe)
	if err != nil {
		return "erreur serveur"
	}
	if occupe {
		return "ce conteneur est déjà réservé ou occupé par un autre objet"
	}
	return ""
}

// gererListeDepots traite GET /api/depots, réservé aux salariés et aux administrateurs.
// Il renvoie tous les dépôts du plus ancien au plus récent (ordre de traitement) ; le paramètre
// facultatif ?statut= limite la liste à un statut.
func (s *Serveur) gererListeDepots(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleSalarie, roleAdministrateur); !ok {
		return
	}

	requete := `SELECT ` + colonnesDepot + ` FROM depots`
	args := []any{}
	if statut := r.URL.Query().Get("statut"); statut != "" {
		requete += ` WHERE statut = $1`
		args = append(args, statut)
	}
	requete += ` ORDER BY date_demande ASC`

	lignes, err := s.db.Query(requete, args...)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	depots := make([]Depot, 0)
	for lignes.Next() {
		var d Depot
		if err := scannerDepot(lignes, &d); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		depots = append(depots, d)
	}

	envoyerJSON(w, http.StatusOK, depots)
}
