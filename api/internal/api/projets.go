package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Projets d'upcycling (sujet : « documenter les étapes de transformation des objets et partager leurs créations
// avec la communauté » ; professionnels : « gestion, suivi et mise en avant des projets »).
//
// Un particulier ou un professionnel crée un projet, y ajoute des étapes (avant, pendant, après) avec jusqu'à
// 3 photos chacune, et peut le partager : il apparaît alors tout de suite dans la galerie publique /projets
// (le sujet ne demande pas de validation pour les projets, contrairement aux annonces).
// Mise en avant : une campagne publicitaire active qui cible le projet (Contrats & facturation des pros).
// Les photos sont stockées dans la base (table photos_projet) et servies par GET /api/projets/photos/{id}.

// Réglages des projets : photos par étape, taille des pages de la galerie, longueurs
// maximales (en caractères), nombre de projets montrés sur l'accueil et moment par défaut
// d'une étape.
//
// nomAuteurProjet est l'expression SQL du nom public de l'auteur (« Lina O. ») ;
// campagneActiveSQ est vraie quand une campagne publicitaire active cible le projet,
// c'est-à-dire quand le projet est mis en avant.
const (
	photosParEtape   = 3
	projetsParPage   = 12
	titreProjetMax   = 150
	titreEtapeMax    = 120
	texteProjetMax   = 5000
	projetsAccueil   = 4
	momentParDefaut  = "pendant"
	nomAuteurProjet  = `u.prenom || ' ' || LEFT(u.nom, 1) || '.'`
	campagneActiveSQ = `EXISTS (SELECT 1 FROM campagnes_publicitaires c
		WHERE c.cible_type = 'projet' AND c.cible_id = p.id AND c.statut = 'active')`
)

// momentsEtape liste les moments autorisés pour une étape (sans accent, comme en base).
var (
	momentsEtape = map[string]bool{"avant": true, "pendant": true, "apres": true}
)

// ResumeProjet est un projet tel qu'il apparaît dans une liste (galerie, mes projets,
// accueil) : PhotoAvant et PhotoApres sont les identifiants des photos de couverture
// (nuls si le projet n'a pas de photo), MisEnAvant signale une campagne active.
//
// Le champ auteurID n'est pas exporté, donc jamais envoyé dans le JSON.
type ResumeProjet struct {
	ID            int       `json:"id"`
	Titre         string    `json:"titre"`
	Description   string    `json:"description"`
	PartagePublic bool      `json:"partage_public"`
	DateCreation  time.Time `json:"date_creation"`
	NbVues        int       `json:"nb_vues"`
	Materiau      *string   `json:"materiau"`
	Auteur        string    `json:"auteur"`
	RoleAuteur    string    `json:"role_auteur"`
	Mien          bool      `json:"mien"`
	NbEtapes      int       `json:"nb_etapes"`
	PhotoAvant    *int      `json:"photo_avant"`
	PhotoApres    *int      `json:"photo_apres"`
	MisEnAvant    bool      `json:"mis_en_avant"`
	auteurID      int
}

// EtapeProjet est une étape d'un projet, avec les identifiants de ses photos.
type EtapeProjet struct {
	ID          int       `json:"id"`
	Titre       string    `json:"titre"`
	Description string    `json:"description"`
	Moment      string    `json:"moment"` // la frise est triée par moment (avant, pendant, après), puis dans l'ordre d'ajout
	Ordre       int       `json:"ordre"`
	Date        time.Time `json:"date"`
	Photos      []int     `json:"photos"`
}

// DetailProjet est la réponse de GET /api/projets/{id} : le résumé du projet, la carte de
// son auteur (date d'inscription, nombre de projets partagés) et la frise des étapes.
type DetailProjet struct {
	ResumeProjet
	MembreDepuis    time.Time     `json:"membre_depuis"`
	NbProjetsAuteur int           `json:"nb_projets_auteur"`
	Etapes          []EtapeProjet `json:"etapes"`
}

// ListeProjets est la réponse paginée de la galerie publique.
type ListeProjets struct {
	Projets []ResumeProjet `json:"projets"`
	Total   int            `json:"total"`
	Page    int            `json:"page"`
	ParPage int            `json:"par_page"`
}

// ProjetEntree est le corps JSON attendu pour créer ou modifier un projet. Materiau est le
// code d'une catégorie de matériaux, ou une chaîne vide pour n'en indiquer aucun.
type ProjetEntree struct {
	Titre         string `json:"titre"`
	Description   string `json:"description"`
	PartagePublic bool   `json:"partage_public"`
	Materiau      string `json:"materiau"`
}

