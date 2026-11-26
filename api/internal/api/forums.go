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

// Forum de la communauté, sur le modèle des forums classiques : des catégories (index), un tableau de sujets
// par catégorie (réponses, vues, dernier message, sujets épinglés en haut), et des messages avec la carte de leur auteur.
//
// Lecture ouverte à tous (page publique /forum), écriture réservée aux inscrits connectés.
// Chaque sujet est « public » (lisible aussi par les visiteurs) ou « membres » (réservé aux inscrits connectés).
// Un sujet n'apparaît qu'une fois validé par un salarié ou un administrateur (modération) ;
// en attendant, seul son auteur le voit. Les sujets des salariés et administrateurs sont publiés directement.
//
//   | sujet                 | visiteur          | membre connecté | auteur       | salarié / admin |
//   | public, validé        | lit               | lit, écrit      | lit, écrit   | lit, écrit      |
//   | membres, validé       | 401 (se connecter)| lit, écrit      | lit, écrit   | lit, écrit      |
//   | en attente            | 404               | 404             | lit          | lit             |
//   | refusé                | 404               | 404             | 404          | lit             |

const (
	delaiAntiSpamForum = 10 * time.Second
	sujetsParPage      = 20
	longueurTitreMax   = 150
	longueurMessageMax = 5000

	visibilitePublic  = "public"
	visibiliteMembres = "membres"
)

// Nom affiché publiquement : prénom et initiale du nom (« Lina O. »)
const nomAuteur = `u.prenom || ' ' || LEFT(u.nom, 1) || '.'`

var errSujetIntrouvable = errors.New("sujet introuvable")

type SujetForum struct {
	ID             int       `json:"id"`
	Titre          string    `json:"titre"`
	Auteur         string    `json:"auteur"`
	Mien           bool      `json:"mien"`
	Statut         string    `json:"statut"`
	Visibilite     string    `json:"visibilite"`
	Categorie      string    `json:"categorie"`
	Epingle        bool      `json:"epingle"`
	CreatedAt      time.Time `json:"created_at"`
	NbReponses     int       `json:"nb_reponses"`
	NbVues         int       `json:"nb_vues"`
	DernierMessage time.Time `json:"dernier_message"`
	DernierAuteur  string    `json:"dernier_auteur"`
	auteurID       int
}

type ListeSujetsForum struct {
	Sujets  []SujetForum `json:"sujets"`
	Total   int          `json:"total"`
	Page    int          `json:"page"`
	ParPage int          `json:"par_page"`
	// Nombre de sujets réservés aux membres, montré aux visiteurs (sans titre ni contenu)
	ReservesMembres int `json:"reserves_membres"`
}

// Un message et la carte de son auteur (comme sur un forum : rôle, date d'inscription, nombre de messages)
type MessageForum struct {
	ID           int       `json:"id"`
	Auteur       string    `json:"auteur"`
	Mien         bool      `json:"mien"`
	Contenu      string    `json:"contenu"`
	CreatedAt    time.Time `json:"created_at"`
	Role         string    `json:"role"`
	MembreDepuis time.Time `json:"membre_depuis"`
	NbMessages   int       `json:"nb_messages"`
}

// Une ligne de l'index du forum
type CategorieForum struct {
	Code          string     `json:"code"`
	NbSujets      int        `json:"nb_sujets"`
	NbMessages    int        `json:"nb_messages"`
	DernierSujet  *int       `json:"dernier_sujet_id"`
	DernierTitre  *string    `json:"dernier_titre"`
	DernierAuteur *string    `json:"dernier_auteur"`
	DernierLe     *time.Time `json:"dernier_le"`
}

type IndexForum struct {
	Categories      []CategorieForum `json:"categories"`
	NbSujets        int              `json:"nb_sujets"`
	NbMessages      int              `json:"nb_messages"`
	NbMembres       int              `json:"nb_membres"`
	DernierMembre   string           `json:"dernier_membre"`
	ReservesMembres int              `json:"reserves_membres"`
}

type DetailSujetForum struct {
	Sujet        SujetForum     `json:"sujet"`
	Messages     []MessageForum `json:"messages"`
	PeutRepondre bool           `json:"peut_repondre"`
}

