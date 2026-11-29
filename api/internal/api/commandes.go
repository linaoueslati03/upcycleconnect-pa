package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/checkout/session"
)

// Ce fichier gère les achats : paiement des formations, objets, abonnements et campagnes publicitaires via Stripe Checkout.
//
// Le paiement est confirmé exclusivement par le webhook Stripe (stripe.go), qui appelle
// confirmerCommande : le retour du navigateur sur la page de succès ne suffit pas, car il
// peut être falsifié. Les réservations restent actives pendant 25 heures, un peu plus que
// la durée de vie par défaut d'une session Checkout (24 heures).
//
// Cycle de vie d'une commande : en_attente, puis payee, annulee ou expiree.

// dureeReservationStripe est le délai de paiement d'une commande, pendant lequel l'objet,
// la place ou la campagne reste réservé.
const (
	dureeReservationStripe = 25 * time.Hour
)

// designationsCommande donne, pour chaque type de commande, le début de la ligne
// « Désignation » de la facture.
var designationsCommande = map[string]string{
	"formation":  "Formation",
	"vente":      "Achat de l'objet",
	"abonnement": "Abonnement",
	"publicite":  "Campagne publicitaire (1 mois) pour",
}

// prefixer ajoute prefixe devant chaque colonne d'une liste « a, b, c », par exemple
// « c.a, c.b, c.c », pour réutiliser [colonnesCommande] dans une requête avec jointure.
func prefixer(colonnes, prefixe string) string {
	morceaux := strings.Split(colonnes, ",")
	for i, m := range morceaux {
		morceaux[i] = prefixe + strings.TrimSpace(m)
	}
	return strings.Join(morceaux, ", ")
}

// Erreurs renvoyées par la confirmation et l'annulation des commandes.
var (
	errCommandeIntrouvable = errors.New("commande introuvable")
	errCommandeTerminee    = errors.New("cette commande n'est plus en attente de paiement")
	errCommandeExpiree     = errors.New("le délai de paiement est dépassé, la réservation a été annulée")
)

// Commande représente un achat payé par Stripe. Type vaut formation, vente, abonnement ou
// publicite ; ReferenceID désigne selon le type la formation, l'annonce, le professionnel
// ou la campagne publicitaire. FactureID n'est rempli qu'à la lecture d'une commande payée.
type Commande struct {
	ID             int        `json:"id"`
	UtilisateurID  int        `json:"utilisateur_id"`
	Type           string     `json:"type"`
	ReferenceID    int        `json:"reference_id"`
	Libelle        string     `json:"libelle"`
	Montant        float64    `json:"montant"`
	Statut         string     `json:"statut"`
	Fournisseur    string     `json:"fournisseur"`
	DateCreation   time.Time  `json:"date_creation"`
	DateExpiration time.Time  `json:"date_expiration"`
	DatePaiement   *time.Time `json:"date_paiement"`
	FactureID      *int       `json:"facture_id"`
}

// CommandeEntree est le corps JSON attendu par POST /api/commandes. Pour une campagne
// publicitaire, ReferenceID est ignoré : CibleType et CibleID désignent l'élément mis en
// avant (projet ou annonce) et Montant le budget mensuel choisi.
type CommandeEntree struct {
	Type        string `json:"type"`
	ReferenceID int    `json:"reference_id"`
	// Campagne publicitaire : élément mis en avant (projet ou annonce) et budget mensuel
	CibleType string  `json:"cible_type"`
	CibleID   int     `json:"cible_id"`
	Montant   float64 `json:"montant"`
}

// colonnesCommande est la liste des colonnes lues par [scannerCommande], dans le même ordre.
const colonnesCommande = `id, utilisateur_id, type, reference_id, libelle, montant, statut, fournisseur,
	date_creation, date_expiration, date_paiement`

// scannerCommande lit une ligne de colonnes [colonnesCommande] dans c.
func scannerCommande(ligne interface{ Scan(...any) error }, c *Commande) error {
	return ligne.Scan(&c.ID, &c.UtilisateurID, &c.Type, &c.ReferenceID, &c.Libelle, &c.Montant, &c.Statut,
		&c.Fournisseur, &c.DateCreation, &c.DateExpiration, &c.DatePaiement)
}

