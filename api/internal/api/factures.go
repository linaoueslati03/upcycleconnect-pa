package api

// Factures des commandes payées, conformes aux mentions obligatoires des fiches officielles
// service-public.gouv.fr F31808 (mentions obligatoires), F23208 (facturation) et F23211
// (pénalités de retard). La mise en page du PDF est dans factures_pdf.go.
//
// Qui facture quoi :
//   - formation, abonnement Premium, campagne publicitaire : UpcycleConnect vend la prestation,
//     la facture comporte la TVA (taux de informations_entreprise, 20 % par défaut) ;
//   - objet en vente : le vendeur est un membre. UpcycleConnect établit la facture de l'acheteur
//     au nom et pour le compte du vendeur (sans TVA si le vendeur est un particulier), puis une
//     seconde facture, adressée au vendeur, pour la commission qu'elle prélève (avec TVA).

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Entreprise est l'identité d'UpcycleConnect imprimée sur les factures (table
// informations_entreprise, migration 033).
type Entreprise struct {
	Denomination   string
	FormeJuridique string
	Capital        float64
	Adresse        string
	Siren          string
	TVA            string
	TauxTVA        float64
}

// ClientFacture est le destinataire d'une facture. Pour un professionnel, Siren et Adresse
// viennent de son SIRET et de l'adresse de son entreprise (espace professionnel).
type ClientFacture struct {
	Nom           string
	Email         string
	Siren         string
	Adresse       string
	Professionnel bool
}

// Facture rassemble tout ce qui est imprimé sur une facture. Une facture ne porte qu'une
// ligne : une commande achète toujours un seul élément.
type Facture struct {
	Titre          string    // « Facture » ou « Facture de commission »
	Numero         string    // attribué par [Serveur.emettreFacture]
	DateEmission   time.Time // jour où la facture est établie
	DateOperation  time.Time // jour de la vente ou de la prestation (paiement)
	Emetteur       Entreprise
	PourLeCompteDe string // vente d'un objet : le vendeur, au nom duquel la facture est établie
	Client         ClientFacture

	Designation string
	MontantTTC  float64
	// SoumiseTVA vaut false quand la TVA ne s'applique pas : MentionTVA dit alors pourquoi.
	SoumiseTVA bool
	MentionTVA string

	Nature            string // « Prestation de services » ou « Livraison de biens »
	ModePaiement      string // vide : « par carte bancaire (Stripe) »
	ReferencePaiement string
	Mentions          []string // phrases ajoutées sous le tableau (commission, etc.)
}

// MontantHT renvoie le montant hors taxe de la facture, voir [decomposerTTC].
func (f Facture) MontantHT() float64 {
	ht, _ := f.decomposer()
	return ht
}

// MontantTVA renvoie le montant de la TVA de la facture, voir [decomposerTTC].
func (f Facture) MontantTVA() float64 {
	_, tva := f.decomposer()
	return tva
}

// decomposer renvoie le HT et la TVA ; sans TVA, le HT est égal au TTC.
func (f Facture) decomposer() (float64, float64) {
	if !f.SoumiseTVA {
		return f.MontantTTC, 0
	}
	return decomposerTTC(f.MontantTTC, f.Emetteur.TauxTVA)
}

// decomposerTTC sépare un montant TTC en montant hors taxe et montant de TVA, arrondis au
// centime : HT = TTC / (1 + taux / 100), puis TVA = TTC − HT. Calculer la TVA par différence
// garantit que HT + TVA redonne exactement le TTC payé.
func decomposerTTC(ttc, tauxTVA float64) (ht, tva float64) {
	ht = math.Round(ttc/(1+tauxTVA/100)*100) / 100
	tva = math.Round((ttc-ht)*100) / 100
	return ht, tva
}

// formaterNumeroFacture renvoie le numéro d'une facture à partir de son année et de son rang
// dans l'année, par exemple FAC-2026-000001.
func formaterNumeroFacture(annee, rang int) string {
	return fmt.Sprintf("FAC-%d-%06d", annee, rang)
}

// lireEntreprise lit l'identité d'UpcycleConnect (informations_entreprise).
func (s *Serveur) lireEntreprise() (Entreprise, error) {
	var e Entreprise
	err := s.db.QueryRow(`SELECT denomination, forme_juridique, capital, adresse, siren, tva_intracommunautaire, taux_tva
		FROM informations_entreprise WHERE id = 1`).
		Scan(&e.Denomination, &e.FormeJuridique, &e.Capital, &e.Adresse, &e.Siren, &e.TVA, &e.TauxTVA)
	return e, err
}

// lireClientFacture lit le nom, l'e-mail et, pour un professionnel, le SIREN (les 9 premiers
// chiffres du SIRET) et l'adresse de l'entreprise d'un utilisateur.
func (s *Serveur) lireClientFacture(utilisateurID int) (ClientFacture, error) {
	var client ClientFacture
	var prenom, nom, role string
	var siret, adresse sql.NullString
	err := s.db.QueryRow(`
		SELECT u.prenom, u.nom, u.email, r.code, u.siret, u.adresse_entreprise
		FROM utilisateurs u JOIN roles r ON r.id = u.role_id
		WHERE u.id = $1`, utilisateurID).Scan(&prenom, &nom, &client.Email, &role, &siret, &adresse)
	if err != nil {
		return client, err
	}
	client.Nom = prenom + " " + nom
	client.Professionnel = role == roleProfessionnel
	if siret.Valid && len(siret.String) == 14 {
		client.Siren = siret.String[:9]
	}
	client.Adresse = adresse.String
	return client, nil
}

// emettreFacture attribue son numéro à la facture, produit le PDF et l'archive, le tout dans
// une seule transaction : si une étape échoue, rien n'est enregistré et le numéro n'est pas
// consommé, ce qui garde une numérotation continue (sans trou), comme l'exige la loi.
//
// Le verrou sur la table factures empêche deux paiements simultanés de prendre le même
// numéro. La facture est archivée dans documents au nom du destinataire, avec le type donné
// (« facture » pour l'acheteur, « facture_commission » pour le vendeur). Elle renvoie
// l'identifiant du document.
func (s *Serveur) emettreFacture(f Facture, typeDocument string, commandeID, destinataireID int) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("LOCK TABLE factures IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, err
	}
	annee := f.DateEmission.Year()
	var rang int
	if err := tx.QueryRow("SELECT COALESCE(MAX(rang), 0) + 1 FROM factures WHERE annee = $1", annee).Scan(&rang); err != nil {
		return 0, err
	}
	f.Numero = formaterNumeroFacture(annee, rang)

	contenu, err := genererPDFFacture(f)
	if err != nil {
		return 0, err
	}

	var documentID int
	err = tx.QueryRow(`
		INSERT INTO documents (type_document, titre, utilisateur_id, commande_id, cree_par, contenu_pdf)
		VALUES ($1, $2, $3, $4, $3, $5)
		RETURNING id`, typeDocument, f.Titre+" "+f.Numero+" : "+f.Designation, destinataireID, commandeID, contenu).
		Scan(&documentID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(`
		INSERT INTO factures (numero, annee, rang, commande_id, document_id, destinataire_id,
		                      montant_ht, montant_tva, montant_ttc, date_emission)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		f.Numero, annee, rang, commandeID, documentID, destinataireID,
		f.MontantHT(), f.MontantTVA(), f.MontantTTC, f.DateEmission)
	if err != nil {
		return 0, err
	}
	return documentID, tx.Commit()
}

// documentExistant renvoie l'identifiant du document d'un type donné déjà archivé pour une
// commande, ou 0 s'il n'y en a pas. Il rend la création des factures rejouable sans doublon.
func (s *Serveur) documentExistant(typeDocument string, commandeID int) (int, error) {
	var id int
	err := s.db.QueryRow("SELECT id FROM documents WHERE type_document = $1 AND commande_id = $2 LIMIT 1",
		typeDocument, commandeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// commandePayee lit une commande et vérifie qu'elle est payée.
func (s *Serveur) commandePayee(commandeID int) (Commande, error) {
	var c Commande
	if err := scannerCommande(s.db.QueryRow(`SELECT `+colonnesCommande+` FROM commandes WHERE id = $1`, commandeID), &c); err != nil {
		return c, err
	}
	if c.Statut != "payee" || c.DatePaiement == nil {
		return c, fmt.Errorf("la commande %d n'est pas payée", commandeID)
	}
	return c, nil
}

// VendeurObjet est le membre qui vend l'objet d'une commande de type vente.
type VendeurObjet struct {
	ID            int
	Nom           string
	Professionnel bool
	Siret         string
}

// lireVendeur lit le vendeur de l'annonce achetée par une commande de type vente.
func (s *Serveur) lireVendeur(annonceID int) (VendeurObjet, error) {
	var v VendeurObjet
	var prenom, nom, role string
	var siret sql.NullString
	err := s.db.QueryRow(`
		SELECT u.id, u.prenom, u.nom, r.code, u.siret
		FROM annonces a
		JOIN utilisateurs u ON u.id = a.utilisateur_id
		JOIN roles r ON r.id = u.role_id
		WHERE a.id = $1`, annonceID).Scan(&v.ID, &prenom, &nom, &role, &siret)
	v.Nom = prenom + " " + nom
	v.Professionnel = role == roleProfessionnel
	v.Siret = siret.String
	return v, err
}

// genererFacture crée la facture de l'acheteur d'une commande payée et l'archive à son nom
// (type « facture », visible dans Mon compte → Mes documents). Il n'y a qu'une facture par
// commande : si elle existe déjà, son identifiant est renvoyé.
func (s *Serveur) genererFacture(commandeID int) (int, error) {
	if id, err := s.documentExistant("facture", commandeID); err != nil || id != 0 {
		return id, err
	}
	c, err := s.commandePayee(commandeID)
	if err != nil {
		return 0, err
	}
	entreprise, err := s.lireEntreprise()
	if err != nil {
		return 0, err
	}
	client, err := s.lireClientFacture(c.UtilisateurID)
	if err != nil {
		return 0, err
	}
	var referencePaiement sql.NullString
	var commission, taux sql.NullFloat64
	if err := s.db.QueryRow(`SELECT p.stripe_id, p.montant_commission, p.taux_commission
		FROM commandes c LEFT JOIN paiements p ON p.id = c.paiement_id WHERE c.id = $1`, c.ID).
		Scan(&referencePaiement, &commission, &taux); err != nil {
		return 0, err
	}

	f := Facture{
		Titre:             "Facture",
		DateEmission:      time.Now(),
		DateOperation:     *c.DatePaiement,
		Emetteur:          entreprise,
		Client:            client,
		Designation:       designationsCommande[c.Type] + " « " + c.Libelle + " »",
		MontantTTC:        c.Montant,
		SoumiseTVA:        true,
		Nature:            "Prestation de services",
		ReferencePaiement: referencePaiement.String,
	}

	if c.Type == "vente" {
		vendeur, err := s.lireVendeur(c.ReferenceID)
		if err != nil {
			return 0, err
		}
		f.Nature = "Livraison de biens"
		if vendeur.Professionnel {
			// La TVA d'un vendeur professionnel dépend de son propre régime, que la plateforme ne
			// connaît pas : le prix qu'il a fixé est facturé tel quel.
			f.PourLeCompteDe = vendeur.Nom + ", professionnel (SIRET " + vendeur.Siret + ")"
			f.SoumiseTVA = false
			f.MentionTVA = "Prix TTC fixé par le vendeur, TVA selon son régime"
		} else {
			f.PourLeCompteDe = vendeur.Nom + ", particulier"
			f.SoumiseTVA = false
			f.MentionTVA = "TVA non applicable : vente d'un bien d'occasion par un particulier"
		}
		if commission.Valid && taux.Valid {
			f.Mentions = append(f.Mentions, fmt.Sprintf(
				"Ce prix comprend la commission de service d'UpcycleConnect (%s %%, soit %s TTC), facturée séparément au vendeur.",
				formaterNombre(taux.Float64), formaterEuros(commission.Float64)))
		}
	}

	return s.emettreFacture(f, "facture", c.ID, c.UtilisateurID)
}

// genererFactureCommission crée, pour la vente d'un objet, la facture de la commission
// prélevée par UpcycleConnect, adressée au vendeur (type « facture_commission », visible dans
// son Mon compte → Mes documents). Elle ne fait rien pour les autres commandes ; elle est
// rejouable sans doublon.
func (s *Serveur) genererFactureCommission(commandeID int) (int, error) {
	if id, err := s.documentExistant("facture_commission", commandeID); err != nil || id != 0 {
		return id, err
	}
	c, err := s.commandePayee(commandeID)
	if err != nil {
		return 0, err
	}
	if c.Type != "vente" {
		return 0, nil
	}
	var commission, taux sql.NullFloat64
	var referencePaiement sql.NullString
	if err := s.db.QueryRow(`SELECT p.montant_commission, p.taux_commission, p.stripe_id
		FROM commandes c JOIN paiements p ON p.id = c.paiement_id WHERE c.id = $1`, c.ID).
		Scan(&commission, &taux, &referencePaiement); err != nil {
		return 0, err
	}
	if !commission.Valid || commission.Float64 <= 0 {
		return 0, nil
	}
	entreprise, err := s.lireEntreprise()
	if err != nil {
		return 0, err
	}
	vendeur, err := s.lireVendeur(c.ReferenceID)
	if err != nil {
		return 0, err
	}
	client, err := s.lireClientFacture(vendeur.ID)
	if err != nil {
		return 0, err
	}

	f := Facture{
		Titre:         "Facture de commission",
		DateEmission:  time.Now(),
		DateOperation: *c.DatePaiement,
		Emetteur:      entreprise,
		Client:        client,
		Designation: fmt.Sprintf("Commission de service (%s %%) sur la vente de « %s » à %s",
			formaterNombre(taux.Float64), c.Libelle, formaterEuros(c.Montant)),
		MontantTTC: commission.Float64,
		SoumiseTVA: true,
		Nature:     "Prestation de services",
		// La commission est retenue sur le prix payé par l'acheteur : elle est donc déjà réglée.
		ModePaiement:      "par retenue sur le prix de vente payé par l'acheteur",
		ReferencePaiement: referencePaiement.String,
		Mentions: []string{"Le vendeur reçoit " + formaterEuros(c.Montant) + " - " + formaterEuros(commission.Float64) +
			" = " + formaterEuros(c.Montant-commission.Float64) + "."},
	}
	return s.emettreFacture(f, "facture_commission", c.ID, vendeur.ID)
}

// formaterEuros écrit un montant à la française, par exemple « 1 190,00 € ».
func formaterEuros(montant float64) string {
	texte := fmt.Sprintf("%.2f", montant)
	entier, decimales, _ := strings.Cut(texte, ".")
	signe := ""
	if strings.HasPrefix(entier, "-") {
		signe, entier = "-", entier[1:]
	}
	// Une espace tous les trois chiffres, en partant de la droite.
	var groupes []string
	for len(entier) > 3 {
		groupes = append([]string{entier[len(entier)-3:]}, groupes...)
		entier = entier[:len(entier)-3]
	}
	groupes = append([]string{entier}, groupes...)
	return signe + strings.Join(groupes, " ") + "," + decimales + " €"
}

// formaterNombre écrit un taux sans zéros inutiles, avec une virgule : 8 → « 8 », 7.5 → « 7,5 ».
func formaterNombre(valeur float64) string {
	texte := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", valeur), "0"), ".")
	return strings.Replace(texte, ".", ",", 1)
}
