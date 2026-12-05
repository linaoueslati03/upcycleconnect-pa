package api

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

// EntreePlanning est une offre (formation, atelier ou événement) à laquelle
// l'utilisateur est inscrit. Type vaut "formation", "atelier" ou "evenement" et
// OffreID est l'identifiant de l'offre dans la table correspondante ;
// Description, DateFin et Lieu valent nil s'ils ne sont pas renseignés.
type EntreePlanning struct {
	InscriptionID int        `json:"inscription_id"`
	Type          string     `json:"type"`
	OffreID       int        `json:"offre_id"`
	Titre         string     `json:"titre"`
	Description   *string    `json:"description"`
	DateDebut     time.Time  `json:"date_debut"`
	DateFin       *time.Time `json:"date_fin"`
	Lieu          *string    `json:"lieu"`
}

// gererMonPlanning traite GET /api/moi/planning : pour l'utilisateur connecté
// (tout rôle), elle renvoie les formations, ateliers et événements auxquels il
// est inscrit, triés par date de début. Elle répond 401 sans connexion.
//
// Les inscriptions sont dans une seule table (type_offre + offre_id) : chaque
// type d'offre est joint séparément, puis les trois résultats sont réunis par
// UNION ALL.
func (s *Serveur) gererMonPlanning(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	requete := `
		SELECT i.id, 'formation', f.id, f.titre, f.description, f.date_debut, f.date_fin, f.lieu
			FROM inscriptions i JOIN formations f ON i.offre_id = f.id AND i.type_offre = 'formation'
			WHERE i.utilisateur_id = $1
		UNION ALL
		SELECT i.id, 'atelier', a.id, a.titre, a.description, a.date_debut, a.date_fin, a.lieu
			FROM inscriptions i JOIN ateliers a ON i.offre_id = a.id AND i.type_offre = 'atelier'
			WHERE i.utilisateur_id = $1
		UNION ALL
		SELECT i.id, 'evenement', e.id, e.titre, e.description, e.date_debut, e.date_fin, e.lieu
			FROM inscriptions i JOIN evenements e ON i.offre_id = e.id AND i.type_offre = 'evenement'
			WHERE i.utilisateur_id = $1
		ORDER BY date_debut ASC`

	lignes, err := s.db.Query(requete, utilisateurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	planning := make([]EntreePlanning, 0)
	for lignes.Next() {
		var e EntreePlanning
		var description, lieu sql.NullString
		var dateFin sql.NullTime

		if err := lignes.Scan(&e.InscriptionID, &e.Type, &e.OffreID, &e.Titre, &description, &e.DateDebut, &dateFin, &lieu); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if description.Valid {
			e.Description = &description.String
		}
		if dateFin.Valid {
			e.DateFin = &dateFin.Time
		}
		if lieu.Valid {
			e.Lieu = &lieu.String
		}

		planning = append(planning, e)
	}

	envoyerJSON(w, http.StatusOK, planning)
}

// EntreePlanningSalarie est un événement ou un atelier dont le salarié s'occupe,
// avec son statut de validation.
type EntreePlanningSalarie struct {
	Type      string     `json:"type"`
	ID        int        `json:"id"`
	Titre     string     `json:"titre"`
	DateDebut time.Time  `json:"date_debut"`
	DateFin   *time.Time `json:"date_fin"`
	Lieu      *string    `json:"lieu"`
	Statut    string     `json:"statut"`
}

// gererPlanningSalarie traite GET /api/salaries/planning (salarié uniquement) :
// elle renvoie, triés par date de début, les événements que le salarié a créés
// ou auxquels il est affecté, les ateliers qu'il a créés, dont il est
// responsable ou intervenant, et les formations qu'il a créées.
func (s *Serveur) gererPlanningSalarie(w http.ResponseWriter, r *http.Request) {
	salarieID, _, ok := s.exigerSalarie(w, r)
	if !ok {
		return
	}

	lignes, err := s.db.Query(`
		SELECT 'evenement', e.id, e.titre, e.date_debut, e.date_fin, e.lieu, e.statut
		FROM evenements e
		WHERE e.createur_id = $1
		   OR e.id IN (SELECT evenement_id FROM evenement_salarie WHERE salarie_id = $1)
		UNION ALL
		SELECT 'atelier', a.id, a.titre, a.date_debut, a.date_fin, a.lieu, a.statut
		FROM ateliers a
		WHERE a.createur_id = $1 OR a.responsable_id = $1
		   OR a.id IN (SELECT atelier_id FROM atelier_intervenant WHERE salarie_id = $1)
		UNION ALL
		SELECT 'formation', f.id, f.titre, f.date_debut, f.date_fin, f.lieu, f.statut
		FROM formations f
		WHERE f.createur_id = $1
		ORDER BY 4`, salarieID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	planning := make([]EntreePlanningSalarie, 0)
	for lignes.Next() {
		var e EntreePlanningSalarie
		if err := lignes.Scan(&e.Type, &e.ID, &e.Titre, &e.DateDebut, &e.DateFin, &e.Lieu, &e.Statut); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		planning = append(planning, e)
	}

	envoyerJSON(w, http.StatusOK, planning)
}

// EntreePlanningGlobal est une ligne du planning de toute la plateforme : une
// personne, sa participation à une offre ("inscrit" ou "anime") et l'offre.
type EntreePlanningGlobal struct {
	UtilisateurID int       `json:"utilisateur_id"`
	Personne      string    `json:"personne"`
	RoleID        int       `json:"role_id"`
	Participation string    `json:"participation"`
	Type          string    `json:"type"`
	OffreID       int       `json:"offre_id"`
	Titre         string    `json:"titre"`
	DateDebut     time.Time `json:"date_debut"`
	Lieu          *string   `json:"lieu"`
}

// gererPlanningsAdmin traite GET /api/admin/plannings (administrateur) : elle
// renvoie le planning de tous les utilisateurs, trié par date puis par nom.
//
// La première partie de la requête liste les inscriptions ("inscrit"), la
// seconde les animateurs ("anime") : créateur de l'offre, intervenant d'un
// atelier ou salarié affecté à un événement. Dans cette seconde partie, UNION
// (et non UNION ALL) supprime les doublons, par exemple un créateur également
// déclaré intervenant.
func (s *Serveur) gererPlanningsAdmin(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	lignes, err := s.db.Query(`
		SELECT u.id, u.prenom || ' ' || u.nom, u.role_id, 'inscrit', o.type, o.id, o.titre, o.date_debut, o.lieu
		FROM inscriptions i
		JOIN utilisateurs u ON u.id = i.utilisateur_id
		JOIN (
			SELECT 'formation' AS type, id, titre, date_debut, lieu FROM formations
			UNION ALL SELECT 'atelier', id, titre, date_debut, lieu FROM ateliers
			UNION ALL SELECT 'evenement', id, titre, date_debut, lieu FROM evenements
		) o ON o.type = i.type_offre AND o.id = i.offre_id
		UNION ALL
		SELECT u.id, u.prenom || ' ' || u.nom, u.role_id, 'anime', a.type, a.id, a.titre, a.date_debut, a.lieu
		FROM (
			SELECT 'formation' AS type, id, titre, date_debut, lieu, createur_id AS animateur_id FROM formations
			UNION SELECT 'atelier', id, titre, date_debut, lieu, createur_id FROM ateliers
			UNION SELECT 'atelier', a.id, a.titre, a.date_debut, a.lieu, ai.salarie_id
				FROM ateliers a JOIN atelier_intervenant ai ON ai.atelier_id = a.id
			UNION SELECT 'evenement', id, titre, date_debut, lieu, createur_id FROM evenements
			UNION SELECT 'evenement', e.id, e.titre, e.date_debut, e.lieu, es.salarie_id
				FROM evenements e JOIN evenement_salarie es ON es.evenement_id = e.id
		) a
		JOIN utilisateurs u ON u.id = a.animateur_id
		ORDER BY 8, 2`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	plannings := make([]EntreePlanningGlobal, 0)
	for lignes.Next() {
		var e EntreePlanningGlobal
		if err := lignes.Scan(&e.UtilisateurID, &e.Personne, &e.RoleID, &e.Participation, &e.Type, &e.OffreID,
			&e.Titre, &e.DateDebut, &e.Lieu); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		plannings = append(plannings, e)
	}

	envoyerJSON(w, http.StatusOK, plannings)
}

// Inscrit est une personne inscrite à une formation, un atelier ou un événement.
type Inscrit struct {
	Nom             string    `json:"nom"`
	Prenom          string    `json:"prenom"`
	Email           string    `json:"email"`
	DateInscription time.Time `json:"date_inscription"`
	StatutPaiement  string    `json:"statut_paiement"`
}

// gererInscritsOffre traite GET /api/salaries/offres/{type}/{id}/inscrits : la liste des inscrits
// d'une formation, d'un atelier ou d'un événement. Un salarié ne voit que les offres qu'il anime
// (les mêmes que dans son planning) ; l'administrateur les voit toutes.
func (s *Serveur) gererInscritsOffre(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleSalarie, roleAdministrateur)
	if !ok {
		return
	}
	_, role := s.roleConnecte(r)
	typeOffre := r.PathValue("type")
	offreID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || (typeOffre != "formation" && typeOffre != "atelier" && typeOffre != "evenement") {
		envoyerErreur(w, http.StatusBadRequest, "offre invalide")
		return
	}

	// Le salarié doit animer l'offre : créateur, responsable ou intervenant de l'atelier,
	// créateur ou salarié affecté à l'événement, créateur de la formation.
	if role == roleSalarie {
		var anime bool
		err := s.db.QueryRow(`
			SELECT CASE $1
				WHEN 'formation' THEN EXISTS (SELECT 1 FROM formations WHERE id = $2 AND createur_id = $3)
				WHEN 'atelier' THEN EXISTS (SELECT 1 FROM ateliers WHERE id = $2 AND (createur_id = $3 OR responsable_id = $3))
					OR EXISTS (SELECT 1 FROM atelier_intervenant WHERE atelier_id = $2 AND salarie_id = $3)
				ELSE EXISTS (SELECT 1 FROM evenements WHERE id = $2 AND createur_id = $3)
					OR EXISTS (SELECT 1 FROM evenement_salarie WHERE evenement_id = $2 AND salarie_id = $3)
			END`, typeOffre, offreID, utilisateurID).Scan(&anime)
		if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if !anime {
			envoyerErreur(w, http.StatusForbidden, "vous n'animez pas cette offre")
			return
		}
	}

	lignes, err := s.db.Query(`
		SELECT u.nom, u.prenom, u.email, i.date_inscription, i.statut_paiement
		FROM inscriptions i
		JOIN utilisateurs u ON u.id = i.utilisateur_id
		WHERE i.type_offre = $1 AND i.offre_id = $2
		ORDER BY u.nom, u.prenom`, typeOffre, offreID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	inscrits := make([]Inscrit, 0)
	for lignes.Next() {
		var i Inscrit
		if err := lignes.Scan(&i.Nom, &i.Prenom, &i.Email, &i.DateInscription, &i.StatutPaiement); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		inscrits = append(inscrits, i)
	}
	envoyerJSON(w, http.StatusOK, inscrits)
}