// urlPaiement crée une session Stripe Checkout pour la commande et renvoie l'adresse de la
// page de paiement Stripe et l'identifiant de la session.
//
// Le montant est envoyé en centimes. L'identifiant de la commande est placé dans
// ClientReferenceID et dans les métadonnées, pour que le webhook retrouve la commande.
// Après le paiement (ou l'abandon), Stripe renvoie le navigateur vers
// FRONTEND_URL/espace/paiement (http://localhost:8082 par défaut). Elle renvoie une
// erreur si STRIPE_SECRET_KEY n'est pas configurée.
func urlPaiement(c Commande) (string, string, error) {
	stripe.Key = os.Getenv("STRIPE_SECRET_KEY")

	if stripe.Key == "" {
		return "", "", errors.New(
			"STRIPE_SECRET_KEY n'est pas configurée",
		)
	}

	baseURL := os.Getenv("FRONTEND_URL")

	if baseURL == "" {
		baseURL = "http://localhost:8082"
	}

	successURL := fmt.Sprintf(
		"%s/espace/paiement?commande=%d&stripe=success",
		baseURL,
		c.ID,
	)

	cancelURL := fmt.Sprintf(
		"%s/espace/paiement?commande=%d&stripe=cancel",
		baseURL,
		c.ID,
	)

	montantCentimes := int64(math.Round(c.Montant * 100))

	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String(
			string(stripe.CheckoutSessionModePayment),
		),

		SuccessURL: stripe.String(successURL),
		CancelURL:  stripe.String(cancelURL),

		ClientReferenceID: stripe.String(
			strconv.Itoa(c.ID),
		),

		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Quantity: stripe.Int64(1),
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(string(stripe.CurrencyEUR)),
					UnitAmount: stripe.Int64(montantCentimes),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name:        stripe.String(c.Libelle),
						Description: stripe.String("Commande UpcycleConnect"),
					},
				},
			},
		},
	}

	// Permet de retrouver la commande dans le webhook Stripe.
	params.AddMetadata(
		"commande_id",
		strconv.Itoa(c.ID),
	)

	sessionStripe, err := session.New(params)

	if err != nil {
		return "", "", fmt.Errorf(
			"création de la session Stripe impossible : %w",
			err,
		)
	}

	return sessionStripe.URL, sessionStripe.ID, nil
}

// libererCommandesExpirees traite les commandes en attente dont le délai de paiement est
// dépassé : l'objet en vente est remis en ligne, la campagne publicitaire en attente est
// annulée et la commande passe à « expiree ».
//
// Il n'y a pas de tâche planifiée : cette fonction est appelée avant chaque lecture ou
// création qui dépend de ces réservations (liste des annonces, campagnes, commandes).
func libererCommandesExpirees(ex executeur) error {
	if _, err := ex.Exec(`
		UPDATE annonces a SET statut = 'en_ligne'
		FROM commandes c
		WHERE c.type = 'vente' AND c.reference_id = a.id AND c.statut = 'en_attente'
		  AND c.date_expiration < now() AND a.statut = 'reservee' AND a.acheteur_id IS NULL`); err != nil {
		return err
	}
	if _, err := ex.Exec(`
		UPDATE campagnes_publicitaires cp SET statut = 'annulee'
		FROM commandes c
		WHERE c.type = 'publicite' AND c.reference_id = cp.id AND c.statut = 'en_attente'
		  AND c.date_expiration < now() AND cp.statut = 'en_attente'`); err != nil {
		return err
	}
	_, err := ex.Exec("UPDATE commandes SET statut = 'expiree' WHERE statut = 'en_attente' AND date_expiration < now()")
	return err
}