// requeteProjets est la requête de base des projets, à compléter par une clause WHERE.
// Elle renvoie chaque projet avec son auteur, son matériau, son nombre d'étapes, la photo
// « avant » (première photo d'une étape « avant », sinon la toute première) et la photo
// « après » (dernière photo d'une étape « après », sinon la dernière), l'indicateur de mise
// en avant et, en dernière colonne, le nombre total de lignes pour la pagination.
const requeteProjets = `
	SELECT p.id, p.titre, p.description, p.partage_public, p.date_creation, p.nb_vues, p.utilisateur_id,
	       m.code, ` + nomAuteurProjet + `, r.code,
	       (SELECT COUNT(*) FROM etapes_projet e WHERE e.projet_id = p.id),
	       (SELECT ph.id FROM photos_projet ph JOIN etapes_projet e ON e.id = ph.etape_id WHERE e.projet_id = p.id
	         ORDER BY (e.moment = 'avant') DESC, e.ordre, e.id, ph.id LIMIT 1),
	       (SELECT ph.id FROM photos_projet ph JOIN etapes_projet e ON e.id = ph.etape_id WHERE e.projet_id = p.id
	         ORDER BY (e.moment = 'apres') DESC, e.ordre DESC, e.id DESC, ph.id DESC LIMIT 1),
	       ` + campagneActiveSQ + `,
	       COUNT(*) OVER ()
	FROM projets_upcycling p
	JOIN utilisateurs u ON u.id = p.utilisateur_id
	JOIN roles r ON r.id = u.role_id
	LEFT JOIN categories_materiaux m ON m.id = p.materiau_id`

// scannerResumeProjet lit une ligne produite par [requeteProjets] et renvoie le projet et le
// nombre total de lignes. Mien est calculé d'après lecteurID (0 pour un visiteur).
func scannerResumeProjet(ligne interface{ Scan(...any) error }, lecteurID int) (ResumeProjet, int, error) {
	var p ResumeProjet
	var materiau sql.NullString
	var avant, apres sql.NullInt64
	var total int
	err := ligne.Scan(&p.ID, &p.Titre, &p.Description, &p.PartagePublic, &p.DateCreation, &p.NbVues, &p.auteurID,
		&materiau, &p.Auteur, &p.RoleAuteur, &p.NbEtapes, &avant, &apres, &p.MisEnAvant, &total)
	if materiau.Valid {
		p.Materiau = &materiau.String
	}
	p.PhotoAvant = entierOuNil(avant)
	p.PhotoApres = entierOuNil(apres)
	p.Mien = lecteurID != 0 && p.auteurID == lecteurID
	return p, total, err
}

// listerProjets exécute [requeteProjets] avec la condition WHERE donnée et la suite de la
// requête (ORDER BY, LIMIT…), et renvoie les projets et leur nombre total.
//
// condition et suite sont collées telles quelles dans le SQL : elles ne doivent contenir que
// du texte écrit dans le code, les valeurs venant de l'utilisateur passant par parametres.
func (s *Serveur) listerProjets(condition string, parametres []any, suite string, lecteurID int) ([]ResumeProjet, int, error) {
	lignes, err := s.db.Query(requeteProjets+" WHERE "+condition+" "+suite, parametres...)
	if err != nil {
		return nil, 0, err
	}
	defer lignes.Close()
	projets := make([]ResumeProjet, 0)
	total := 0
	for lignes.Next() {
		p, n, err := scannerResumeProjet(lignes, lecteurID)
		if err != nil {
			return nil, 0, err
		}
		total = n
		projets = append(projets, p)
	}
	return projets, total, lignes.Err()
}

// materiauDuCode renvoie l'identifiant de la catégorie de matériaux qui porte ce code, ou
// nil pour un code vide (aucun matériau). Elle renvoie [errMateriauInvalide] si le code
// n'existe pas.
func (s *Serveur) materiauDuCode(code string) (*int, error) {
	if code == "" {
		return nil, nil
	}
	var id int
	err := s.db.QueryRow("SELECT id FROM categories_materiaux WHERE code = $1", code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errMateriauInvalide
	}
	return &id, err
}

// errMateriauInvalide signale un code de matériau inconnu ; les handlers la transforment en 400.
var errMateriauInvalide = errors.New("matériau invalide")

