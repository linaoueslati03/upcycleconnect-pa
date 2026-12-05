package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// tableOffre associe un type d'offre à sa table et à la colonne qui enregistre
// qui l'a validée.
type tableOffre struct {
	table      string
	validateur string
}

// tablesOffres fait correspondre le paramètre {type} de la route à la table de
// l'offre. Ces noms sont concaténés dans le SQL : la liste fermée empêche
// qu'un nom de table arbitraire venu du client se retrouve dans la requête.
// Pour un atelier, le validateur est enregistré dans responsable_id.
var tablesOffres = map[string]tableOffre{
	"formation": {table: "formations", validateur: "valide_par_id"},
	"atelier":   {table: "ateliers", validateur: "responsable_id"},
	"evenement": {table: "evenements", validateur: "valide_par_id"},
}

// OffreAValider est une formation, un atelier ou un événement en attente de
// validation, avec le nom de son créateur. Site ne concerne que les
// événements ; NbPlaces et Tarif ne concernent que les formations.
type OffreAValider struct {
	Type        string     `json:"type"`
	ID          int        `json:"id"`
	Titre       string     `json:"titre"`
	Description string     `json:"description"`
	DateDebut   time.Time  `json:"date_debut"`
	DateFin     *time.Time `json:"date_fin"`
	Lieu        string     `json:"lieu"`
	Site        *string    `json:"site"`
	NbPlaces    *int       `json:"nb_places"`
	Tarif       *float64   `json:"tarif"`
	Createur    string     `json:"createur"`
	CreatedAt   time.Time  `json:"created_at"`
}

// DecisionOffreEntree est le corps attendu par PUT /api/validations/{type}/{id} :
// Decision vaut "valider" ou "refuser", et Motif est obligatoire pour un refus.
type DecisionOffreEntree struct {
	Decision string `json:"decision"`
	Motif    string `json:"motif"`
}

// gererListeValidations traite GET /api/admin/validations (administrateur) : elle
// renvoie toutes les offres en attente de validation, des plus anciennes aux
// plus récentes (date de création). Les colonnes absentes d'un type d'offre
// sont remplacées par des NULL typés pour que les trois SELECT puissent être
// réunis par UNION ALL.
func (s *Serveur) gererListeValidations(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	lignes, err := s.db.Query(`
		SELECT 'formation', f.id, f.titre, COALESCE(f.description, ''), f.date_debut, f.date_fin, COALESCE(f.lieu, ''),
		       NULL::varchar, f.nb_places, f.tarif::float8, ` + nomComplet + `, f.created_at
		FROM formations f JOIN utilisateurs u ON u.id = f.createur_id
		WHERE f.statut = 'en_attente'
		UNION ALL
		SELECT 'atelier', a.id, a.titre, COALESCE(a.description, ''), a.date_debut, a.date_fin, COALESCE(a.lieu, ''),
		       NULL::varchar, NULL::int, NULL::float8, ` + nomComplet + `, a.created_at
		FROM ateliers a JOIN utilisateurs u ON u.id = a.createur_id
		WHERE a.statut = 'en_attente'
		UNION ALL
		SELECT 'evenement', e.id, e.titre, e.description, e.date_debut, e.date_fin, e.lieu,
		       e.site, NULL::int, NULL::float8, ` + nomComplet + `, e.created_at
		FROM evenements e JOIN utilisateurs u ON u.id = e.createur_id
		WHERE e.statut = 'en_attente'
		ORDER BY 12 ASC`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	offres := make([]OffreAValider, 0)
	for lignes.Next() {
		var o OffreAValider
		if err := lignes.Scan(&o.Type, &o.ID, &o.Titre, &o.Description, &o.DateDebut, &o.DateFin, &o.Lieu,
			&o.Site, &o.NbPlaces, &o.Tarif, &o.Createur, &o.CreatedAt); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		offres = append(offres, o)
	}

	envoyerJSON(w, http.StatusOK, offres)
}

// gererDecisionOffre traite PUT /api/validations/{type}/{id} : un administrateur
// valide (statut publie) ou refuse (statut refuse, avec motif) une offre en
// attente. C'est la seule route qui publie une offre : l'administrateur est le
// responsable des salariés, donc un salarié ne peut jamais valider une offre,
// pas même la sienne. Le créateur de l'offre est notifié ; à la validation, la
// fiche PDF de l'offre est archivée.
//
// Réponses : 401 sans connexion, 403 si l'appelant n'est pas administrateur, 400
// si le type, la décision ou le motif sont invalides, 404 si l'offre n'existe
// pas, 409 si elle n'est plus en attente.
func (s *Serveur) gererDecisionOffre(w http.ResponseWriter, r *http.Request) {
	validateurID, ok := s.exigerRole(w, r, roleAdministrateur)
	if !ok {
		return
	}

	offre, typeConnu := tablesOffres[r.PathValue("type")]
	if !typeConnu {
		envoyerErreur(w, http.StatusBadRequest, "type invalide (formation, atelier ou evenement attendu)")
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var entree DecisionOffreEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	entree.Motif = strings.TrimSpace(entree.Motif)

	var nouveauStatut string
	var motif *string
	switch entree.Decision {
	case "valider":
		nouveauStatut = "publie"
	case "refuser":
		if entree.Motif == "" {
			envoyerErreur(w, http.StatusBadRequest, "motif obligatoire pour un refus")
			return
		}
		nouveauStatut = "refuse"
		motif = &entree.Motif
	default:
		envoyerErreur(w, http.StatusBadRequest, "décision invalide (valider ou refuser attendu)")
		return
	}

	var createurID int
	var titre string

	err = s.db.QueryRow(
		"SELECT createur_id, titre FROM "+offre.table+" WHERE id = $1",
		id,
	).Scan(&createurID, &titre)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "offre introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// La condition statut = 'en_attente' empêche de décider deux fois : si
	// deux validateurs agissent en même temps, le second ne modifie aucune
	// ligne et reçoit 409.
	resultat, err := s.db.Exec(`
		UPDATE `+offre.table+` SET statut = $1, `+offre.validateur+` = $2, motif_refus = $3, updated_at = now()
		WHERE id = $4 AND statut = 'en_attente'`,
		nouveauStatut, validateurID, motif, id,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusConflict, "cette offre n'est pas en attente de validation")
		return
	}

	var titreNotification string
	var messageNotification string

	if nouveauStatut == "publie" {
		s.archiverFicheOffre(r.PathValue("type"), id, validateurID)
		titreNotification = "Offre publiée !"
		messageNotification = "Ton offre « " + titre + " » a été validée et publiée."
	} else {
		titreNotification = "Offre refusée"
		messageNotification = "Ton offre « " + titre + " » a été refusée. Motif : " + entree.Motif
	}

	notifierUtilisateur(createurID, titreNotification, messageNotification)

	envoyerJSON(w, http.StatusOK, map[string]string{"statut": nouveauStatut})
}
