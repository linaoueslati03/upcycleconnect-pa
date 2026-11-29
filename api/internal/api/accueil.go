package api

import (
	"database/sql"
	"net/http"
	"time"
)

// Ce fichier fournit les données de la page d'accueil publique (front/index.php) : quelques chiffres, les dernières annonces en ligne,
// les prochains rendez-vous publiés, les dernières discussions publiques du forum et les derniers projets partagés.
// Route ouverte à tous : ni e-mail ni identifiant d'utilisateur ; seuls les projets partagés portent le nom public
// de leur auteur (prénom et initiale), comme dans la galerie /projets.

// Nombre maximal d'éléments affichés dans chaque bloc de la page d'accueil.
const (
	nombreAnnoncesAccueil   = 6
	nombreRendezVousAccueil = 3
	nombreSujetsAccueil     = 3
)

// ChiffresAccueil regroupe les compteurs affichés en haut de la page d'accueil : membres
// actifs (particuliers et professionnels), objets récupérés en conteneur, annonces en ligne
// et rendez-vous publiés à venir.
type ChiffresAccueil struct {
	Membres          int `json:"membres"`
	ObjetsRecuperes  int `json:"objets_recuperes"`
	AnnoncesEnLigne  int `json:"annonces_en_ligne"`
	RendezVousAVenir int `json:"rendez_vous_a_venir"`
}

// AnnonceAccueil est le résumé d'une annonce en ligne affiché sur l'accueil, sans
// information sur son auteur. Photo est l'identifiant de sa première photo (à charger via
// GET /api/annonces/photos/{id}), ou null si elle n'en a pas.
type AnnonceAccueil struct {
	ID               int       `json:"id"`
	Titre            string    `json:"titre"`
	Type             string    `json:"type"`
	Prix             *float64  `json:"prix"`
	CategorieCode    *string   `json:"categorie_code"`
	CategorieLibelle *string   `json:"categorie_libelle"`
	Localisation     *string   `json:"localisation"`
	DateCreation     time.Time `json:"date_creation"`
	Photo            *int      `json:"photo"`
}

// RendezVousAccueil est une offre publiée à venir. Type vaut "formation", "atelier"
// ou "evenement" et indique la table d'origine de l'identifiant.
type RendezVousAccueil struct {
	Type      string    `json:"type"`
	ID        int       `json:"id"`
	Titre     string    `json:"titre"`
	DateDebut time.Time `json:"date_debut"`
	Lieu      *string   `json:"lieu"`
}

// SujetAccueil est une discussion publique du forum, présentée sans son auteur.
// NbReponses ne compte pas le message d'ouverture du sujet.
type SujetAccueil struct {
	ID             int       `json:"id"`
	Titre          string    `json:"titre"`
	Categorie      string    `json:"categorie"`
	NbReponses     int       `json:"nb_reponses"`
	DernierMessage time.Time `json:"dernier_message"`
}

// Accueil est la réponse complète de GET /api/accueil. Les listes sont initialisées
// vides pour être renvoyées en [] (et non null) quand il n'y a rien à afficher.
type Accueil struct {
	Chiffres   ChiffresAccueil     `json:"chiffres"`
	Annonces   []AnnonceAccueil    `json:"annonces"`
	RendezVous []RendezVousAccueil `json:"rendez_vous"`
	Sujets     []SujetAccueil      `json:"sujets"`
	Projets    []ResumeProjet      `json:"projets"`
}

