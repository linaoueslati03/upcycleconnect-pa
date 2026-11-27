package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

// Annonces de don ou de vente d'objets (sujet : « dépôt d'une annonce (avec possibilité de vente) »,
// « annonce validée par le service administratif », « filtres de recherche avancés par type, localisation
// et projet potentiel »).
//
// - Une annonce créée ou modifiée attend la validation d'un administrateur (statut en_attente).
// - Catalogue (GET /api/annonces) : annonces en ligne, filtres matériau / projet potentiel / lieu / type / prix /
//   recherche, tri, pages de 24 ; les annonces « À la une » (campagne active) passent en premier.
// - Jusqu'à 4 photos par annonce, stockées dans la base (photos.go). Ajouter une photo à une annonce publiée
//   la renvoie en validation, comme toute modification de son contenu.
// - Vente : achat par une commande (commandes.go) ; l'objet est « reservee » sans acheteur pendant le paiement.
// - Don : « Réserver ce don » le passe en « reservee » avec la personne dans acheteur_id ; le donneur est notifié,
//   voit ses coordonnées dans Mes annonces, puis le marque « cédée » (ou annule la réservation).
// - « Mes objets » (?mes_objets=true) : ce que la personne a réservé, reçu ou acheté (acheteur_id), avec la
//   facture d'un achat. Elle est notifiée quand le donneur lui remet le don et quand son achat est confirmé.

const (
	annoncesParPage   = 24
	photosParAnnonce  = 4
	projetsParAnnonce = 3
	colonnesAnnonce   = `id, utilisateur_id, titre, description, type, prix, categorie_id, localisation, statut, date_creation, projets_potentiels`
	nomPublicVendeur  = `u.prenom || ' ' || LEFT(u.nom, 1) || '.'`
	annonceALaUneSQ   = `EXISTS (SELECT 1 FROM campagnes_publicitaires cp
		WHERE cp.cible_type = 'annonce' AND cp.cible_id = a.id AND cp.statut = 'active')`
)

// Projets potentiels proposés (mêmes codes que la migration 032 ; noms dans annonces.projets.<code>)
var projetsPotentiels = []string{"meuble", "luminaire", "decoration", "rangement", "jardin", "mode", "jouets", "bricolage"}

var trisAnnonces = map[string]string{
	"recentes":  "a.date_creation DESC, a.id DESC",
	"prix_asc":  "COALESCE(a.prix, 0) ASC, a.date_creation DESC, a.id DESC",
	"prix_desc": "COALESCE(a.prix, 0) DESC, a.date_creation DESC, a.id DESC",
}

type Annonce struct {
	ID                int       `json:"id"`
	UtilisateurID     int       `json:"utilisateur_id"`
	Titre             string    `json:"titre"`
	Description       string    `json:"description"`
	Type              string    `json:"type"`
	Prix              *float64  `json:"prix"`
	CategorieID       *int      `json:"categorie_id"`
	Localisation      string    `json:"localisation"`
	Statut            string    `json:"statut"`
	DateCreation      time.Time `json:"date_creation"`
	ProjetsPotentiels []string  `json:"projets_potentiels"`
}

// Une annonce dans une liste : son matériau, son vendeur (nom public), sa première photo
type AnnonceResume struct {
	Annonce
	Categorie   *string `json:"categorie"`
	Vendeur     string  `json:"vendeur"`
	RoleVendeur string  `json:"role_vendeur"`
	Photo       *int    `json:"photo"`
	NbPhotos    int     `json:"nb_photos"`
	ALaUne      bool    `json:"a_la_une"`
	// Mes annonces : la personne qui a réservé mon don (nom et e-mail, pour s'organiser)
	ReserveePar *string `json:"reservee_par,omitempty"`
	// Mes objets : « reserve » (don réservé), « recu » (don remis) ou « achete » (vente payée), et la facture
	EtatObjet *string `json:"etat_objet,omitempty"`
	FactureID *int    `json:"facture_id,omitempty"`
}