type SujetEntree struct {
	Titre      string `json:"titre"`
	Contenu    string `json:"contenu"`
	Visibilite string `json:"visibilite"`
	Categorie  string `json:"categorie"`
}

type MessageEntree struct {
	Contenu string `json:"contenu"`
}

type SignalementEntree struct {
	Motif string `json:"motif"`
}

// Personne qui lit le forum : visiteur (ID 0) ou inscrit connecté, avec son rôle.
type lecteurForum struct {
	ID   int
	Role string
}

func (s *Serveur) lecteurForum(r *http.Request) lecteurForum {
	id, role := s.roleConnecte(r)
	return lecteurForum{ID: id, Role: role}
}

func (l lecteurForum) connecte() bool {
	return l.ID != 0
}

func (l lecteurForum) moderateur() bool {
	return l.Role == roleSalarie || l.Role == roleAdministrateur
}

// Droit de lire un sujet : 0 si autorisé, sinon le code HTTP à renvoyer
// (401 : sujet réservé aux membres, il faut se connecter ; 404 : sujet invisible pour cette personne).
func accesSujet(l lecteurForum, statut, visibilite string, auteurID int) int {
	if l.moderateur() {
		return 0
	}
	switch statut {
	case "valide":
		if visibilite == visibilitePublic || l.connecte() {
			return 0
		}
		return http.StatusUnauthorized
	case "en_attente":
		if l.connecte() && l.ID == auteurID {
			return 0
		}
	}
	return http.StatusNotFound
}

// Condition SQL des sujets listés pour ce lecteur. « param » est le numéro du paramètre $n à utiliser
// pour l'identifiant du lecteur ; renvoie aussi les valeurs à ajouter aux paramètres de la requête.
func filtreSujetsVisibles(l lecteurForum, param int) (string, []any) {
	if !l.connecte() {
		return "f.statut = 'valide' AND f.visibilite = 'public'", nil
	}
	return fmt.Sprintf("(f.statut = 'valide' OR (f.statut = 'en_attente' AND f.auteur_utilisateur_id = $%d))", param),
		[]any{l.ID}
}

// Sujets comptés dans l'index (validés seulement ; publics seulement pour un visiteur)
func filtreSujetsIndex(l lecteurForum) string {
	if !l.connecte() {
		return "f.statut = 'valide' AND f.visibilite = 'public'"
	}
	return "f.statut = 'valide'"
}

// Un titre ou un message : obligatoire, et pas plus long que « maximum » caractères.
func texteValide(texte string, maximum int) bool {
	texte = strings.TrimSpace(texte)
	return texte != "" && utf8.RuneCountInString(texte) <= maximum
}

// Recherche dans les titres : les caractères spéciaux de LIKE sont pris au pied de la lettre.
var echappementLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Sujets avec leur auteur, leur catégorie, leur nombre de réponses (messages visibles après le premier),
// leurs vues, et la date et l'auteur du dernier message.
const requeteSujets = `
	SELECT f.id, f.titre, ` + nomAuteur + `, f.auteur_utilisateur_id, f.statut, f.visibilite, c.code, f.epingle,
	       f.created_at, GREATEST(COALESCE(st.nb, 0) - 1, 0), f.nb_vues, COALESCE(st.dernier, f.created_at),
	       COALESCE(dm.auteur, ` + nomAuteur + `), COUNT(*) OVER ()
	FROM forum_sujets f
	JOIN utilisateurs u ON u.id = f.auteur_utilisateur_id
	JOIN forum_categories c ON c.id = f.categorie_id
	LEFT JOIN LATERAL (
		SELECT COUNT(*) AS nb, MAX(m.created_at) AS dernier
		FROM forum_messages m WHERE m.sujet_id = f.id AND m.statut = 'visible'
	) st ON true
	LEFT JOIN LATERAL (
		SELECT ua.prenom || ' ' || LEFT(ua.nom, 1) || '.' AS auteur
		FROM forum_messages m JOIN utilisateurs ua ON ua.id = m.auteur_utilisateur_id
		WHERE m.sujet_id = f.id AND m.statut = 'visible'
		ORDER BY m.created_at DESC, m.id DESC LIMIT 1
	) dm ON true`