// gererAccueil traite GET /api/accueil, ouverte à tous sans connexion. Elle renvoie
// un [Accueil] : chiffres clés, dernières annonces en ligne, prochains rendez-vous publiés,
// dernières discussions publiques du forum et derniers projets partagés. Elle répond 500
// si l'une des requêtes échoue.
func (s *Serveur) gererAccueil(w http.ResponseWriter, r *http.Request) {
	accueil := Accueil{Annonces: make([]AnnonceAccueil, 0), RendezVous: make([]RendezVousAccueil, 0),
		Sujets: make([]SujetAccueil, 0)}

	// 1. Chiffres : membres actifs (particuliers et professionnels), objets récupérés en conteneur,
	//    annonces en ligne et rendez-vous publiés à venir
	err := s.db.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM utilisateurs u JOIN roles r ON r.id = u.role_id
				WHERE r.code IN ('particulier', 'professionnel') AND u.statut = 'actif'),
			(SELECT COUNT(*) FROM depots WHERE statut = 'recuperee'),
			(SELECT COUNT(*) FROM annonces WHERE statut = 'en_ligne'),
			(SELECT COUNT(*) FROM (
				SELECT date_debut FROM formations WHERE statut = 'publie'
				UNION ALL SELECT date_debut FROM ateliers WHERE statut = 'publie'
				UNION ALL SELECT date_debut FROM evenements WHERE statut = 'publie'
			) offres WHERE date_debut > now())`,
	).Scan(&accueil.Chiffres.Membres, &accueil.Chiffres.ObjetsRecuperes,
		&accueil.Chiffres.AnnoncesEnLigne, &accueil.Chiffres.RendezVousAVenir)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// 2. Dernières annonces en ligne
	lignes, err := s.db.Query(`
		SELECT a.id, a.titre, a.type, a.prix, c.code, c.libelle, a.localisation, a.date_creation,
		       (SELECT ph.id FROM photos_annonce ph WHERE ph.annonce_id = a.id ORDER BY ph.id LIMIT 1)
		FROM annonces a
		LEFT JOIN categories_materiaux c ON c.id = a.categorie_id
		WHERE a.statut = 'en_ligne'
		ORDER BY a.date_creation DESC
		LIMIT $1`, nombreAnnoncesAccueil)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	for lignes.Next() {
		var a AnnonceAccueil
		var prix sql.NullFloat64
		var code, libelle, localisation sql.NullString
		var photo sql.NullInt64
		if err := lignes.Scan(&a.ID, &a.Titre, &a.Type, &prix, &code, &libelle, &localisation, &a.DateCreation, &photo); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if prix.Valid {
			a.Prix = &prix.Float64
		}
		if code.Valid {
			a.CategorieCode = &code.String
		}
		if libelle.Valid {
			a.CategorieLibelle = &libelle.String
		}
		if localisation.Valid && localisation.String != "" {
			a.Localisation = &localisation.String
		}
		a.Photo = entierOuNil(photo)
		accueil.Annonces = append(accueil.Annonces, a)
	}

	// 3. Prochains rendez-vous publiés (formations, ateliers, événements), du plus proche au plus lointain
	lignesRendezVous, err := s.db.Query(`
		SELECT type, id, titre, date_debut, lieu FROM (
			SELECT 'formation' AS type, id, titre, date_debut, lieu FROM formations WHERE statut = 'publie'
			UNION ALL SELECT 'atelier', id, titre, date_debut, lieu FROM ateliers WHERE statut = 'publie'
			UNION ALL SELECT 'evenement', id, titre, date_debut, lieu FROM evenements WHERE statut = 'publie'
		) offres
		WHERE date_debut > now()
		ORDER BY date_debut ASC
		LIMIT $1`, nombreRendezVousAccueil)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignesRendezVous.Close()
	for lignesRendezVous.Next() {
		var rdv RendezVousAccueil
		var lieu sql.NullString
		if err := lignesRendezVous.Scan(&rdv.Type, &rdv.ID, &rdv.Titre, &rdv.DateDebut, &lieu); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if lieu.Valid && lieu.String != "" {
			rdv.Lieu = &lieu.String
		}
		accueil.RendezVous = append(accueil.RendezVous, rdv)
	}

	// 4. Dernières discussions publiques du forum (sujets validés ouverts à tous), les plus actives récemment d'abord
	lignesSujets, err := s.db.Query(`
		SELECT f.id, f.titre, c.code, GREATEST(COALESCE(st.nb, 0) - 1, 0), COALESCE(st.dernier, f.created_at)
		FROM forum_sujets f
		JOIN forum_categories c ON c.id = f.categorie_id
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS nb, MAX(m.created_at) AS dernier
			FROM forum_messages m WHERE m.sujet_id = f.id AND m.statut = 'visible'
		) st ON true
		WHERE f.statut = 'valide' AND f.visibilite = 'public'
		ORDER BY COALESCE(st.dernier, f.created_at) DESC, f.id DESC
		LIMIT $1`, nombreSujetsAccueil)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignesSujets.Close()
	for lignesSujets.Next() {
		var sujet SujetAccueil
		if err := lignesSujets.Scan(&sujet.ID, &sujet.Titre, &sujet.Categorie, &sujet.NbReponses, &sujet.DernierMessage); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		accueil.Sujets = append(accueil.Sujets, sujet)
	}

	// 5. Derniers projets partagés (bloc « Ils l'ont fait »)
	accueil.Projets, err = s.derniersProjetsPartages()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, accueil)
}