type ListeAnnonces struct {
	Annonces []AnnonceResume `json:"annonces"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	ParPage  int             `json:"par_page"`
	Lieux    []string        `json:"lieux"`
}

type DetailAnnonce struct {
	AnnonceResume
	Photos            []int     `json:"photos"`
	MembreDepuis      time.Time `json:"membre_depuis"`
	NbAnnoncesVendeur int       `json:"nb_annonces_vendeur"`
	ReserveeParMoi    bool      `json:"reservee_par_moi"`
	Mienne            bool      `json:"mienne"`
}

type AnnonceEntree struct {
	Titre             string   `json:"titre"`
	Description       string   `json:"description"`
	Type              string   `json:"type"`
	Prix              *float64 `json:"prix"`
	CategorieID       *int     `json:"categorie_id"`
	Localisation      string   `json:"localisation"`
	Statut            string   `json:"statut"`
	ProjetsPotentiels []string `json:"projets_potentiels"`
}

func scannerAnnonce(lignes interface{ Scan(...any) error }, a *Annonce, autres ...any) error {
	var prix sql.NullFloat64
	var categorieID sql.NullInt64
	champs := append([]any{&a.ID, &a.UtilisateurID, &a.Titre, &a.Description, &a.Type, &prix, &categorieID,
		&a.Localisation, &a.Statut, &a.DateCreation, pq.Array(&a.ProjetsPotentiels)}, autres...)
	if err := lignes.Scan(champs...); err != nil {
		return err
	}
	if prix.Valid {
		a.Prix = &prix.Float64
	}
	if categorieID.Valid {
		v := int(categorieID.Int64)
		a.CategorieID = &v
	}
	if a.ProjetsPotentiels == nil {
		a.ProjetsPotentiels = []string{}
	}
	return nil
}

// Annonces avec leur matériau, leur vendeur, leur première photo et leur mise « À la une »
const requeteResumesAnnonces = `
	SELECT a.id, a.utilisateur_id, a.titre, a.description, a.type, a.prix, a.categorie_id, a.localisation, a.statut,
	       a.date_creation, a.projets_potentiels,
	       c.code, ` + nomPublicVendeur + `, r.code,
	       (SELECT ph.id FROM photos_annonce ph WHERE ph.annonce_id = a.id ORDER BY ph.id LIMIT 1),
	       (SELECT COUNT(*) FROM photos_annonce ph WHERE ph.annonce_id = a.id),
	       ` + annonceALaUneSQ + `,
	       CASE WHEN a.type = 'don' AND a.statut = 'reservee' AND a.acheteur_id IS NOT NULL
	            THEN (SELECT b.prenom || ' ' || b.nom || ' (' || b.email || ')' FROM utilisateurs b WHERE b.id = a.acheteur_id) END,
	       a.acheteur_id,
	       (SELECT d.id FROM commandes co JOIN documents d ON d.commande_id = co.id AND d.type_document = 'facture'
	         WHERE co.type = 'vente' AND co.reference_id = a.id AND co.statut = 'payee' AND co.utilisateur_id = a.acheteur_id
	         ORDER BY co.id DESC LIMIT 1),
	       COUNT(*) OVER ()
	FROM annonces a
	JOIN utilisateurs u ON u.id = a.utilisateur_id
	JOIN roles r ON r.id = u.role_id
	LEFT JOIN categories_materiaux c ON c.id = a.categorie_id`

// Lecteur : la personne connectée (0 = visiteur) ; « avecReservation » : afficher qui a réservé mon don.
func (s *Serveur) listerResumesAnnonces(condition string, parametres []any, suite string, avecReservation bool, lecteurID ...int) ([]AnnonceResume, int, error) {
	lignes, err := s.db.Query(requeteResumesAnnonces+" WHERE "+condition+" "+suite, parametres...)
	if err != nil {
		return nil, 0, err
	}
	defer lignes.Close()
	annonces := make([]AnnonceResume, 0)
	total := 0
	for lignes.Next() {
		var a AnnonceResume
		var categorie, reserveePar sql.NullString
		var photo, acheteur, facture sql.NullInt64
		if err := scannerAnnonce(lignes, &a.Annonce, &categorie, &a.Vendeur, &a.RoleVendeur, &photo, &a.NbPhotos,
			&a.ALaUne, &reserveePar, &acheteur, &facture, &total); err != nil {
			return nil, 0, err
		}
		if len(lecteurID) > 0 && lecteurID[0] != 0 && acheteur.Valid && int(acheteur.Int64) == lecteurID[0] {
			etat := etatObjet(a.Type, a.Statut)
			a.EtatObjet = &etat
			a.FactureID = entierOuNil(facture)
		}
		if categorie.Valid {
			a.Categorie = &categorie.String
		}
		a.Photo = entierOuNil(photo)
		if avecReservation && reserveePar.Valid {
			a.ReserveePar = &reserveePar.String
		}
		annonces = append(annonces, a)
	}
	return annonces, total, lignes.Err()
}

// État d'un objet pour la personne qui l'a réservé ou acheté
func etatObjet(typeAnnonce, statut string) string {
	switch {
	case statut != "cedee":
		return "reserve"
	case typeAnnonce == "don":
		return "recu"
	default:
		return "achete"
	}
}

// Filtres du catalogue, traduits en conditions SQL numérotées à partir de $1
type filtresAnnonces struct {
	Type, Materiau, Projet, Lieu, Recherche string
	PrixMax                                 *float64
}

func (f filtresAnnonces) conditions() (string, []any) {
	conditions := []string{"a.statut = 'en_ligne'"}
	parametres := []any{}
	ajouter := func(condition string, valeur any) {
		parametres = append(parametres, valeur)
		conditions = append(conditions, strings.ReplaceAll(condition, "$?", "$"+strconv.Itoa(len(parametres))))
	}
	if f.Type == "don" || f.Type == "vente" {
		ajouter("a.type = $?", f.Type)
	}
	if f.Materiau != "" {
		ajouter("c.code = $?", f.Materiau)
	}
	if f.Projet != "" {
		ajouter("$? = ANY (a.projets_potentiels)", f.Projet)
	}
	if f.Lieu != "" {
		ajouter("a.localisation = $?", f.Lieu)
	}
	if f.Recherche != "" {
		ajouter("(a.titre ILIKE '%' || $? || '%' OR a.description ILIKE '%' || $? || '%')", echappementLike.Replace(f.Recherche))
	}
	if f.PrixMax != nil {
		ajouter("COALESCE(a.prix, 0) <= $?", *f.PrixMax)
	}
	return strings.Join(conditions, " AND "), parametres
}

// GET /api/annonces : catalogue des annonces en ligne (filtres, tri, pages).
// GET /api/annonces?mine=true : mes annonces (tous statuts) ; ?reservations=true : les dons que j'ai réservés.
func (s *Serveur) gererListeAnnonces(w http.ResponseWriter, r *http.Request) {
	// Les objets réservés dont le paiement n'a pas abouti à temps redeviennent visibles
	if err := libererCommandesExpirees(s.db); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	requete := r.URL.Query()

	if requete.Get("mine") == "true" || requete.Get("mes_objets") == "true" {
		utilisateurID, err := s.utilisateurConnecte(r)
		if err != nil {
			envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
			return
		}
		condition := "a.utilisateur_id = $1"
		if requete.Get("mes_objets") == "true" {
			// Dons réservés ou reçus, objets achetés (une vente en cours de paiement n'a pas encore d'acheteur)
			condition = "a.acheteur_id = $1 AND a.statut IN ('reservee', 'cedee')"
		}
		annonces, _, err := s.listerResumesAnnonces(condition, []any{utilisateurID},
			"ORDER BY (a.statut = 'reservee') DESC, a.date_creation DESC, a.id DESC", requete.Get("mine") == "true", utilisateurID)
		if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		envoyerJSON(w, http.StatusOK, annonces)
		return
	}

	filtres := filtresAnnonces{
		Type: requete.Get("type"), Materiau: requete.Get("materiau"), Projet: requete.Get("projet"),
		Lieu: requete.Get("lieu"), Recherche: strings.TrimSpace(requete.Get("q")),
	}
	if prix, err := strconv.ParseFloat(requete.Get("prix_max"), 64); err == nil && prix >= 0 {
		filtres.PrixMax = &prix
	}
	ordre, ok := trisAnnonces[requete.Get("tri")]
	if !ok {
		ordre = trisAnnonces["recentes"]
	}
	page, err := strconv.Atoi(requete.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	condition, parametres := filtres.conditions()
	n := len(parametres)
	parametres = append(parametres, annoncesParPage, (page-1)*annoncesParPage)
	annonces, total, err := s.listerResumesAnnonces(condition, parametres,
		fmt.Sprintf("ORDER BY %s DESC, %s LIMIT $%d OFFSET $%d", annonceALaUneSQ, ordre, n+1, n+2), false)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	liste := ListeAnnonces{Annonces: annonces, Total: total, Page: page, ParPage: annoncesParPage, Lieux: []string{}}

	// Page au-delà de la dernière : aucune ligne, mais le total reste connu
	if len(annonces) == 0 && page > 1 {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM annonces a LEFT JOIN categories_materiaux c ON c.id = a.categorie_id
			WHERE `+condition, parametres[:n]...).Scan(&liste.Total); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	// Lieux des annonces en ligne, pour la liste déroulante du filtre
	lignes, err := s.db.Query(`SELECT DISTINCT localisation FROM annonces
		WHERE statut = 'en_ligne' AND localisation <> '' ORDER BY localisation`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	for lignes.Next() {
		var lieu string
		if err := lignes.Scan(&lieu); err == nil {
			liste.Lieux = append(liste.Lieux, lieu)
		}
	}

	envoyerJSON(w, http.StatusOK, liste)
}

