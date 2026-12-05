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

// Ce fichier gère les annonces de don ou de vente d'objets (sujet : « dépôt d'une annonce (avec possibilité de vente) »,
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

// Constantes des annonces : taille des pages du catalogue, limites de photos et de projets
// potentiels, et morceaux de SQL réutilisés par plusieurs requêtes :
//
//   - colonnesAnnonce : colonnes lues par [scannerAnnonce], dans le même ordre ;
//   - nomPublicVendeur : le vendeur sous la forme « Prénom N. », pour ne pas exposer son
//     nom complet aux visiteurs ;
//   - annonceALaUneSQ : vrai quand une campagne publicitaire active met l'annonce
//     « À la une ».
const (
	annoncesParPage   = 24
	photosParAnnonce  = 4
	projetsParAnnonce = 3
	colonnesAnnonce   = `id, utilisateur_id, titre, description, type, prix, categorie_id, localisation, statut, date_creation, projets_potentiels`
	nomPublicVendeur  = `u.prenom || ' ' || LEFT(u.nom, 1) || '.'`
	annonceALaUneSQ   = `EXISTS (SELECT 1 FROM campagnes_publicitaires cp
		WHERE cp.cible_type = 'annonce' AND cp.cible_id = a.id AND cp.statut = 'active')`
)

// projetsPotentiels liste les codes de projets potentiels qu'une annonce peut proposer
// (mêmes codes que la migration 032 ; les libellés sont dans les traductions
// annonces.projets.<code>).
var projetsPotentiels = []string{"meuble", "luminaire", "decoration", "rangement", "jardin", "mode", "jouets", "bricolage"}

// trisAnnonces associe chaque valeur du paramètre tri à sa clause ORDER BY. Passer par
// cette table évite d'insérer dans le SQL un texte venu de la requête.
var trisAnnonces = map[string]string{
	"recentes":  "a.date_creation DESC, a.id DESC",
	"prix_asc":  "COALESCE(a.prix, 0) ASC, a.date_creation DESC, a.id DESC",
	"prix_desc": "COALESCE(a.prix, 0) DESC, a.date_creation DESC, a.id DESC",
}

// Annonce représente une annonce de don ou de vente telle qu'enregistrée dans la table
// annonces. Type vaut "don" ou "vente" ; Statut vaut en_attente, en_ligne, refusee,
// reservee ou cedee.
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

// AnnonceResume est une annonce telle qu'affichée dans une liste : avec son matériau,
// le nom public de son vendeur (prénom et initiale), sa première photo et son nombre de
// photos, et si elle est « À la une ».
type AnnonceResume struct {
	Annonce
	Categorie   *string `json:"categorie"`
	Vendeur     string  `json:"vendeur"`
	RoleVendeur string  `json:"role_vendeur"`
	Photo       *int    `json:"photo"`
	NbPhotos    int     `json:"nb_photos"`
	ALaUne      bool    `json:"a_la_une"`
	// ReserveePar n'est rempli que pour le donneur (Mes annonces) et l'administrateur :
	// nom et e-mail de la personne qui a réservé le don, pour organiser la remise.
	ReserveePar *string `json:"reservee_par,omitempty"`
	// EtatObjet et FactureID ne sont remplis que pour la personne qui a réservé ou acheté
	// l'objet (Mes objets) : état « reserve » (don réservé), « recu » (don remis) ou
	// « achete » (vente payée), et identifiant de la facture d'un achat.
	EtatObjet *string `json:"etat_objet,omitempty"`
	FactureID *int    `json:"facture_id,omitempty"`
}