func scannerSujet(ligne interface{ Scan(...any) error }, lecteurID int) (SujetForum, int, error) {
	var sujet SujetForum
	var total int
	err := ligne.Scan(&sujet.ID, &sujet.Titre, &sujet.Auteur, &sujet.auteurID, &sujet.Statut, &sujet.Visibilite,
		&sujet.Categorie, &sujet.Epingle, &sujet.CreatedAt, &sujet.NbReponses, &sujet.NbVues, &sujet.DernierMessage,
		&sujet.DernierAuteur, &total)
	sujet.Mien = lecteurID != 0 && sujet.auteurID == lecteurID
	return sujet, total, err
}

func (s *Serveur) lireSujet(sujetID, lecteurID int) (SujetForum, error) {
	sujet, _, err := scannerSujet(s.db.QueryRow(requeteSujets+" WHERE f.id = $1", sujetID), lecteurID)
	if errors.Is(err, sql.ErrNoRows) {
		return sujet, errSujetIntrouvable
	}
	return sujet, err
}

// Lit un sujet et vérifie que la personne a le droit de le voir ; répond l'erreur sinon.
func (s *Serveur) sujetAccessible(w http.ResponseWriter, lecteur lecteurForum, sujetID int) (SujetForum, bool) {
	sujet, err := s.lireSujet(sujetID, lecteur.ID)
	if errors.Is(err, errSujetIntrouvable) {
		envoyerErreur(w, http.StatusNotFound, "sujet introuvable")
		return sujet, false
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return sujet, false
	}
	switch accesSujet(lecteur, sujet.Statut, sujet.Visibilite, sujet.auteurID) {
	case http.StatusUnauthorized:
		envoyerErreur(w, http.StatusUnauthorized, "sujet réservé aux membres : connectez-vous pour le lire")
		return sujet, false
	case http.StatusNotFound:
		envoyerErreur(w, http.StatusNotFound, "sujet introuvable")
		return sujet, false
	}
	return sujet, true
}

func (s *Serveur) verifierAntiSpam(utilisateurID int) bool {
	var dernierMessage time.Time
	err := s.db.QueryRow(
		"SELECT created_at FROM forum_messages WHERE auteur_utilisateur_id = $1 ORDER BY created_at DESC LIMIT 1",
		utilisateurID,
	).Scan(&dernierMessage)
	if err != nil {
		return true
	}
	return time.Since(dernierMessage) >= delaiAntiSpamForum
}

// GET /api/forums/sujets?categorie=&q=&tri=recents|actifs&page= : ouverte à tous, la liste dépend de qui la demande.
// Les sujets épinglés passent en premier.
func (s *Serveur) gererListeSujetsForum(w http.ResponseWriter, r *http.Request) {
	lecteur := s.lecteurForum(r)

	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	ordre := "f.epingle DESC, COALESCE(st.dernier, f.created_at) DESC, f.id DESC"
	if r.URL.Query().Get("tri") == "actifs" {
		ordre = "f.epingle DESC, COALESCE(st.nb, 0) DESC, COALESCE(st.dernier, f.created_at) DESC, f.id DESC"
	}
	recherche := strings.TrimSpace(r.URL.Query().Get("q"))
	categorie := r.URL.Query().Get("categorie")

	parametres := []any{echappementLike.Replace(recherche), sujetsParPage, (page - 1) * sujetsParPage, categorie}
	filtre, valeurs := filtreSujetsVisibles(lecteur, len(parametres)+1)
	parametres = append(parametres, valeurs...)

	lignes, err := s.db.Query(requeteSujets+`
		WHERE `+filtre+` AND ($1 = '' OR f.titre ILIKE '%' || $1 || '%') AND ($4 = '' OR c.code = $4)
		ORDER BY `+ordre+`
		LIMIT $2 OFFSET $3`, parametres...)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	liste := ListeSujetsForum{Sujets: make([]SujetForum, 0), Page: page, ParPage: sujetsParPage}
	for lignes.Next() {
		sujet, total, err := scannerSujet(lignes, lecteur.ID)
		if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		liste.Total = total
		liste.Sujets = append(liste.Sujets, sujet)
	}
	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Page au-delà de la dernière : aucune ligne, mais le total reste connu
	if len(liste.Sujets) == 0 && page > 1 {
		filtreTotal, valeursTotal := filtreSujetsVisibles(lecteur, 3)
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM forum_sujets f JOIN forum_categories c ON c.id = f.categorie_id
			WHERE `+filtreTotal+` AND ($1 = '' OR f.titre ILIKE '%' || $1 || '%') AND ($2 = '' OR c.code = $2)`,
			append([]any{echappementLike.Replace(recherche), categorie}, valeursTotal...)...).Scan(&liste.Total); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	if !lecteur.connecte() {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM forum_sujets f JOIN forum_categories c ON c.id = f.categorie_id
			WHERE f.statut = 'valide' AND f.visibilite = $1 AND ($2 = '' OR c.code = $2)`, visibiliteMembres, categorie,
		).Scan(&liste.ReservesMembres); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	envoyerJSON(w, http.StatusOK, liste)
}