// GET /api/annonces/{id} : l'annonce, ses photos et la carte du vendeur.
// Une annonce pas encore validée n'est visible que par son auteur et l'administrateur.
func (s *Serveur) gererDetailAnnonce(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	lecteurID, role := s.roleConnecte(r)

	annonces, _, err := s.listerResumesAnnonces("a.id = $1", []any{id}, "", true, lecteurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if len(annonces) == 0 {
		envoyerErreur(w, http.StatusNotFound, "annonce introuvable")
		return
	}
	detail := DetailAnnonce{AnnonceResume: annonces[0], Photos: make([]int, 0, photosParAnnonce)}
	detail.Mienne = lecteurID != 0 && lecteurID == detail.UtilisateurID
	if !slices.Contains(statutsAnnonceValidee, detail.Statut) && !detail.Mienne && role != roleAdministrateur {
		envoyerErreur(w, http.StatusNotFound, "annonce introuvable")
		return
	}
	if !detail.Mienne && role != roleAdministrateur {
		detail.ReserveePar = nil
	}

	var acheteur sql.NullInt64
	if err := s.db.QueryRow(`
		SELECT u.date_creation,
		       (SELECT COUNT(*) FROM annonces aa WHERE aa.utilisateur_id = u.id AND aa.statut = 'en_ligne'),
		       a.acheteur_id
		FROM annonces a JOIN utilisateurs u ON u.id = a.utilisateur_id WHERE a.id = $1`, id,
	).Scan(&detail.MembreDepuis, &detail.NbAnnoncesVendeur, &acheteur); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	detail.ReserveeParMoi = detail.Type == "don" && detail.Statut == "reservee" && acheteur.Valid && int(acheteur.Int64) == lecteurID

	lignes, err := s.db.Query("SELECT id FROM photos_annonce WHERE annonce_id = $1 ORDER BY id", id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	for lignes.Next() {
		var photo int
		if err := lignes.Scan(&photo); err == nil {
			detail.Photos = append(detail.Photos, photo)
		}
	}

	envoyerJSON(w, http.StatusOK, detail)
}

var statutsAnnonceValidee = []string{"en_ligne", "reservee", "cedee"}

func statutApresModification(statutAvant, statutDemande string, contenuModifie bool) string {
	if statutAvant == "cedee" {
		return "cedee"
	}
	if !slices.Contains(statutsAnnonceValidee, statutAvant) || contenuModifie {
		return "en_attente"
	}
	if slices.Contains(statutsAnnonceValidee, statutDemande) {
		return statutDemande
	}
	return statutAvant
}

func memeContenu(a Annonce, e AnnonceEntree) bool {
	memePrix := (a.Prix == nil && e.Prix == nil) || (a.Prix != nil && e.Prix != nil && *a.Prix == *e.Prix)
	memeCategorie := (a.CategorieID == nil && e.CategorieID == nil) ||
		(a.CategorieID != nil && e.CategorieID != nil && *a.CategorieID == *e.CategorieID)
	return a.Titre == e.Titre && a.Description == e.Description && a.Type == e.Type &&
		a.Localisation == e.Localisation && memePrix && memeCategorie &&
		memesProjets(a.ProjetsPotentiels, e.ProjetsPotentiels)
}

func memesProjets(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func validerAnnonce(entree AnnonceEntree) string {
	if strings.TrimSpace(entree.Titre) == "" {
		return "titre obligatoire"
	}
	if entree.Type != "don" && entree.Type != "vente" {
		return "type invalide (don ou vente attendu)"
	}
	if entree.Type == "vente" && (entree.Prix == nil || *entree.Prix <= 0) {
		return "prix obligatoire pour une vente"
	}
	return validerProjetsPotentiels(entree.ProjetsPotentiels)
}

// Projets potentiels : dans la liste proposée, sans doublon, 3 au plus
func validerProjetsPotentiels(projets []string) string {
	if len(projets) > projetsParAnnonce {
		return fmt.Sprintf("%d projets potentiels au plus", projetsParAnnonce)
	}
	vus := map[string]bool{}
	for _, p := range projets {
		if !slices.Contains(projetsPotentiels, p) || vus[p] {
			return "projet potentiel invalide"
		}
		vus[p] = true
	}
	return ""
}

func lireAnnonceEntree(w http.ResponseWriter, r *http.Request) (AnnonceEntree, bool) {
	var entree AnnonceEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return entree, false
	}
	if entree.ProjetsPotentiels == nil {
		entree.ProjetsPotentiels = []string{}
	}
	if message := validerAnnonce(entree); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return entree, false
	}
	return entree, true
}

func (s *Serveur) categorieAnnonceUtilisable(w http.ResponseWriter, categorieID, categorieActuelle *int) bool {
	if categorieID == nil {
		return true
	}
	actuelle := 0
	if categorieActuelle != nil {
		actuelle = *categorieActuelle
	}
	_, message, err := s.verifierCategorie(tableCategoriesMateriaux, *categorieID, actuelle)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return false
	}
	if message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return false
	}
	return true
}