// ListeAnnonces est la réponse du catalogue : une page d'annonces, le nombre total
// d'annonces qui correspondent aux filtres et la liste des lieux disponibles pour le filtre
// « lieu ».
type ListeAnnonces struct {
	Annonces []AnnonceResume `json:"annonces"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	ParPage  int             `json:"par_page"`
	Lieux    []string        `json:"lieux"`
}

// DetailAnnonce est la fiche complète d'une annonce : toutes ses photos, l'ancienneté et le
// nombre d'annonces en ligne du vendeur, et deux indicateurs pour le lecteur connecté :
// ReserveeParMoi (il a réservé ce don) et Mienne (il en est l'auteur).
type DetailAnnonce struct {
	AnnonceResume
	Photos            []int     `json:"photos"`
	MembreDepuis      time.Time `json:"membre_depuis"`
	NbAnnoncesVendeur int       `json:"nb_annonces_vendeur"`
	ReserveeParMoi    bool      `json:"reservee_par_moi"`
	Mienne            bool      `json:"mienne"`
}

// AnnonceEntree est le corps JSON attendu pour créer (POST) ou modifier (PUT) une annonce.
// Statut n'est pris en compte qu'à la modification (voir [statutApresModification]).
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

// scannerAnnonce lit une ligne de colonnes [colonnesAnnonce] dans a, puis les colonnes
// supplémentaires dans autres. Elle accepte un *sql.Row comme un *sql.Rows et convertit
// les valeurs NULL (prix, catégorie, projets) en nil ou en liste vide.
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

// requeteResumesAnnonces est le début de la requête qui lit des [AnnonceResume] : annonces
// avec leur matériau, leur vendeur, leur première photo et leur mise « À la une ». La
// dernière colonne, COUNT(*) OVER (), donne le nombre total de lignes avant LIMIT, ce qui
// évite une seconde requête pour la pagination.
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

// listerResumesAnnonces exécute [requeteResumesAnnonces] avec la condition WHERE et la
// suite (ORDER BY, LIMIT…) données, et renvoie les annonces et le total de lignes.
//
// lecteurID est la personne connectée (0 ou absent pour un visiteur) : si c'est elle qui a
// réservé ou acheté une annonce, EtatObjet et FactureID sont remplis. avecReservation
// indique s'il faut renseigner ReserveePar (qui a réservé le don).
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

// etatObjet renvoie l'état d'un objet pour la personne qui l'a réservé ou acheté :
// « reserve » tant qu'il n'est pas cédé, puis « recu » pour un don ou « achete » pour
// une vente.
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

// filtresAnnonces regroupe les filtres du catalogue des annonces. Un champ vide (ou
// PrixMax nil) signifie « pas de filtre ».
type filtresAnnonces struct {
	Type, Materiau, Projet, Lieu, Recherche string
	PrixMax                                 *float64
}

// conditions traduit les filtres en clause WHERE et en paramètres SQL numérotés à partir
// de $1, dans l'ordre d'ajout. Seules les annonces en ligne sont retenues ; un type autre
// que "don" ou "vente" est ignoré.
//
// La recherche texte utilise le même paramètre pour le titre et la description, et ses
// caractères spéciaux de LIKE sont échappés (voir echappementLike).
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

// gererListeAnnonces traite GET /api/annonces, qui a trois usages :
//
//   - sans paramètre particulier, ouverte à tous : le catalogue des annonces en ligne
//     ([ListeAnnonces]), avec filtres (type, materiau, projet, lieu, q, prix_max), tri
//     (tri=recentes, prix_asc ou prix_desc) et pages de 24 (page) ; les annonces
//     « À la une » passent en premier ;
//   - ?mine=true, utilisateur connecté : ses propres annonces, tous statuts, avec la
//     personne qui a réservé chaque don ;
//   - ?mes_objets=true, utilisateur connecté : les dons qu'il a réservés ou reçus et les
//     objets qu'il a achetés.
//
// Les deux derniers usages renvoient une simple liste d'[AnnonceResume] et répondent 401
// sans session valide. Avant toute lecture, les commandes dont le paiement a expiré sont
// libérées pour que leurs objets redeviennent visibles.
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
	// Page au-delà de la dernière : aucune ligne, donc COUNT(*) OVER () n'a rien renvoyé ;
	// le total est recalculé à part.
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

// gererDetailAnnonce traite GET /api/annonces/{id}, ouverte à tous : elle renvoie le
// [DetailAnnonce] (l'annonce, ses photos et la carte du vendeur).
//
// Une annonce pas encore validée (en attente ou refusée) n'est visible que par son auteur
// et l'administrateur ; pour les autres, la réponse est 404, comme si elle n'existait pas.
// Seuls l'auteur et l'administrateur voient qui a réservé un don.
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

// statutsAnnonceValidee liste les statuts d'une annonce déjà validée par l'administrateur,
// donc visible publiquement.
var statutsAnnonceValidee = []string{"en_ligne", "reservee", "cedee"}

// statutApresModification calcule le statut d'une annonce après sa modification par son
// auteur :
//
//   - une annonce cédée le reste ;
//   - une annonce pas encore validée, ou dont le contenu change, repasse en_attente
//     (nouvelle validation par l'administrateur) ;
//   - sinon, le statut demandé est appliqué s'il fait partie de [statutsAnnonceValidee]
//     (par exemple marquer un don comme cédé), et le statut actuel est gardé dans les
//     autres cas.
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

// memeContenu indique si l'entrée a le même contenu visible que l'annonce enregistrée
// (titre, description, type, lieu, prix, catégorie et projets potentiels). Un changement
// de contenu oblige à revalider l'annonce.
func memeContenu(a Annonce, e AnnonceEntree) bool {
	memePrix := (a.Prix == nil && e.Prix == nil) || (a.Prix != nil && e.Prix != nil && *a.Prix == *e.Prix)
	memeCategorie := (a.CategorieID == nil && e.CategorieID == nil) ||
		(a.CategorieID != nil && e.CategorieID != nil && *a.CategorieID == *e.CategorieID)
	return a.Titre == e.Titre && a.Description == e.Description && a.Type == e.Type &&
		a.Localisation == e.Localisation && memePrix && memeCategorie &&
		memesProjets(a.ProjetsPotentiels, e.ProjetsPotentiels)
}

// memesProjets compare deux listes de projets sans tenir compte de leur ordre. Elle trie
// des copies pour ne pas modifier les listes reçues.
func memesProjets(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// validerAnnonce vérifie les champs d'une annonce : titre obligatoire, type "don" ou
// "vente", prix strictement positif pour une vente et projets potentiels valides. Elle
// renvoie le message d'erreur, ou "" si l'annonce est valide.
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

// validerProjetsPotentiels vérifie les projets potentiels d'une annonce : codes de
// [projetsPotentiels] uniquement, sans doublon, projetsParAnnonce au plus. Elle renvoie
// le message d'erreur, ou "" si la liste est valide.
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

// lireAnnonceEntree décode et valide le corps JSON d'une annonce. En cas d'erreur, elle
// répond elle-même 400 et renvoie false.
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

// categorieAnnonceUtilisable vérifie que la catégorie de matériau choisie existe et peut
// être utilisée (voir verifierCategorie) ; la catégorie actuelle de l'annonce reste
// acceptée même si elle a été désactivée depuis. Une catégorie nil est acceptée. En cas
// de refus, elle répond elle-même (400 ou 500) et renvoie false.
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

// gererCreationAnnonce traite POST /api/annonces, réservée aux particuliers, aux
// professionnels et aux administrateurs (corps [AnnonceEntree]). L'annonce est créée en
// attente de validation par un administrateur, quel que soit le statut envoyé ; elle est
// renvoyée avec le code 201.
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

// annonceDuProprietaire lit l'annonce {id} de la route et vérifie que la personne connectée
// en est l'auteur ou est administrateur. En cas d'échec, elle répond elle-même (401, 400,
// 404 ou 403) et renvoie false.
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

// gererModificationAnnonce traite PUT /api/annonces/{id}, réservée à l'auteur de l'annonce
// et à l'administrateur (corps [AnnonceEntree]). Le nouveau statut suit
// [statutApresModification] ; le contenu d'une annonce cédée ne peut plus changer (409).
//
// Quand l'annonce passe à « cedee », son auteur gagne pointsAnnonceCedee points dans la
// même transaction, et la personne qui avait réservé le don est notifiée.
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

	// Passage à « cédée » : points du donneur ou vendeur, et lecture du bénéficiaire à notifier
	// après la validation de la transaction.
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

// gererSuppressionAnnonce traite DELETE /api/annonces/{id}, réservée à l'auteur de
// l'annonce et à l'administrateur.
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

// gererAjoutPhotosAnnonce traite POST /api/annonces/{id}/photos (formulaire multipart,
// champ « photos »), réservée à l'auteur de l'annonce et à l'administrateur. Elle ajoute des
// photos, photosParAnnonce au plus au total (400 au-delà), et renvoie leurs identifiants et
// le nouveau statut (201).
//
// Une annonce déjà publiée repasse en validation, car une photo est un nouveau contenu
// visible par tous. L'ajout est refusé (409) sur une annonce réservée ou cédée.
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
	// Le nombre de photos déjà enregistrées est compté dans la transaction, pour que la limite
	// s'applique au total et pas seulement à l'envoi en cours.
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

// gererSuppressionPhotoAnnonce traite DELETE /api/annonces/{id}/photos/{photo}, réservée à
// l'auteur de l'annonce et à l'administrateur. Elle répond 409 si l'annonce est cédée et
// 404 si la photo n'appartient pas à cette annonce. Retirer une photo ne renvoie pas
// l'annonce en validation.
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

// gererPhotoAnnonce traite GET /api/annonces/photos/{id} et renvoie le fichier de la photo.
// La photo est publique (et peut être mise en cache partagé) si son annonce est validée ;
// sinon seuls l'auteur et l'administrateur la voient, les autres reçoivent 404.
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

// gererReservationDon traite POST /api/annonces/{id}/reserver, réservée aux particuliers et
// aux professionnels : la personne réserve un don en ligne, qui passe en « reservee » avec
// elle comme acheteur_id. Elle renvoie ensuite le détail de l'annonce (comme
// [Serveur.gererDetailAnnonce]).
//
// Erreurs : 400 si l'annonce est une vente ou son propre don, 404 si elle n'existe pas,
// 409 si le don n'est plus en ligne. Le donneur est notifié et retrouve les coordonnées
// de la personne dans Mes annonces.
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
	// FOR UPDATE verrouille l'annonce jusqu'à la fin de la transaction : si deux personnes
	// réservent le même don en même temps, la seconde voit le statut déjà « reservee ».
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
		"Ton don « "+titre+" » a été réservé par « "+nom+" ». Retrouve ses coordonnées dans Mes annonces pour convenir de la remise.",
		"mes-annonces")
	s.gererDetailAnnonce(w, r)
}

// gererAnnulationReservationDon traite DELETE /api/annonces/{id}/reservation, réservée à la
// personne qui a réservé le don et au donneur : la réservation est annulée et le don revient
// en ligne. L'autre partie est notifiée. Elle répond 404 s'il n'y a pas de réservation que
// cette personne peut annuler.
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
	// Une seule requête vérifie les droits et annule la réservation. La sous-requête « avant »
	// garde l'ancien acheteur_id, pour savoir qui notifier après sa remise à NULL.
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

// AnnonceModeration est une annonce vue par l'administrateur : avec le nom et l'e-mail de
// son auteur et les identifiants de toutes ses photos.
type AnnonceModeration struct {
	Annonce
	Auteur string `json:"auteur"`
	Photos []int  `json:"photos"`
}

// gererModerationAnnonces traite GET /api/admin/annonces, réservée aux administrateurs :
// la liste des [AnnonceModeration], de la plus ancienne à la plus récente. Le paramètre
// statut filtre la liste (en_attente par défaut, « tous » pour tout afficher).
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

// gererValidationAnnonce traite POST /api/annonces/{id}/valider, réservée aux
// administrateurs : l'annonce en attente est publiée (voir [Serveur.deciderAnnonce]).
func (s *Serveur) gererValidationAnnonce(w http.ResponseWriter, r *http.Request) {
	s.deciderAnnonce(w, r, "en_ligne")
}

// gererRefusAnnonce traite POST /api/annonces/{id}/refuser, réservée aux administrateurs :
// l'annonce en attente est refusée (voir [Serveur.deciderAnnonce]). Le corps contient le
// motif du refus, obligatoire, transmis à l'auteur dans sa notification : {"motif": "..."}.
func (s *Serveur) gererRefusAnnonce(w http.ResponseWriter, r *http.Request) {
	s.deciderAnnonce(w, r, "refusee")
}

// deciderAnnonce applique la décision de l'administrateur à une annonce en attente
// (nouveauStatut vaut en_ligne ou refusee), notifie son auteur et renvoie l'annonce.
// La condition statut = 'en_attente' dans la requête évite de traiter deux fois la même
// annonce : elle répond 409 si l'annonce n'existe pas ou a déjà été traitée.
func (s *Serveur) deciderAnnonce(w http.ResponseWriter, r *http.Request, nouveauStatut string) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	// Un refus doit être motivé : le motif est envoyé à l'auteur pour qu'il corrige son annonce.
	var entree struct {
		Motif string `json:"motif"`
	}
	if nouveauStatut == "refusee" {
		if err := json.NewDecoder(r.Body).Decode(&entree); err != nil || strings.TrimSpace(entree.Motif) == "" {
			envoyerErreur(w, http.StatusBadRequest, "motif obligatoire pour un refus")
			return
		}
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
		notifierUtilisateur(a.UtilisateurID, "Annonce refusée",
			"Ton annonce « "+a.Titre+" » a été refusée. Motif : "+strings.TrimSpace(entree.Motif))
	}

	envoyerJSON(w, http.StatusOK, a)
}