// lireProjetEntree décode et vérifie le corps JSON d'un projet : titre obligatoire d'au plus
// [titreProjetMax] caractères, description d'au plus [texteProjetMax]. En cas d'erreur, elle
// répond elle-même 400 et renvoie false.
func lireProjetEntree(w http.ResponseWriter, r *http.Request) (ProjetEntree, bool) {
	var entree ProjetEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return entree, false
	}
	entree.Titre = strings.TrimSpace(entree.Titre)
	entree.Description = strings.TrimSpace(entree.Description)
	if entree.Titre == "" || utf8.RuneCountInString(entree.Titre) > titreProjetMax ||
		utf8.RuneCountInString(entree.Description) > texteProjetMax {
		envoyerErreur(w, http.StatusBadRequest,
			fmt.Sprintf("titre obligatoire (%d caractères au plus), description de %d caractères au plus", titreProjetMax, texteProjetMax))
		return entree, false
	}
	return entree, true
}

// gererGalerieProjets traite GET /api/projets?materiau=&q=&page=, la galerie publique des
// projets partagés, ouverte à tous.
//
// La recherche porte sur le titre et la description. Les projets mis en avant (campagne
// active) passent en premier, puis les plus récents.
func (s *Serveur) gererGalerieProjets(w http.ResponseWriter, r *http.Request) {
	lecteurID, _ := s.roleConnecte(r)
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	recherche := echappementLike.Replace(strings.TrimSpace(r.URL.Query().Get("q")))
	materiau := r.URL.Query().Get("materiau")

	projets, total, err := s.listerProjets(
		`p.partage_public AND ($1 = '' OR m.code = $1)
		 AND ($2 = '' OR p.titre ILIKE '%' || $2 || '%' OR p.description ILIKE '%' || $2 || '%')`,
		[]any{materiau, recherche, projetsParPage, (page - 1) * projetsParPage},
		"ORDER BY "+campagneActiveSQ+" DESC, p.date_creation DESC, p.id DESC LIMIT $3 OFFSET $4", lecteurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusOK, ListeProjets{Projets: projets, Total: total, Page: page, ParPage: projetsParPage})
}

// gererMesProjets traite GET /api/moi/projets : tous les projets de l'utilisateur connecté,
// partagés ou non, du plus récent au plus ancien. Renvoie 401 sans connexion.
func (s *Serveur) gererMesProjets(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	projets, _, err := s.listerProjets("p.utilisateur_id = $1", []any{utilisateurID},
		"ORDER BY p.date_creation DESC, p.id DESC", utilisateurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusOK, projets)
}

// derniersProjetsPartages renvoie les [projetsAccueil] derniers projets partagés, pour le
// bloc « Ils l'ont fait » de la page d'accueil.
func (s *Serveur) derniersProjetsPartages() ([]ResumeProjet, error) {
	projets, _, err := s.listerProjets("p.partage_public", nil,
		fmt.Sprintf("ORDER BY p.date_creation DESC, p.id DESC LIMIT %d", projetsAccueil), 0)
	return projets, err
}