func (s *Serveur) gererCreationAnnonce(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleParticulier, roleProfessionnel, roleAdministrateur)
	if !ok {
		return
	}
	entree, ok := lireAnnonceEntree(w, r)
	if !ok {
		return
	}
	if !s.categorieAnnonceUtilisable(w, entree.CategorieID, nil) {
		return
	}

	var a Annonce
	ligne := s.db.QueryRow(`
		INSERT INTO annonces (utilisateur_id, titre, description, type, prix, categorie_id, localisation, statut, projets_potentiels)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'en_attente', $8)
		RETURNING `+colonnesAnnonce,
		utilisateurID, entree.Titre, entree.Description, entree.Type, entree.Prix, entree.CategorieID, entree.Localisation,
		pq.Array(entree.ProjetsPotentiels),
	)
	if err := scannerAnnonce(ligne, &a); err != nil {
		gererErreurPostgres(w, err)
		return
	}

	envoyerJSON(w, http.StatusCreated, a)
}

// Lit une annonce et vérifie que la personne connectée en est l'auteur (ou l'administrateur)
func (s *Serveur) annonceDuProprietaire(w http.ResponseWriter, r *http.Request) (Annonce, bool) {
	var a Annonce
	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return a, false
	}
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return a, false
	}
	err = scannerAnnonce(s.db.QueryRow(`SELECT `+colonnesAnnonce+` FROM annonces WHERE id = $1`, id), &a)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "annonce introuvable")
		return a, false
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return a, false
	}
	if a.UtilisateurID != utilisateurID && role != roleAdministrateur {
		envoyerErreur(w, http.StatusForbidden, "vous n'êtes pas propriétaire de cette annonce")
		return a, false
	}
	return a, true
}