// gererCreationCommande traite POST /api/commandes (corps [CommandeEntree]). Les droits
// dépendent du type : formation pour les particuliers, vente pour les particuliers et les
// professionnels, abonnement et publicite pour les professionnels (403 sinon).
//
// Elle vérifie l'achat, réserve ce qui doit l'être et crée la commande en attente (201),
// ou réutilise une commande identique encore en attente (200). La réponse contient la
// commande et url_paiement, l'adresse de la page Stripe vers laquelle le front redirige.
func (s *Serveur) gererCreationCommande(w http.ResponseWriter, r *http.Request) {
	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var entree CommandeEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	switch {
	case entree.Type == "formation" && role != roleParticulier:
		envoyerErreur(w, http.StatusForbidden, "seuls les particuliers peuvent s'inscrire à une formation")
		return
	case entree.Type == "vente" && role != roleParticulier && role != roleProfessionnel:
		envoyerErreur(w, http.StatusForbidden, "seuls les particuliers et les professionnels peuvent acheter un objet")
		return
	case (entree.Type == "abonnement" || entree.Type == "publicite") && role != roleProfessionnel:
		envoyerErreur(w, http.StatusForbidden, "réservé aux professionnels")
		return
	case entree.Type != "formation" && entree.Type != "vente" && entree.Type != "abonnement" && entree.Type != "publicite":
		envoyerErreur(w, http.StatusBadRequest, "type invalide (formation, vente, abonnement ou publicite attendu)")
		return
	}

	switch entree.Type {
	case "abonnement":
		// Un abonnement par professionnel : la référence est le professionnel lui-même.
		// Pour une publicité, la campagne n'existe pas encore : elle est créée plus bas par
		// verifierAchatPublicite, qui fournit la référence.
		entree.ReferenceID = utilisateurID
	case "publicite":
		entree.ReferenceID = 0
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	if err := libererCommandesExpirees(tx); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	// Réutilise une commande encore en attente pour éviter les doublons (double-clic, retour
	// arrière). Une nouvelle session Stripe est tout de même créée par repondreCommande.
	var c Commande
	if entree.Type == "publicite" {
		err = scannerCommande(tx.QueryRow(`SELECT `+prefixer(colonnesCommande, "c.")+`
			FROM commandes c
			JOIN campagnes_publicitaires cp ON cp.id = c.reference_id
			WHERE c.utilisateur_id = $1
			  AND c.type = 'publicite'
			  AND c.statut = 'en_attente'
			  AND cp.cible_type = $2
			  AND cp.cible_id = $3
			  AND cp.montant_mensuel = $4`,
			utilisateurID, entree.CibleType, entree.CibleID, entree.Montant), &c)
	} else {
		err = scannerCommande(tx.QueryRow(`SELECT `+colonnesCommande+`
			FROM commandes
			WHERE utilisateur_id = $1
			  AND type = $2
			  AND reference_id = $3
			  AND statut = 'en_attente'
			  AND date_expiration > now()
			ORDER BY date_creation DESC
			LIMIT 1`,
			utilisateurID, entree.Type, entree.ReferenceID), &c)
	}

	if err == nil {
		if err := tx.Commit(); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		s.repondreCommande(w, http.StatusOK, c)
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	var libelle string
	var montant float64
	var code int
	var message string
	switch entree.Type {
	case "formation":
		libelle, montant, code, message = verifierAchatFormation(tx, utilisateurID, entree.ReferenceID)
	case "vente":
		libelle, montant, code, message = verifierAchatObjet(tx, utilisateurID, entree.ReferenceID)
	case "abonnement":
		libelle, montant, code, message = verifierAchatAbonnement(tx, utilisateurID)
	case "publicite":
		entree.ReferenceID, libelle, montant, code, message = verifierAchatPublicite(tx, utilisateurID, entree)
	}
	if code != 0 {
		envoyerErreur(w, code, message)
		return
	}

	err = scannerCommande(tx.QueryRow(`
		INSERT INTO commandes (
			utilisateur_id, type, reference_id, libelle, montant, fournisseur, date_expiration
		)
		VALUES ($1, $2, $3, $4, $5, 'stripe', now() + $6::interval)
		RETURNING `+colonnesCommande,
		utilisateurID, entree.Type, entree.ReferenceID, libelle, montant,
		fmt.Sprintf("%d seconds", int(dureeReservationStripe.Seconds())),
	), &c)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "impossible de créer la commande")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	s.repondreCommande(w, http.StatusCreated, c)
}

// repondreCommande crée la session Stripe de la commande, enregistre son identifiant dans
// commandes.reference_externe et répond {"commande": …, "url_paiement": …} avec le code
// donné. Elle répond 503 si Stripe n'est pas configuré ou refuse la session.
func (s *Serveur) repondreCommande(
	w http.ResponseWriter,
	code int,
	c Commande,
) {
	url, referenceExterne, err := urlPaiement(c)

	if err != nil {
		envoyerErreur(
			w,
			http.StatusServiceUnavailable,
			err.Error(),
		)
		return
	}

	// Enregistre l'identifiant de la session Stripe : seule la dernière session créée pourra
	// confirmer la commande (voir confirmerCommande).
	_, err = s.db.Exec(`
        UPDATE commandes
        SET reference_externe = $1
        WHERE id = $2
          AND statut = 'en_attente'
    `, referenceExterne, c.ID)

	if err != nil {
		envoyerErreur(
			w,
			http.StatusInternalServerError,
			"impossible d'enregistrer la session de paiement",
		)
		return
	}

	envoyerJSON(w, code, map[string]any{
		"commande":     c,
		"url_paiement": url,
	})
}

// verifierAchatFormation vérifie qu'une formation payante peut être achetée : publiée, pas
// encore commencée, payante, utilisateur pas encore inscrit et places disponibles. Elle
// renvoie le libellé et le prix, ou un code HTTP et un message d'erreur.
//
// Les commandes en attente comptent comme des places occupées, pour ne pas vendre plus de
// places qu'il n'y en a pendant les paiements en cours. FOR UPDATE verrouille la formation
// pour que deux achats simultanés ne prennent pas la dernière place.
func verifierAchatFormation(tx *sql.Tx, utilisateurID, formationID int) (string, float64, int, string) {
	var titre, statut string
	var tarif sql.NullFloat64
	var nbPlaces sql.NullInt64
	var dejaCommencee bool
	err := tx.QueryRow(`SELECT titre, statut, tarif, nb_places, date_debut <= now() FROM formations WHERE id = $1 FOR UPDATE`,
		formationID).Scan(&titre, &statut, &tarif, &nbPlaces, &dejaCommencee)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", 0, http.StatusNotFound, "formation introuvable"
	case err != nil:
		return "", 0, http.StatusInternalServerError, "erreur serveur"
	case statut != "publie":
		return "", 0, http.StatusBadRequest, "cette formation n'est pas publiée"
	case dejaCommencee:
		return "", 0, http.StatusBadRequest, "cette formation a déjà commencé"
	case !tarif.Valid || tarif.Float64 <= 0:
		return "", 0, http.StatusBadRequest, "cette formation est gratuite : inscrivez-vous directement"
	}

	var dejaInscrit bool
	var occupees int
	err = tx.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM inscriptions WHERE utilisateur_id = $1 AND type_offre = 'formation' AND offre_id = $2),
		       (SELECT count(*) FROM inscriptions WHERE type_offre = 'formation' AND offre_id = $2)
		     + (SELECT count(*) FROM commandes WHERE type = 'formation' AND reference_id = $2 AND statut = 'en_attente')`,
		utilisateurID, formationID).Scan(&dejaInscrit, &occupees)
	switch {
	case err != nil:
		return "", 0, http.StatusInternalServerError, "erreur serveur"
	case dejaInscrit:
		return "", 0, http.StatusConflict, "vous êtes déjà inscrit à cette formation"
	case nbPlaces.Valid && occupees >= int(nbPlaces.Int64):
		return "", 0, http.StatusConflict, "plus de places disponibles"
	}
	return titre, tarif.Float64, 0, ""
}

// verifierAchatObjet vérifie qu'une annonce de vente en ligne peut être achetée (pas par
// son propre vendeur) et la passe en « reservee » pendant le paiement, sans acheteur_id :
// c'est ce qui la distingue d'un don réservé. Elle renvoie le titre et le prix, ou un code
// HTTP et un message d'erreur.
func verifierAchatObjet(tx *sql.Tx, utilisateurID, annonceID int) (string, float64, int, string) {
	var vendeurID int
	var titre, typeAnnonce, statut string
	var prix sql.NullFloat64
	err := tx.QueryRow(`SELECT utilisateur_id, titre, type, prix, statut FROM annonces WHERE id = $1 FOR UPDATE`, annonceID).
		Scan(&vendeurID, &titre, &typeAnnonce, &prix, &statut)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", 0, http.StatusNotFound, "annonce introuvable"
	case err != nil:
		return "", 0, http.StatusInternalServerError, "erreur serveur"
	case typeAnnonce != "vente" || !prix.Valid || prix.Float64 <= 0:
		return "", 0, http.StatusBadRequest, "cet objet n'est pas en vente"
	case vendeurID == utilisateurID:
		return "", 0, http.StatusBadRequest, "vous ne pouvez pas acheter votre propre objet"
	case statut != "en_ligne":
		return "", 0, http.StatusConflict, "cet objet n'est plus disponible"
	}
	if _, err := tx.Exec("UPDATE annonces SET statut = 'reservee' WHERE id = $1", annonceID); err != nil {
		return "", 0, http.StatusInternalServerError, "erreur serveur"
	}
	return titre, prix.Float64, 0, ""
}

// commandeDeLaRequete lit la commande {id} de la route, avec sa facture éventuelle, en
// vérifiant qu'elle appartient à la personne connectée. En cas d'échec, elle répond
// elle-même (401, 400 ou 404) et renvoie false. Les commandes expirées sont libérées avant
// la lecture, pour que le statut renvoyé soit à jour.
func (s *Serveur) commandeDeLaRequete(w http.ResponseWriter, r *http.Request) (Commande, bool) {
	var c Commande
	utilisateurID, _ := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return c, false
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return c, false
	}
	if err := libererCommandesExpirees(s.db); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return c, false
	}

	// Une commande ne peut être consultée que par son acheteur.
	err = scannerCommande(s.db.QueryRow(
		`SELECT `+colonnesCommande+` FROM commandes WHERE id = $1 AND utilisateur_id = $2`,
		id, utilisateurID,
	), &c)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "commande introuvable")
		return c, false
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return c, false
	}

	var facture sql.NullInt64
	if err := s.db.QueryRow(
		"SELECT id FROM documents WHERE type_document = 'facture' AND commande_id = $1 LIMIT 1",
		c.ID,
	).Scan(&facture); err == nil {
		v := int(facture.Int64)
		c.FactureID = &v
	}
	return c, true
}

// gererDetailCommande traite GET /api/commandes/{id}, réservée à l'acheteur : elle renvoie
// la commande et sa facture éventuelle. Le front l'appelle au retour de Stripe pour savoir
// si le webhook a confirmé le paiement.
func (s *Serveur) gererDetailCommande(w http.ResponseWriter, r *http.Request) {
	if c, ok := s.commandeDeLaRequete(w, r); ok {
		envoyerJSON(w, http.StatusOK, c)
	}
}

// gererReprisePaiement traite POST /api/commandes/{id}/payer, réservé à l'acheteur : il relance
// le paiement d'une commande encore en attente (retour sur la page de paiement sans avoir payé)
// et répond {"commande": …, "url_paiement": …} comme la création d'une commande.
//
// L'ancienne session Stripe est d'abord fermée, pour qu'une seule session reste payable. Si elle
// a déjà été payée, la réponse est 409 : la confirmation arrive par le webhook.
func (s *Serveur) gererReprisePaiement(w http.ResponseWriter, r *http.Request) {
	c, ok := s.commandeDeLaRequete(w, r)
	if !ok {
		return
	}
	if c.Statut != "en_attente" {
		envoyerErreur(w, http.StatusConflict, "cette commande n'est plus en attente")
		return
	}

	stripe.Key = os.Getenv("STRIPE_SECRET_KEY")
	if stripe.Key == "" {
		envoyerErreur(w, http.StatusServiceUnavailable, "configuration Stripe manquante")
		return
	}

	var ancienneSession sql.NullString
	if err := s.db.QueryRow("SELECT reference_externe FROM commandes WHERE id = $1", c.ID).Scan(&ancienneSession); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if ancienneSession.String != "" {
		sessionStripe, err := session.Get(ancienneSession.String, nil)
		if err != nil {
			envoyerErreur(w, http.StatusServiceUnavailable, "session Stripe introuvable, réessayez plus tard")
			return
		}
		switch sessionStripe.Status {
		case stripe.CheckoutSessionStatusComplete:
			envoyerErreur(w, http.StatusConflict, "ce paiement a déjà été effectué, sa confirmation est en cours")
			return
		case stripe.CheckoutSessionStatusOpen:
			if _, err := session.Expire(ancienneSession.String, nil); err != nil {
				envoyerErreur(w, http.StatusConflict, "impossible de fermer l'ancienne session Stripe, vérifiez le paiement")
				return
			}
		}
	}

	s.repondreCommande(w, http.StatusOK, c)
}

// gererAnnulationCommande traite POST /api/commandes/{id}/annuler, réservée à l'acheteur :
// elle annule une commande encore en attente et libère ce qui était réservé, puis renvoie
// la commande. Elle répond 409 si la commande n'est plus en attente ou si la session Stripe
// ne peut pas être fermée (par exemple parce qu'elle vient d'être payée).
func (s *Serveur) gererAnnulationCommande(
	w http.ResponseWriter,
	r *http.Request,
) {
	c, ok := s.commandeDeLaRequete(w, r)

	if !ok {
		return
	}

	utilisateurID, _ := s.roleConnecte(r)

	if c.UtilisateurID != utilisateurID {
		envoyerErreur(
			w,
			http.StatusForbidden,
			"vous ne pouvez pas annuler cette commande",
		)
		return
	}

	if c.Statut != "en_attente" {
		envoyerErreur(
			w,
			http.StatusConflict,
			"cette commande n'est plus en attente",
		)
		return
	}

	// La session Checkout est d'abord expirée côté Stripe : si elle restait ouverte, la
	// personne pourrait encore payer une commande annulée.
	stripe.Key = os.Getenv("STRIPE_SECRET_KEY")

	if stripe.Key == "" {
		envoyerErreur(
			w,
			http.StatusServiceUnavailable,
			"configuration Stripe manquante",
		)
		return
	}

	var referenceExterne string

	err := s.db.QueryRow(`
        SELECT reference_externe
        FROM commandes
        WHERE id = $1
    `, c.ID).Scan(&referenceExterne)

	if err != nil || referenceExterne == "" {
		envoyerErreur(
			w,
			http.StatusConflict,
			"session Stripe introuvable, vérifiez le statut du paiement",
		)
		return
	}

	// Ferme la session Checkout côté Stripe.
	_, err = session.Expire(
		referenceExterne,
		nil,
	)

	if err != nil {
		// Si la session est déjà payée ou ne peut être expirée,
		// on ne libère pas la commande.
		envoyerErreur(
			w,
			http.StatusConflict,
			"impossible de fermer la session Stripe, vérifiez le paiement",
		)
		return
	}

	// Annulation de la commande dans UpcycleConnect
	// uniquement après fermeture de la session Stripe.
	err = s.annulerCommande(c.ID, "annulee")

	if errors.Is(err, errCommandeTerminee) {
		envoyerErreur(
			w,
			http.StatusConflict,
			err.Error(),
		)
		return
	}

	if err != nil {
		envoyerErreur(
			w,
			http.StatusInternalServerError,
			"erreur serveur",
		)
		return
	}

	s.gererDetailCommande(w, r)
}

// confirmerCommande valide une commande payée ; elle est appelée uniquement par le webhook
// Stripe, avec l'identifiant de la session Checkout payée (cs_…) et celui du paiement
// Stripe (PaymentIntent, pi_…). La session doit être la dernière créée pour la commande
// (commandes.reference_externe) : une ancienne session ne confirme rien. Le paiement est
// enregistré avec l'identifiant pi_… (paiements.stripe_id). Dans une seule transaction, elle
// crée ce que la commande achète :
//
//   - formation : l'inscription payée et les points de score ;
//   - abonnement : l'abonnement actif et le passage du compte en Premium ;
//   - publicite : l'activation de la campagne ;
//   - vente : l'annonce cédée à l'acheteur et les points du vendeur.
//
// Elle enregistre ensuite le paiement (enregistrerPaiement) et marque la commande payée.
// Une commande déjà payée est renvoyée telle quelle, ce qui rend le webhook rejouable sans
// double effet ; une commande expirée est annulée ([errCommandeExpiree]).
//
// Les documents (attestation, facture, contrat) et les notifications sont produits après la
// validation de la transaction : leur échec ne peut pas annuler un achat payé.
func (s *Serveur) confirmerCommande(id int, sessionID, paiementStripe string) (Commande, error) {
	var c Commande
	tx, err := s.db.Begin()
	if err != nil {
		return c, err
	}
	defer tx.Rollback()

	err = scannerCommande(tx.QueryRow(`SELECT `+colonnesCommande+` FROM commandes WHERE id = $1 FOR UPDATE`, id), &c)
	if errors.Is(err, sql.ErrNoRows) {
		return c, errCommandeIntrouvable
	}
	if err != nil {
		return c, err
	}

	// N'accepte que la session Checkout actuellement associée à cette commande.
	// Cela empêche une ancienne session (remplacée lors d'une nouvelle tentative)
	// de valider la commande.
	var sessionEnregistree sql.NullString
	if err := tx.QueryRow(
		"SELECT reference_externe FROM commandes WHERE id = $1",
		id,
	).Scan(&sessionEnregistree); err != nil {
		return c, err
	}
	if !sessionEnregistree.Valid || sessionEnregistree.String == "" || sessionEnregistree.String != sessionID {
		return c, errCommandeTerminee
	}

	if c.Statut == "payee" {
		return c, nil
	}
	if c.Statut != "en_attente" {
		return c, errCommandeTerminee
	}
	if time.Now().After(c.DateExpiration) {
		tx.Rollback()
		_ = s.annulerCommande(c.ID, "expiree")
		return c, errCommandeExpiree
	}

	var inscriptionID int
	var destinataireID int
	referencePaiement := c.ReferenceID
	var titreNotification, messageNotification, lienNotification string
	if c.Type == "formation" {
		err = tx.QueryRow(`
			INSERT INTO inscriptions (utilisateur_id, type_offre, offre_id, statut_paiement, montant_paye)
			VALUES ($1, 'formation', $2, 'paye', $3)
			RETURNING id`, c.UtilisateurID, c.ReferenceID, c.Montant).Scan(&inscriptionID)
		if err == nil {
			err = ajouterPointsScore(tx, c.UtilisateurID, pointsInscriptionOffre, "Inscription à une offre")
		}
		if err == nil {
			err = tx.QueryRow("SELECT createur_id FROM formations WHERE id = $1", c.ReferenceID).Scan(&destinataireID)
		}
		titreNotification = "Nouvelle inscription"
		messageNotification = "Une personne vient de s'inscrire et de payer ta formation « " + c.Libelle + " »."
		lienNotification = "formations"
	} else if c.Type == "abonnement" {
		var abonnementID int
		err = tx.QueryRow(`
			INSERT INTO abonnements (utilisateur_id, montant_mensuel, statut, stripe_abonnement_id, date_fin)
			VALUES ($1, $2, 'actif', $3, (CURRENT_DATE + interval '1 month')::date) RETURNING id`, c.UtilisateurID, c.Montant, paiementStripe).Scan(&abonnementID)
		if err == nil {
			_, err = tx.Exec("UPDATE utilisateurs SET abonnement = 'premium' WHERE id = $1", c.UtilisateurID)
		}
		// Le paiement d'abonnement référence l'abonnement (même convention que les données existantes)
		referencePaiement = abonnementID
	} else if c.Type == "publicite" {
		var resultat sql.Result
		resultat, err = tx.Exec(`UPDATE campagnes_publicitaires SET statut = 'active', date_debut = CURRENT_DATE,
			date_fin = (CURRENT_DATE + interval '1 month')::date
			WHERE id = $1 AND statut = 'en_attente'`, c.ReferenceID)
		if err == nil {
			if n, _ := resultat.RowsAffected(); n == 0 {
				return c, errCommandeTerminee
			}
		}
	} else {
		err = tx.QueryRow(`
			UPDATE annonces SET statut = 'cedee', acheteur_id = $1
			WHERE id = $2 AND statut = 'reservee' AND acheteur_id IS NULL
			RETURNING utilisateur_id`, c.UtilisateurID, c.ReferenceID).Scan(&destinataireID)
		if errors.Is(err, sql.ErrNoRows) {
			return c, errCommandeTerminee
		}
		if err == nil {
			err = ajouterPointsScore(tx, destinataireID, pointsAnnonceCedee, "Annonce cédée")
		}
		titreNotification = "Objet vendu !"
		messageNotification = "Ton objet « " + c.Libelle + " » a été acheté et payé."
		lienNotification = "mes-annonces"
	}
	if err != nil {
		return c, err
	}

	paiementID, err := enregistrerPaiement(tx, c.UtilisateurID, c.Type, &referencePaiement, c.Montant, paiementStripe)
	if err != nil {
		return c, err
	}
	err = scannerCommande(tx.QueryRow(`
		UPDATE commandes SET statut = 'payee', paiement_id = $1, reference_externe = $2, date_paiement = now()
		WHERE id = $3
		RETURNING `+colonnesCommande, paiementID, sessionID, c.ID), &c)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return c, err
	}

	// Après l'enregistrement : documents et notifications ne peuvent plus faire échouer l'achat
	if inscriptionID != 0 {
		archiverAutomatiquement(fmt.Sprintf("attestation de l'inscription %d", inscriptionID), func() (int, error) {
			return s.genererAttestation(inscriptionID, c.UtilisateurID)
		})
	}
	archiverAutomatiquement(fmt.Sprintf("facture de la commande %d", c.ID), func() (int, error) {
		return s.genererFacture(c.ID)
	})
	if c.Type == "abonnement" || c.Type == "publicite" {
		archiverAutomatiquement(fmt.Sprintf("contrat de la commande %d", c.ID), func() (int, error) {
			return s.genererContratCommande(c.ID)
		})
	}
	if destinataireID != 0 && destinataireID != c.UtilisateurID {
		notifierAvecLien(destinataireID, titreNotification, messageNotification, lienNotification)
	}
	// L'acheteur d'un objet est aussi prévenu : il le retrouve, avec sa facture, dans Annonces → Mes objets
	if c.Type == "vente" {
		notifierAvecLien(c.UtilisateurID, "Achat confirmé",
			"Ton achat « "+c.Libelle+" » est confirmé. Retrouve l'objet et sa facture dans Annonces, onglet Mes objets.",
			fmt.Sprintf("annonces?annonce=%d", c.ReferenceID))
	}
	return c, nil
}

// annulerCommande fait passer une commande en attente au statut statutFinal (annulee ou
// expiree), remet en ligne l'objet réservé et annule la campagne publicitaire en attente.
//
// Si la commande a déjà ce statut, elle ne fait rien (le webhook peut être reçu plusieurs
// fois) ; si elle a un autre statut, elle renvoie [errCommandeTerminee].
func (s *Serveur) annulerCommande(id int, statutFinal string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var c Commande
	err = scannerCommande(tx.QueryRow(`SELECT `+colonnesCommande+` FROM commandes WHERE id = $1 FOR UPDATE`, id), &c)
	if errors.Is(err, sql.ErrNoRows) {
		return errCommandeIntrouvable
	}
	if err != nil {
		return err
	}
	if c.Statut != "en_attente" {
		if c.Statut == statutFinal {
			return nil
		}
		return errCommandeTerminee
	}
	if _, err := tx.Exec("UPDATE commandes SET statut = $1 WHERE id = $2", statutFinal, id); err != nil {
		return err
	}
	if c.Type == "vente" {
		if _, err := tx.Exec(`UPDATE annonces SET statut = 'en_ligne'
			WHERE id = $1 AND statut = 'reservee' AND acheteur_id IS NULL`, c.ReferenceID); err != nil {
			return err
		}
	}
	if c.Type == "publicite" {
		if _, err := tx.Exec(`UPDATE campagnes_publicitaires SET statut = 'annulee'
			WHERE id = $1 AND statut = 'en_attente'`, c.ReferenceID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// genererFacture crée la facture PDF d'une commande payée, l'archive dans documents au nom
// de l'acheteur et renvoie son identifiant. Il n'y a qu'une facture par commande : si elle
// existe déjà, son identifiant est renvoyé. La commission UpcycleConnect apparaît pour une
// vente quand elle a été enregistrée avec le paiement.
func (s *Serveur) genererFacture(commandeID int) (int, error) {
	var existant int
	err := s.db.QueryRow("SELECT id FROM documents WHERE type_document = 'facture' AND commande_id = $1 LIMIT 1", commandeID).
		Scan(&existant)
	if err == nil {
		return existant, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	var c Commande
	if err := scannerCommande(s.db.QueryRow(`SELECT `+colonnesCommande+` FROM commandes WHERE id = $1`, commandeID), &c); err != nil {
		return 0, err
	}
	if c.Statut != "payee" || c.DatePaiement == nil {
		return 0, fmt.Errorf("la commande %d n'est pas payée", commandeID)
	}
	var prenom, nom, email string
	var reference sql.NullString
	var taux, commission sql.NullFloat64
	err = s.db.QueryRow(`
		SELECT u.prenom, u.nom, u.email, p.stripe_id, p.taux_commission, p.montant_commission
		FROM commandes c
		JOIN utilisateurs u ON u.id = c.utilisateur_id
		LEFT JOIN paiements p ON p.id = c.paiement_id
		WHERE c.id = $1`, commandeID).Scan(&prenom, &nom, &email, &reference, &taux, &commission)
	if err != nil {
		return 0, err
	}

	numero := fmt.Sprintf("F-%d-%06d", c.DatePaiement.Year(), c.ID)
	moyen := "Carte bancaire (Stripe)"
	lignes := []string{
		"Facture n° " + numero,
		"Date : " + c.DatePaiement.Format("02/01/2006 15:04"),
		"Client : " + prenom + " " + nom + " (" + email + ")",
		"Désignation : " + designationsCommande[c.Type] + " « " + c.Libelle + " »",
	}
	if c.Type == "vente" {
		var vendeurPrenom, vendeurNom string
		if err := s.db.QueryRow(`SELECT u.prenom, u.nom FROM annonces a JOIN utilisateurs u ON u.id = a.utilisateur_id
			WHERE a.id = $1`, c.ReferenceID).Scan(&vendeurPrenom, &vendeurNom); err == nil {
			lignes = append(lignes, "Vendeur : "+vendeurPrenom+" "+vendeurNom)
		}
	}
	lignes = append(lignes, fmt.Sprintf("Montant payé : %.2f € TTC", c.Montant))
	if commission.Valid && taux.Valid {
		lignes = append(lignes, fmt.Sprintf("dont commission UpcycleConnect : %.2f € (%.2f %%)", commission.Float64, taux.Float64))
	}
	lignes = append(lignes, "Moyen de paiement : "+moyen)
	if reference.Valid {
		lignes = append(lignes, "Référence du paiement : "+reference.String)
	}

	contenu, err := genererPDF("Facture", lignes)
	if err != nil {
		return 0, err
	}
	var id int
	err = s.db.QueryRow(`
		INSERT INTO documents (type_document, titre, utilisateur_id, commande_id, cree_par, contenu_pdf)
		VALUES ('facture', $1, $2, $3, $2, $4)
		RETURNING id`, "Facture "+numero+" : "+c.Libelle, c.UtilisateurID, c.ID, contenu).Scan(&id)
	return id, err
}
