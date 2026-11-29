package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// OffreCatalogue est une session (formation, atelier ou événement) telle qu'affichée sur la page
// Catalogue des particuliers.
//
// Tarif, NbPlaces, PlacesRestantes et Materiel (matériel à apporter) n'existent que pour
// les formations. Animateur est le créateur de l'offre, sous la forme « Prénom N. ».
// Inscrit, InscriptionID et AttestationID concernent la personne connectée (Inscrit vaut false
// sans connexion).
type OffreCatalogue struct {
	Type        string     `json:"type"`
	ID          int        `json:"id"`
	Titre       string     `json:"titre"`
	Description *string    `json:"description"`
	DateDebut   time.Time  `json:"date_debut"`
	DateFin     *time.Time `json:"date_fin"`
	Lieu        *string    `json:"lieu"`
	Tarif       *float64   `json:"tarif"`
	NbPlaces    *int       `json:"nb_places"`

	PlacesRestantes *int    `json:"places_restantes"`
	Materiel        *string `json:"materiel"`
	Animateur       string  `json:"animateur"`
	Inscrit         bool    `json:"inscrit"`
	InscriptionID   *int    `json:"inscription_id"`
	AttestationID   *int    `json:"attestation_id"`
}

// requeteCatalogue réunit les trois tables d'offres avec des colonnes communes (UNION ALL),
// en mettant NULL pour les colonnes propres aux formations.
//
// Paramètres : $1 est l'utilisateur connecté (0 pour un visiteur), $2 le type demandé ou une
// chaîne vide, $3 la vue (passees, ou autre chose pour les sessions à venir). Les places restantes
// sont le nombre de places moins le nombre d'inscriptions, et l'attestation est le document
// archivé pour l'inscription de la personne connectée.
const requeteCatalogue = `
	WITH offres AS (
		SELECT 'formation' AS type, id, titre, description, date_debut, date_fin, lieu, statut, createur_id,
		       tarif::float8 AS tarif, nb_places, materiel_necessaire AS materiel
			FROM formations
		UNION ALL
		SELECT 'atelier', id, titre, description, date_debut, date_fin, lieu, statut, createur_id, NULL, NULL, NULL
			FROM ateliers
		UNION ALL
		SELECT 'evenement', id, titre, description, date_debut, date_fin, lieu, statut, createur_id, NULL, NULL, NULL
			FROM evenements
	)
	SELECT o.type, o.id, o.titre, o.description, o.date_debut, o.date_fin, o.lieu, o.tarif, o.nb_places,
	       o.nb_places - (SELECT COUNT(*) FROM inscriptions ic WHERE ic.type_offre = o.type AND ic.offre_id = o.id),
	       o.materiel, u.prenom || ' ' || LEFT(u.nom, 1) || '.', i.id,
	       (SELECT d.id FROM documents d
	         WHERE d.type_document = 'attestation_inscription' AND d.inscription_id = i.id LIMIT 1)
	FROM offres o
	JOIN utilisateurs u ON u.id = o.createur_id
	LEFT JOIN inscriptions i ON i.type_offre = o.type AND i.offre_id = o.id AND i.utilisateur_id = $1
	WHERE ($2 = '' OR o.type = $2)
	  AND (($3 = 'passees' AND i.id IS NOT NULL AND o.date_debut <= now())
	    OR ($3 <> 'passees' AND o.statut = 'publie' AND o.date_debut > now()))
	ORDER BY CASE WHEN $3 = 'passees' THEN NULL ELSE o.date_debut END ASC,
	         CASE WHEN $3 = 'passees' THEN o.date_debut END DESC,
	         o.type, o.id`