func (s *Serveur) gererModificationAnnonce(w http.ResponseWriter, r *http.Request) {
	avant, ok := s.annonceDuProprietaire(w, r)
	if !ok {
		return
	}
	entree, ok := lireAnnonceEntree(w, r)
	if !ok {
		return
	}
	if !s.categorieAnnonceUtilisable(w, entree.CategorieID, avant.CategorieID) {
		return
	}
	if avant.Statut == "cedee" && !memeContenu(avant, entree) {
		envoyerErreur(w, http.StatusConflict, "une annonce cédée ne peut plus être modifiée")
		return
	}
	entree.Statut = statutApresModification(avant.Statut, entree.Statut, !memeContenu(avant, entree))

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	// Remise en ligne (ou en validation) : la réservation éventuelle d'un don est annulée
	var a Annonce
	ligne := tx.QueryRow(`
		UPDATE annonces SET titre=$1, description=$2, type=$3, prix=$4, categorie_id=$5, localisation=$6, statut=$7,
		       projets_potentiels=$8,
		       acheteur_id = CASE WHEN $7::varchar IN ('en_ligne', 'en_attente') AND type = 'don' THEN NULL ELSE acheteur_id END
		WHERE id = $9
		RETURNING `+colonnesAnnonce,
		entree.Titre, entree.Description, entree.Type, entree.Prix, entree.CategorieID, entree.Localisation, entree.Statut,
		pq.Array(entree.ProjetsPotentiels), avant.ID,
	)
	if err := scannerAnnonce(ligne, &a); err != nil {
		gererErreurPostgres(w, err)
		return
	}

	var beneficiaire sql.NullInt64
	if entree.Statut == "cedee" && avant.Statut != "cedee" {
		if err := ajouterPointsScore(tx, a.UtilisateurID, pointsAnnonceCedee, "Annonce cédée"); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if err := tx.QueryRow("SELECT acheteur_id FROM annonces WHERE id = $1", a.ID).Scan(&beneficiaire); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Don remis : la personne qui l'avait réservé le retrouve dans Annonces → Mes objets
	if a.Type == "don" && beneficiaire.Valid && int(beneficiaire.Int64) != a.UtilisateurID {
		notifierAvecLien(int(beneficiaire.Int64), "Don reçu",
			"Le donneur a marqué « "+a.Titre+" » comme remis. Retrouve-le dans Annonces, onglet Mes objets.",
			fmt.Sprintf("annonces?annonce=%d", a.ID))
	}

	envoyerJSON(w, http.StatusOK, a)
}

func (s *Serveur) gererSuppressionAnnonce(w http.ResponseWriter, r *http.Request) {
	a, ok := s.annonceDuProprietaire(w, r)
	if !ok {
		return
	}
	if _, err := s.db.Exec("DELETE FROM annonces WHERE id = $1", a.ID); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "annonce supprimée"})
}