// GET /api/forums/categories : l'index du forum (chaque catégorie avec ses sujets, ses messages et son
// dernier message) et les statistiques en bas de page. Les chiffres ne comptent que ce que la personne peut lire.
func (s *Serveur) gererIndexForum(w http.ResponseWriter, r *http.Request) {
	lecteur := s.lecteurForum(r)
	filtre := filtreSujetsIndex(lecteur)
	index := IndexForum{Categories: make([]CategorieForum, 0)}

	lignes, err := s.db.Query(`
		SELECT c.id, c.code, COUNT(DISTINCT f.id), COUNT(m.id)
		FROM forum_categories c
		LEFT JOIN forum_sujets f ON f.categorie_id = c.id AND ` + filtre + `
		LEFT JOIN forum_messages m ON m.sujet_id = f.id AND m.statut = 'visible'
		GROUP BY c.id, c.code, c.ordre
		ORDER BY c.ordre`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	positions := map[int]int{}
	for lignes.Next() {
		var id int
		var categorie CategorieForum
		if err := lignes.Scan(&id, &categorie.Code, &categorie.NbSujets, &categorie.NbMessages); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		positions[id] = len(index.Categories)
		index.NbSujets += categorie.NbSujets
		index.NbMessages += categorie.NbMessages
		index.Categories = append(index.Categories, categorie)
	}
	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Dernier message de chaque catégorie
	derniers, err := s.db.Query(`
		SELECT DISTINCT ON (f.categorie_id) f.categorie_id, f.id, f.titre, ` + nomAuteur + `, m.created_at
		FROM forum_messages m
		JOIN forum_sujets f ON f.id = m.sujet_id
		JOIN utilisateurs u ON u.id = m.auteur_utilisateur_id
		WHERE m.statut = 'visible' AND ` + filtre + `
		ORDER BY f.categorie_id, m.created_at DESC, m.id DESC`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer derniers.Close()
	for derniers.Next() {
		var categorieID, sujetID int
		var titre, auteur string
		var le time.Time
		if err := derniers.Scan(&categorieID, &sujetID, &titre, &auteur, &le); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if i, ok := positions[categorieID]; ok {
			c := &index.Categories[i]
			c.DernierSujet, c.DernierTitre, c.DernierAuteur, c.DernierLe = &sujetID, &titre, &auteur, &le
		}
	}
	if err := derniers.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Membres de la communauté (particuliers et professionnels actifs) et le dernier inscrit
	if err := s.db.QueryRow(`
		SELECT COUNT(*), COALESCE((
			SELECT `+nomAuteur+` FROM utilisateurs u JOIN roles r ON r.id = u.role_id
			WHERE r.code IN ('particulier', 'professionnel') AND u.statut = 'actif'
			ORDER BY u.date_creation DESC, u.id DESC LIMIT 1), '')
		FROM utilisateurs u JOIN roles r ON r.id = u.role_id
		WHERE r.code IN ('particulier', 'professionnel') AND u.statut = 'actif'`,
	).Scan(&index.NbMembres, &index.DernierMembre); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if !lecteur.connecte() {
		if err := s.db.QueryRow("SELECT COUNT(*) FROM forum_sujets WHERE statut = 'valide' AND visibilite = $1",
			visibiliteMembres).Scan(&index.ReservesMembres); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	envoyerJSON(w, http.StatusOK, index)
}

// GET /api/forums/sujets/{id} : le sujet et ses messages visibles.
func (s *Serveur) gererDetailSujetForum(w http.ResponseWriter, r *http.Request) {
	sujetID, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	lecteur := s.lecteurForum(r)
	sujet, ok := s.sujetAccessible(w, lecteur, sujetID)
	if !ok {
		return
	}

	// Une lecture = une vue (comme sur un forum, chaque ouverture du sujet compte)
	if _, err := s.db.Exec("UPDATE forum_sujets SET nb_vues = nb_vues + 1 WHERE id = $1", sujetID); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	sujet.NbVues++

	lignes, err := s.db.Query(`
		SELECT m.id, `+nomAuteur+`, m.auteur_utilisateur_id, m.contenu, m.created_at, r.code, u.date_creation,
		       (SELECT COUNT(*) FROM forum_messages mm WHERE mm.auteur_utilisateur_id = u.id AND mm.statut = 'visible')
		FROM forum_messages m
		JOIN utilisateurs u ON u.id = m.auteur_utilisateur_id
		JOIN roles r ON r.id = u.role_id
		WHERE m.sujet_id = $1 AND m.statut = 'visible'
		ORDER BY m.created_at ASC, m.id ASC`, sujetID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	detail := DetailSujetForum{
		Sujet:        sujet,
		Messages:     make([]MessageForum, 0),
		PeutRepondre: lecteur.connecte() && sujet.Statut == "valide",
	}
	for lignes.Next() {
		var m MessageForum
		var auteurID int
		if err := lignes.Scan(&m.ID, &m.Auteur, &auteurID, &m.Contenu, &m.CreatedAt, &m.Role, &m.MembreDepuis,
			&m.NbMessages); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		m.Mien = auteurID == lecteur.ID
		detail.Messages = append(detail.Messages, m)
	}
	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, detail)
}

// POST /api/forums/sujets : inscrits connectés. Le sujet attend la validation d'un modérateur,
// sauf s'il est écrit par un salarié ou un administrateur.
func (s *Serveur) gererCreationSujetForum(w http.ResponseWriter, r *http.Request) {
	lecteur := s.lecteurForum(r)
	if !lecteur.connecte() {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var entree SujetEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if !texteValide(entree.Titre, longueurTitreMax) || !texteValide(entree.Contenu, longueurMessageMax) {
		envoyerErreur(w, http.StatusBadRequest,
			fmt.Sprintf("titre (%d caractères au plus) et message (%d caractères au plus) obligatoires",
				longueurTitreMax, longueurMessageMax))
		return
	}
	if entree.Visibilite == "" {
		entree.Visibilite = visibilitePublic
	}
	if entree.Visibilite != visibilitePublic && entree.Visibilite != visibiliteMembres {
		envoyerErreur(w, http.StatusBadRequest, "visibilité invalide (public ou membres)")
		return
	}
	var categorieID int
	err := s.db.QueryRow("SELECT id FROM forum_categories WHERE code = $1", entree.Categorie).Scan(&categorieID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusBadRequest, "catégorie invalide")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if !s.verifierAntiSpam(lecteur.ID) {
		envoyerErreur(w, http.StatusTooManyRequests, "veuillez patienter avant de publier à nouveau")
		return
	}
	statut := "en_attente"
	if lecteur.moderateur() {
		statut = "valide"
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var sujetID int
	if err := tx.QueryRow(
		`INSERT INTO forum_sujets (titre, auteur_utilisateur_id, statut, visibilite, categorie_id)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		strings.TrimSpace(entree.Titre), lecteur.ID, statut, entree.Visibilite, categorieID,
	).Scan(&sujetID); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if _, err := tx.Exec(
		"INSERT INTO forum_messages (sujet_id, auteur_utilisateur_id, contenu) VALUES ($1, $2, $3)",
		sujetID, lecteur.ID, strings.TrimSpace(entree.Contenu),
	); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	sujet, err := s.lireSujet(sujetID, lecteur.ID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusCreated, sujet)
}

// POST /api/forums/sujets/{id}/messages : inscrits connectés, sur un sujet validé qu'ils peuvent lire.
func (s *Serveur) gererReponseSujet(w http.ResponseWriter, r *http.Request) {
	lecteur := s.lecteurForum(r)
	if !lecteur.connecte() {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	sujetID, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var entree MessageEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if !texteValide(entree.Contenu, longueurMessageMax) {
		envoyerErreur(w, http.StatusBadRequest, fmt.Sprintf("message obligatoire (%d caractères au plus)", longueurMessageMax))
		return
	}
	sujet, ok := s.sujetAccessible(w, lecteur, sujetID)
	if !ok {
		return
	}
	if sujet.Statut != "valide" {
		envoyerErreur(w, http.StatusConflict, "ce sujet attend la validation d'un modérateur")
		return
	}
	if !s.verifierAntiSpam(lecteur.ID) {
		envoyerErreur(w, http.StatusTooManyRequests, "veuillez patienter avant de publier à nouveau")
		return
	}

	var m MessageForum
	var auteurID int
	err = s.db.QueryRow(`
		WITH nouveau AS (
			INSERT INTO forum_messages (sujet_id, auteur_utilisateur_id, contenu) VALUES ($1, $2, $3)
			RETURNING id, auteur_utilisateur_id, contenu, created_at
		)
		SELECT n.id, `+nomAuteur+`, n.auteur_utilisateur_id, n.contenu, n.created_at, r.code, u.date_creation,
		       (SELECT COUNT(*) + 1 FROM forum_messages mm WHERE mm.auteur_utilisateur_id = u.id AND mm.statut = 'visible')
		FROM nouveau n JOIN utilisateurs u ON u.id = n.auteur_utilisateur_id JOIN roles r ON r.id = u.role_id`,
		sujetID, lecteur.ID, strings.TrimSpace(entree.Contenu),
	).Scan(&m.ID, &m.Auteur, &auteurID, &m.Contenu, &m.CreatedAt, &m.Role, &m.MembreDepuis, &m.NbMessages)
	if err != nil {
		gererErreurPostgres(w, err)
		return
	}
	m.Mien = true

	if sujet.auteurID != lecteur.ID {
		notifierAvecLien(sujet.auteurID, "Nouvelle réponse sur le forum",
			"Quelqu'un a répondu à ton sujet « "+sujet.Titre+" ».", fmt.Sprintf("/forum?sujet=%d", sujet.ID))
	}

	envoyerJSON(w, http.StatusCreated, m)
}

// POST /api/forums/messages/{id}/signalement : inscrits connectés, sur un message qu'ils peuvent lire.
// Signaler deux fois le même message ne crée pas de second signalement.
func (s *Serveur) gererSignalementMessage(w http.ResponseWriter, r *http.Request) {
	lecteur := s.lecteurForum(r)
	if !lecteur.connecte() {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	messageID, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var entree SignalementEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if !texteValide(entree.Motif, 500) {
		envoyerErreur(w, http.StatusBadRequest, "motif obligatoire (500 caractères au plus)")
		return
	}

	var sujetID int
	err = s.db.QueryRow("SELECT sujet_id FROM forum_messages WHERE id = $1 AND statut = 'visible'", messageID).Scan(&sujetID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "message introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if _, ok := s.sujetAccessible(w, lecteur, sujetID); !ok {
		return
	}

	_, err = s.db.Exec(`
		INSERT INTO forum_signalements (message_id, signale_par_utilisateur_id, motif)
		SELECT $1, $2, $3
		WHERE NOT EXISTS (SELECT 1 FROM forum_signalements
			WHERE message_id = $1 AND signale_par_utilisateur_id = $2 AND statut = 'a_traiter')`,
		messageID, lecteur.ID, strings.TrimSpace(entree.Motif),
	)
	if err != nil {
		gererErreurPostgres(w, err)
		return
	}

	envoyerJSON(w, http.StatusCreated, map[string]string{"message": "signalement enregistré"})
}