// gererCatalogue traite GET /api/catalogue (catalogue des formations, ateliers et événements).
//
//   - Sans paramètre : sessions publiées à venir, de la plus proche à la plus lointaine.
//     Ouvert à tous : sans connexion, la liste reste lisible.
//   - ?vue=passees : sessions déjà commencées auxquelles la personne connectée était inscrite,
//     de la plus récente à la plus ancienne, avec leur attestation (401 sans connexion).
//   - ?type=formation, atelier ou evenement : limite la liste à un type.
func (s *Serveur) gererCatalogue(w http.ResponseWriter, r *http.Request) {
	utilisateurID, _ := s.roleConnecte(r)
	typeFiltre := r.URL.Query().Get("type")
	vue := r.URL.Query().Get("vue")
	if vue == "passees" && utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	lignes, err := s.db.Query(requeteCatalogue, utilisateurID, typeFiltre, vue)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	offres := make([]OffreCatalogue, 0)
	for lignes.Next() {
		var o OffreCatalogue
		var description, lieu, materiel sql.NullString
		var dateFin sql.NullTime
		var tarif sql.NullFloat64
		var nbPlaces, placesRestantes, inscriptionID, attestationID sql.NullInt64

		if err := lignes.Scan(&o.Type, &o.ID, &o.Titre, &description, &o.DateDebut, &dateFin, &lieu, &tarif,
			&nbPlaces, &placesRestantes, &materiel, &o.Animateur, &inscriptionID, &attestationID); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		o.Description = texteOuNil(description)
		o.Lieu = texteOuNil(lieu)
		o.Materiel = texteOuNil(materiel)
		if dateFin.Valid {
			o.DateFin = &dateFin.Time
		}
		if tarif.Valid {
			o.Tarif = &tarif.Float64
		}
		o.NbPlaces = entierOuNil(nbPlaces)
		o.PlacesRestantes = entierOuNil(placesRestantes)
		// Les inscriptions peuvent dépasser la capacité (par exemple si le nombre de places a été
		// réduit après coup) : on affiche alors 0 place restante plutôt qu'un nombre négatif.
		if o.PlacesRestantes != nil && *o.PlacesRestantes < 0 {
			zero := 0
			o.PlacesRestantes = &zero
		}
		o.InscriptionID = entierOuNil(inscriptionID)
		o.AttestationID = entierOuNil(attestationID)
		o.Inscrit = o.InscriptionID != nil
		offres = append(offres, o)
	}
	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, offres)
}

// Texte facultatif : nil si absent ou vide
// texteOuNil renvoie nil pour un texte facultatif absent ou vide (espaces seuls compris),
// et un pointeur vers le texte sinon.
func texteOuNil(valeur sql.NullString) *string {
	if !valeur.Valid || strings.TrimSpace(valeur.String) == "" {
		return nil
	}
	return &valeur.String
}

// entierOuNil renvoie nil pour un entier NULL, et un pointeur vers sa valeur sinon.
func entierOuNil(valeur sql.NullInt64) *int {
	if !valeur.Valid {
		return nil
	}
	v := int(valeur.Int64)
	return &v
}

// InscriptionEntree est le corps JSON de POST /api/inscriptions. TypeOffre vaut formation,
// atelier ou evenement.
type InscriptionEntree struct {
	TypeOffre string `json:"type_offre"`
	OffreID   int    `json:"offre_id"`
}

// Inscription représente l'inscription d'un particulier à une offre (table inscriptions).
// StatutPaiement et MontantPaye gardent la trace du paiement pour une formation payante.
type Inscription struct {
	ID              int       `json:"id"`
	UtilisateurID   int       `json:"utilisateur_id"`
	TypeOffre       string    `json:"type_offre"`
	OffreID         int       `json:"offre_id"`
	DateInscription time.Time `json:"date_inscription"`
	StatutPaiement  string    `json:"statut_paiement"`
	MontantPaye     float64   `json:"montant_paye"`
}

// tableParTypeOffre associe chaque type d'offre à sa table. Elle sert aussi de liste blanche :
// seuls ces noms de table sont concaténés dans les requêtes SQL.
var tableParTypeOffre = map[string]string{
	"formation": "formations",
	"atelier":   "ateliers",
	"evenement": "evenements",
}