// ---------- Photos ----------

// POST /api/annonces/{id}/photos : ajoute des photos (4 au plus par annonce). Une annonce déjà publiée
// repasse en validation (nouveau contenu visible par tous). Impossible sur une annonce réservée ou cédée.
func (s *Serveur) gererAjoutPhotosAnnonce(w http.ResponseWriter, r *http.Request) {
	a, ok := s.annonceDuProprietaire(w, r)
	if !ok {
		return
	}
	if a.Statut == "reservee" || a.Statut == "cedee" {
		envoyerErreur(w, http.StatusConflict, "les photos d'une annonce réservée ou cédée ne peuvent plus changer")
		return
	}
	photos, ok := lirePhotosEnvoyees(w, r, photosParAnnonce)
	if !ok {
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var existantes int
	if err := tx.QueryRow("SELECT COUNT(*) FROM photos_annonce WHERE annonce_id = $1", a.ID).Scan(&existantes); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if existantes+len(photos) > photosParAnnonce {
		envoyerErreur(w, http.StatusBadRequest, fmt.Sprintf("%d photos au plus par annonce", photosParAnnonce))
		return
	}
	ids := make([]int, 0, len(photos))
	for _, p := range photos {
		var id int
		if err := tx.QueryRow("INSERT INTO photos_annonce (annonce_id, type_mime, contenu, taille) VALUES ($1, $2, $3, $4) RETURNING id",
			a.ID, p.typ, p.contenu, len(p.contenu)).Scan(&id); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		ids = append(ids, id)
	}
	statut := a.Statut
	if len(photos) > 0 && statut != "en_attente" {
		statut = "en_attente"
		if _, err := tx.Exec("UPDATE annonces SET statut = 'en_attente' WHERE id = $1", a.ID); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusCreated, map[string]any{"photos": ids, "statut": statut})
}

// DELETE /api/annonces/{id}/photos/{photo}
func (s *Serveur) gererSuppressionPhotoAnnonce(w http.ResponseWriter, r *http.Request) {
	a, ok := s.annonceDuProprietaire(w, r)
	if !ok {
		return
	}
	photoID, err := strconv.Atoi(r.PathValue("photo"))
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant de photo invalide")
		return
	}
	if a.Statut == "cedee" {
		envoyerErreur(w, http.StatusConflict, "une annonce cédée ne peut plus être modifiée")
		return
	}
	resultat, err := s.db.Exec("DELETE FROM photos_annonce WHERE id = $1 AND annonce_id = $2", photoID, a.ID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if n, _ := resultat.RowsAffected(); n == 0 {
		envoyerErreur(w, http.StatusNotFound, "photo introuvable")
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "photo supprimée"})
}