// gererCreationProjet traite POST /api/projets, réservée aux particuliers, professionnels et
// administrateurs.
//
// Un projet partagé apparaît tout de suite dans la galerie, sans validation. Renvoie 201 et
// le projet créé, 400 si le titre, la description ou le matériau est invalide.
func (s *Serveur) gererCreationProjet(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleParticulier, roleProfessionnel, roleAdministrateur)
	if !ok {
		return
	}
	entree, ok := lireProjetEntree(w, r)
	if !ok {
		return
	}
	materiauID, err := s.materiauDuCode(entree.Materiau)
	if errors.Is(err, errMateriauInvalide) {
		envoyerErreur(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	var id int
	if err := s.db.QueryRow(`
		INSERT INTO projets_upcycling (utilisateur_id, titre, description, partage_public, materiau_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		utilisateurID, entree.Titre, entree.Description, entree.PartagePublic, materiauID,
	).Scan(&id); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	s.repondreProjet(w, http.StatusCreated, id, utilisateurID)
}

// repondreProjet relit un projet après sa création ou sa modification et l'envoie avec le
// code HTTP donné, pour que la réponse ait la même forme que dans les listes.
func (s *Serveur) repondreProjet(w http.ResponseWriter, code, projetID, lecteurID int) {
	projets, _, err := s.listerProjets("p.id = $1", []any{projetID}, "", lecteurID)
	if err != nil || len(projets) == 0 {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, code, projets[0])
}

// gererDetailProjet traite GET /api/projets/{id}.
//
// Un projet partagé est lisible par tous ; un projet privé, seulement par son auteur et par
// un administrateur (404 pour les autres, pour ne pas révéler son existence). Chaque
// ouverture par quelqu'un d'autre que l'auteur compte une vue. Les étapes sont triées par
// moment (avant, pendant, après), puis dans l'ordre d'ajout.
func (s *Serveur) gererDetailProjet(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	lecteurID, role := s.roleConnecte(r)

	projets, _, err := s.listerProjets("p.id = $1", []any{id}, "", lecteurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if len(projets) == 0 || (!projets[0].PartagePublic && !projets[0].Mien && role != roleAdministrateur) {
		envoyerErreur(w, http.StatusNotFound, "projet introuvable")
		return
	}
	detail := DetailProjet{ResumeProjet: projets[0], Etapes: make([]EtapeProjet, 0)}

	if !detail.Mien {
		if _, err := s.db.Exec("UPDATE projets_upcycling SET nb_vues = nb_vues + 1 WHERE id = $1", id); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		detail.NbVues++
	}

	if err := s.db.QueryRow(`
		SELECT u.date_creation, (SELECT COUNT(*) FROM projets_upcycling pp WHERE pp.utilisateur_id = u.id AND pp.partage_public)
		FROM utilisateurs u WHERE u.id = $1`, detail.auteurID).Scan(&detail.MembreDepuis, &detail.NbProjetsAuteur); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	lignes, err := s.db.Query(`
		SELECT e.id, e.titre, e.description, e.moment, e.ordre, e.date,
		       COALESCE((SELECT array_to_string(array_agg(ph.id ORDER BY ph.id), ',') FROM photos_projet ph WHERE ph.etape_id = e.id), '')
		FROM etapes_projet e WHERE e.projet_id = $1
		ORDER BY CASE e.moment WHEN 'avant' THEN 0 WHEN 'pendant' THEN 1 ELSE 2 END, e.ordre, e.id`, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	for lignes.Next() {
		var e EtapeProjet
		var photos string
		if err := lignes.Scan(&e.ID, &e.Titre, &e.Description, &e.Moment, &e.Ordre, &e.Date, &photos); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		e.Photos = make([]int, 0, photosParEtape)
		for _, morceau := range strings.Split(photos, ",") {
			if n, err := strconv.Atoi(morceau); err == nil {
				e.Photos = append(e.Photos, n)
			}
		}
		detail.Etapes = append(detail.Etapes, e)
	}
	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, detail)
}

// verifierProprietaireProjet vérifie que la personne connectée est l'auteur du projet ou un
// administrateur, et renvoie son identifiant. Sinon elle répond elle-même (401, 404 ou 403)
// et renvoie false.
func (s *Serveur) verifierProprietaireProjet(w http.ResponseWriter, r *http.Request, projetID int) (int, bool) {
	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return 0, false
	}

	var proprietaireID int
	err := s.db.QueryRow("SELECT utilisateur_id FROM projets_upcycling WHERE id = $1", projetID).Scan(&proprietaireID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "projet introuvable")
		return 0, false
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return 0, false
	}
	if proprietaireID != utilisateurID && role != roleAdministrateur {
		envoyerErreur(w, http.StatusForbidden, "vous n'êtes pas propriétaire de ce projet")
		return 0, false
	}

	return utilisateurID, true
}

// gererModificationProjet traite PUT /api/projets/{id}, réservée à l'auteur du projet et aux
// administrateurs. Le titre, la description, le partage et le matériau sont tous remplacés.
func (s *Serveur) gererModificationProjet(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	utilisateurID, ok := s.verifierProprietaireProjet(w, r, id)
	if !ok {
		return
	}
	entree, ok := lireProjetEntree(w, r)
	if !ok {
		return
	}
	materiauID, err := s.materiauDuCode(entree.Materiau)
	if errors.Is(err, errMateriauInvalide) {
		envoyerErreur(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if _, err := s.db.Exec(`
		UPDATE projets_upcycling SET titre = $1, description = $2, partage_public = $3, materiau_id = $4 WHERE id = $5`,
		entree.Titre, entree.Description, entree.PartagePublic, materiauID, id); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	s.repondreProjet(w, http.StatusOK, id, utilisateurID)
}

// gererSuppressionProjet traite DELETE /api/projets/{id}, réservée à l'auteur du projet et
// aux administrateurs. Les étapes et leurs photos sont supprimées par la base (ON DELETE CASCADE).
func (s *Serveur) gererSuppressionProjet(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	if _, ok := s.verifierProprietaireProjet(w, r, id); !ok {
		return
	}

	if _, err := s.db.Exec("DELETE FROM projets_upcycling WHERE id = $1", id); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "projet supprimé"})
}

// gererCreationEtape traite POST /api/projets/{id}/etapes, réservée à l'auteur du projet et
// aux administrateurs.
//
// Le corps est un formulaire multipart avec titre, description, moment (avant, pendant ou
// apres ; « pendant » par défaut) et jusqu'à [photosParEtape] fichiers « photos » (JPG, PNG
// ou WebP de 5 Mo au plus chacun). L'étape et ses photos sont enregistrées dans une même
// transaction ; l'étape prend le numéro d'ordre suivant dans le projet. Renvoie 201 et l'étape.
func (s *Serveur) gererCreationEtape(w http.ResponseWriter, r *http.Request) {
	projetID, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	if _, ok := s.verifierProprietaireProjet(w, r, projetID); !ok {
		return
	}

	photos, ok := lirePhotosEnvoyees(w, r, photosParEtape)
	if !ok {
		return
	}

	titre := strings.TrimSpace(r.FormValue("titre"))
	description := strings.TrimSpace(r.FormValue("description"))
	moment := r.FormValue("moment")
	if moment == "" {
		moment = momentParDefaut
	}
	if titre == "" || utf8.RuneCountInString(titre) > titreEtapeMax || utf8.RuneCountInString(description) > texteProjetMax {
		envoyerErreur(w, http.StatusBadRequest, fmt.Sprintf("titre obligatoire (%d caractères au plus)", titreEtapeMax))
		return
	}
	if !momentsEtape[moment] {
		envoyerErreur(w, http.StatusBadRequest, "moment invalide (avant, pendant ou apres)")
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var e EtapeProjet
	if err := tx.QueryRow(`
		INSERT INTO etapes_projet (projet_id, titre, description, moment, ordre)
		VALUES ($1, $2, $3, $4, (SELECT COALESCE(MAX(ordre), 0) + 1 FROM etapes_projet WHERE projet_id = $1))
		RETURNING id, titre, description, moment, ordre, date`,
		projetID, titre, description, moment,
	).Scan(&e.ID, &e.Titre, &e.Description, &e.Moment, &e.Ordre, &e.Date); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	e.Photos = make([]int, 0, len(photos))
	for _, p := range photos {
		var id int
		if err := tx.QueryRow(
			"INSERT INTO photos_projet (etape_id, type_mime, contenu, taille) VALUES ($1, $2, $3, $4) RETURNING id",
			e.ID, p.typ, p.contenu, len(p.contenu),
		).Scan(&id); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		e.Photos = append(e.Photos, id)
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, e)
}

// gererSuppressionEtape traite DELETE /api/projets/{id}/etapes/{etape}, réservée à l'auteur
// du projet et aux administrateurs. Les photos de l'étape sont supprimées avec elle. Renvoie
// 404 si l'étape n'appartient pas à ce projet.
func (s *Serveur) gererSuppressionEtape(w http.ResponseWriter, r *http.Request) {
	projetID, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	etapeID, err := strconv.Atoi(r.PathValue("etape"))
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant d'étape invalide")
		return
	}
	if _, ok := s.verifierProprietaireProjet(w, r, projetID); !ok {
		return
	}
	resultat, err := s.db.Exec("DELETE FROM etapes_projet WHERE id = $1 AND projet_id = $2", etapeID, projetID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if n, _ := resultat.RowsAffected(); n == 0 {
		envoyerErreur(w, http.StatusNotFound, "étape introuvable")
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "étape supprimée"})
}

// gererPhotoProjet traite GET /api/projets/photos/{id} et renvoie l'image elle-même, pas du JSON.
//
// La photo d'un projet partagé est publique ; celle d'un projet privé n'est envoyée qu'à son
// auteur et aux administrateurs, qui la chargent avec leur jeton (404 pour les autres).
func (s *Serveur) gererPhotoProjet(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	var typ string
	var contenu []byte
	var partage bool
	var auteurID int
	err = s.db.QueryRow(`
		SELECT ph.type_mime, ph.contenu, p.partage_public, p.utilisateur_id
		FROM photos_projet ph
		JOIN etapes_projet e ON e.id = ph.etape_id
		JOIN projets_upcycling p ON p.id = e.projet_id
		WHERE ph.id = $1`, id).Scan(&typ, &contenu, &partage, &auteurID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "photo introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if !partage {
		lecteurID, role := s.roleConnecte(r)
		if lecteurID != auteurID && role != roleAdministrateur {
			envoyerErreur(w, http.StatusNotFound, "photo introuvable")
			return
		}
	}
	servirPhoto(w, typ, contenu, partage)
}