// gererCreationInscription traite POST /api/inscriptions, réservé aux particuliers.
//
// L'offre doit être publiée et ne pas avoir commencé (400 sinon). Une formation payante est
// refusée avec 402 : elle passe par le paiement (POST /api/commandes). Il renvoie 409 si
// la personne est déjà inscrite ou s'il ne reste plus de place, et 404 si l'offre n'existe pas.
//
// Après l'inscription, la personne gagne des points, son attestation PDF est archivée et
// le créateur de l'offre est notifié. L'inscription est renvoyée avec le code 201.
func (s *Serveur) gererCreationInscription(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleParticulier)
	if !ok {
		return
	}

	var entree InscriptionEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	table, typeValide := tableParTypeOffre[entree.TypeOffre]
	if !typeValide {
		envoyerErreur(w, http.StatusBadRequest, "type_offre invalide (formation, atelier ou evenement attendu)")
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	// La ligne de l'offre reste verrouillée (FOR UPDATE) jusqu'à la fin de la transaction :
	// deux inscriptions simultanées ne peuvent pas prendre la dernière place en même temps.
	var statutOffre string
	var nbPlaces sql.NullInt64
	var dejaCommencee bool
	err = tx.QueryRow(
		"SELECT statut, "+placesColonne(entree.TypeOffre)+", date_debut <= now() FROM "+table+" WHERE id = $1 FOR UPDATE",
		entree.OffreID,
	).Scan(&statutOffre, &nbPlaces, &dejaCommencee)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "offre introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if statutOffre != "publie" {
		envoyerErreur(w, http.StatusBadRequest, "cette offre n'est pas publiée")
		return
	}
	if dejaCommencee {
		envoyerErreur(w, http.StatusBadRequest, "cette offre a déjà commencé")
		return
	}
	if entree.TypeOffre == "formation" {
		// Une formation payante passe par le paiement (POST /api/commandes), jamais par l'inscription directe
		var tarif sql.NullFloat64
		if err := tx.QueryRow("SELECT tarif FROM formations WHERE id = $1", entree.OffreID).Scan(&tarif); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if tarif.Valid && tarif.Float64 > 0 {
			envoyerErreur(w, http.StatusPaymentRequired, "cette formation est payante : passez par le paiement")
			return
		}
	}

	var createurOffreID int
	var titreOffre string
	if err := tx.QueryRow(
		"SELECT createur_id, titre FROM "+table+" WHERE id = $1",
		entree.OffreID,
	).Scan(&createurOffreID, &titreOffre); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	var dejaInscrit bool
	err = tx.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM inscriptions WHERE utilisateur_id = $1 AND type_offre = $2 AND offre_id = $3)",
		utilisateurID, entree.TypeOffre, entree.OffreID,
	).Scan(&dejaInscrit)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if dejaInscrit {
		envoyerErreur(w, http.StatusConflict, "vous êtes déjà inscrit à cette offre")
		return
	}

	if nbPlaces.Valid {
		var nbInscrits int
		err = tx.QueryRow(
			"SELECT COUNT(*) FROM inscriptions WHERE type_offre = $1 AND offre_id = $2",
			entree.TypeOffre, entree.OffreID,
		).Scan(&nbInscrits)
		if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if nbInscrits >= int(nbPlaces.Int64) {
			envoyerErreur(w, http.StatusConflict, "plus de places disponibles")
			return
		}
	}

	var ins Inscription
	err = tx.QueryRow(`
		INSERT INTO inscriptions (utilisateur_id, type_offre, offre_id)
		VALUES ($1, $2, $3)
		RETURNING id, utilisateur_id, type_offre, offre_id, date_inscription, statut_paiement, montant_paye`,
		utilisateurID, entree.TypeOffre, entree.OffreID,
	).Scan(&ins.ID, &ins.UtilisateurID, &ins.TypeOffre, &ins.OffreID, &ins.DateInscription, &ins.StatutPaiement, &ins.MontantPaye)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if err := ajouterPointsScore(tx, utilisateurID, pointsInscriptionOffre, "Inscription à une offre"); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	archiverAutomatiquement(fmt.Sprintf("attestation de l'inscription %d", ins.ID), func() (int, error) {
		return s.genererAttestation(ins.ID, utilisateurID)
	})

	if createurOffreID != utilisateurID {
		notifierUtilisateur(createurOffreID, "Nouvelle inscription", "Une personne vient de s'inscrire à ton offre « "+titreOffre+" ».")
	}

	envoyerJSON(w, http.StatusCreated, ins)
}

// placesColonne renvoie l'expression SQL du nombre de places d'un type d'offre. Seules
// les formations ont une capacité ; pour les ateliers et les événements, NULL signifie
// « sans limite ».
func placesColonne(typeOffre string) string {
	if typeOffre == "formation" {
		return "nb_places"
	}
	return "NULL"
}