// GET /api/annonces/photos/{id} : publique pour une annonce validée, sinon réservée à l'auteur et à l'admin
func (s *Serveur) gererPhotoAnnonce(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	var typ, statut string
	var contenu []byte
	var auteurID int
	err = s.db.QueryRow(`
		SELECT ph.type_mime, ph.contenu, a.statut, a.utilisateur_id
		FROM photos_annonce ph JOIN annonces a ON a.id = ph.annonce_id WHERE ph.id = $1`, id,
	).Scan(&typ, &contenu, &statut, &auteurID)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "photo introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	publique := slices.Contains(statutsAnnonceValidee, statut)
	if !publique {
		lecteurID, role := s.roleConnecte(r)
		if lecteurID != auteurID && role != roleAdministrateur {
			envoyerErreur(w, http.StatusNotFound, "photo introuvable")
			return
		}
	}
	servirPhoto(w, typ, contenu, publique)
}

// ---------- Réservation d'un don ----------

// POST /api/annonces/{id}/reserver : un particulier ou un professionnel réserve un don en ligne.
// Le donneur est notifié et retrouve les coordonnées de la personne dans Mes annonces.
func (s *Serveur) gererReservationDon(w http.ResponseWriter, r *http.Request) {
	utilisateurID, ok := s.exigerRole(w, r, roleParticulier, roleProfessionnel)
	if !ok {
		return
	}
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var donneurID int
	var titre, typ, statut string
	err = tx.QueryRow("SELECT utilisateur_id, titre, type, statut FROM annonces WHERE id = $1 FOR UPDATE", id).
		Scan(&donneurID, &titre, &typ, &statut)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "annonce introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	switch {
	case typ != "don":
		envoyerErreur(w, http.StatusBadRequest, "seuls les dons se réservent (une vente s'achète)")
		return
	case donneurID == utilisateurID:
		envoyerErreur(w, http.StatusBadRequest, "vous ne pouvez pas réserver votre propre don")
		return
	case statut != "en_ligne":
		envoyerErreur(w, http.StatusConflict, "ce don n'est plus disponible")
		return
	}
	if _, err := tx.Exec("UPDATE annonces SET statut = 'reservee', acheteur_id = $1 WHERE id = $2", utilisateurID, id); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	var nom string
	if err := tx.QueryRow(`SELECT `+nomPublicVendeur+` FROM utilisateurs u WHERE u.id = $1`, utilisateurID).Scan(&nom); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	notifierAvecLien(donneurID, "Don réservé",
		nom+" a réservé ton don « "+titre+" ». Retrouve ses coordonnées dans Mes annonces pour convenir de la remise.",
		"mes-annonces")
	s.gererDetailAnnonce(w, r)
}

// DELETE /api/annonces/{id}/reservation : la personne qui a réservé (ou le donneur) annule ; le don revient en ligne.
func (s *Serveur) gererAnnulationReservationDon(w http.ResponseWriter, r *http.Request) {
	utilisateurID, _ := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	var donneurID int
	var beneficiaireID sql.NullInt64
	var titre string
	err = s.db.QueryRow(`
		UPDATE annonces a SET statut = 'en_ligne', acheteur_id = NULL
		FROM (SELECT id, acheteur_id FROM annonces WHERE id = $1 FOR UPDATE) avant
		WHERE a.id = avant.id AND a.type = 'don' AND a.statut = 'reservee' AND a.acheteur_id IS NOT NULL
		  AND (a.acheteur_id = $2 OR a.utilisateur_id = $2)
		RETURNING a.utilisateur_id, avant.acheteur_id, a.titre`, id, utilisateurID,
	).Scan(&donneurID, &beneficiaireID, &titre)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "aucune réservation à annuler sur ce don")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if utilisateurID == donneurID {
		notifierUtilisateur(int(beneficiaireID.Int64), "Réservation annulée",
			"Le donneur a annulé ta réservation du don « "+titre+" ».")
	} else {
		notifierAvecLien(donneurID, "Réservation annulée",
			"La réservation de ton don « "+titre+" » a été annulée : il est de nouveau en ligne.", "mes-annonces")
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "réservation annulée"})
}

// ---------- Modération (administrateur) ----------

type AnnonceModeration struct {
	Annonce
	Auteur string `json:"auteur"`
	Photos []int  `json:"photos"`
}

func (s *Serveur) gererModerationAnnonces(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	statut := r.URL.Query().Get("statut")
	if statut == "" {
		statut = "en_attente"
	}

	requete := `SELECT a.id, a.utilisateur_id, a.titre, a.description, a.type, a.prix, a.categorie_id,
			a.localisation, a.statut, a.date_creation, a.projets_potentiels, u.prenom || ' ' || u.nom || ' (' || u.email || ')',
			COALESCE((SELECT array_to_string(array_agg(ph.id ORDER BY ph.id), ',') FROM photos_annonce ph WHERE ph.annonce_id = a.id), '')
		FROM annonces a JOIN utilisateurs u ON u.id = a.utilisateur_id`
	args := []any{}
	if statut != "tous" {
		requete += ` WHERE a.statut = $1`
		args = append(args, statut)
	}
	requete += ` ORDER BY a.date_creation ASC`

	lignes, err := s.db.Query(requete, args...)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	annonces := make([]AnnonceModeration, 0)
	for lignes.Next() {
		var a AnnonceModeration
		var photos string
		if err := scannerAnnonce(lignes, &a.Annonce, &a.Auteur, &photos); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		a.Photos = make([]int, 0, photosParAnnonce)
		for _, morceau := range strings.Split(photos, ",") {
			if n, err := strconv.Atoi(morceau); err == nil {
				a.Photos = append(a.Photos, n)
			}
		}
		annonces = append(annonces, a)
	}

	envoyerJSON(w, http.StatusOK, annonces)
}

func (s *Serveur) gererValidationAnnonce(w http.ResponseWriter, r *http.Request) {
	s.deciderAnnonce(w, r, "en_ligne")
}

func (s *Serveur) gererRefusAnnonce(w http.ResponseWriter, r *http.Request) {
	s.deciderAnnonce(w, r, "refusee")
}

func (s *Serveur) deciderAnnonce(w http.ResponseWriter, r *http.Request, nouveauStatut string) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var a Annonce
	ligne := s.db.QueryRow(`
		UPDATE annonces SET statut = $1
		WHERE id = $2 AND statut = 'en_attente'
		RETURNING `+colonnesAnnonce,
		nouveauStatut, id,
	)
	if err := scannerAnnonce(ligne, &a); errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusConflict, "annonce introuvable ou déjà traitée")
		return
	} else if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if nouveauStatut == "en_ligne" {
		notifierUtilisateur(a.UtilisateurID, "Annonce publiée !", "Ton annonce « "+a.Titre+" » a été validée et publiée.")
	} else {
		notifierUtilisateur(a.UtilisateurID, "Annonce refusée", "Ton annonce « "+a.Titre+" » a été refusée.")
	}

	envoyerJSON(w, http.StatusOK, a)
}
