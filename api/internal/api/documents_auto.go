package api

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/go-pdf/fpdf/contrib/barcode"
)

// Génération automatique des documents PDF (« générés automatiquement… un double sera conservé »).
// Les PDF sont construits ici, puis archivés dans la table documents :
//   - la fiche d'une prestation quand elle est publiée ;
//   - l'attestation d'une inscription quand un particulier s'inscrit ;
//   - le bon de dépôt (code d'ouverture + code-barre) quand un dépôt est validé.
// La génération se fait après l'enregistrement de l'action : si le PDF échoue, l'action reste faite
// et l'erreur est notée dans les journaux.

// libellesTypeOffre donne le libellé affiché dans les PDF pour chaque type d'offre.
var libellesTypeOffre = map[string]string{
	"atelier":   "Atelier",
	"evenement": "Événement",
	"formation": "Formation",
}

// construireFicheOffre produit le PDF de la fiche d'une prestation (atelier, evenement ou
// formation) sans l'enregistrer. Il renvoie aussi son titre et son statut, avec lesquels
// la route de téléchargement vérifie les droits.
func (s *Serveur) construireFicheOffre(typeOffre string, id int) (titre, statut string, contenu []byte, err error) {
	table, ok := tableParTypeOffre[typeOffre]
	if !ok {
		return "", "", nil, fmt.Errorf("type d'offre invalide : %s", typeOffre)
	}

	var description string
	var dateDebut time.Time
	var dateFin sql.NullTime
	var lieu sql.NullString
	err = s.db.QueryRow(
		"SELECT titre, description, date_debut, date_fin, lieu, statut FROM "+table+" WHERE id = $1", id,
	).Scan(&titre, &description, &dateDebut, &dateFin, &lieu, &statut)
	if err != nil {
		return "", "", nil, err
	}

	libelleType := libellesTypeOffre[typeOffre]
	lignes := []string{
		"Type : " + libelleType,
		"Titre : " + titre,
		"Description : " + description,
		"Date de début : " + dateDebut.Format("02/01/2006 15:04"),
		"Statut : " + statut,
	}
	if dateFin.Valid {
		lignes = append(lignes, "Date de fin : "+dateFin.Time.Format("02/01/2006 15:04"))
	}
	if lieu.Valid {
		lignes = append(lignes, "Lieu : "+lieu.String)
	}

	contenu, err = genererPDF("Fiche "+libelleType, lignes)
	return titre, statut, contenu, err
}

// genererFicheOffre construit la fiche d'une offre, l'archive dans la table documents
// (type fiche_<type>) et renvoie l'identifiant du document. Chaque appel crée un nouveau
// document : une offre republiée après modification a donc plusieurs fiches successives.
func (s *Serveur) genererFicheOffre(typeOffre string, id, auteurID int) (int, error) {
	titre, _, contenu, err := s.construireFicheOffre(typeOffre, id)
	if err != nil {
		return 0, err
	}
	return s.enregistrerDocument("Fiche "+libellesTypeOffre[typeOffre]+" : "+titre, "fiche_"+typeOffre,
		nil, &typeOffre, &id, nil, auteurID, contenu)
}

// construireAttestation produit le PDF de l'attestation d'une inscription sans l'enregistrer.
// Il renvoie aussi l'inscription, avec laquelle la route de téléchargement vérifie
// le propriétaire, et le titre de l'offre.
func (s *Serveur) construireAttestation(inscriptionID int) (inscription Inscription, titreOffre string, contenu []byte, err error) {
	err = s.db.QueryRow(`
		SELECT id, utilisateur_id, type_offre, offre_id, date_inscription, statut_paiement, montant_paye
		FROM inscriptions WHERE id = $1`, inscriptionID,
	).Scan(&inscription.ID, &inscription.UtilisateurID, &inscription.TypeOffre, &inscription.OffreID,
		&inscription.DateInscription, &inscription.StatutPaiement, &inscription.MontantPaye)
	if err != nil {
		return inscription, "", nil, err
	}

	var nom, prenom string
	if err = s.db.QueryRow("SELECT nom, prenom FROM utilisateurs WHERE id = $1", inscription.UtilisateurID).
		Scan(&nom, &prenom); err != nil {
		return inscription, "", nil, err
	}

	table, ok := tableParTypeOffre[inscription.TypeOffre]
	if !ok {
		return inscription, "", nil, fmt.Errorf("type d'offre invalide en base : %s", inscription.TypeOffre)
	}
	if err = s.db.QueryRow("SELECT titre FROM "+table+" WHERE id = $1", inscription.OffreID).Scan(&titreOffre); err != nil {
		return inscription, "", nil, err
	}

	contenu, err = genererPDF("Attestation d'inscription", []string{
		"Attestation d'inscription",
		"Bénéficiaire : " + prenom + " " + nom,
		"Offre : " + titreOffre,
		"Type d'offre : " + inscription.TypeOffre,
		"Date d'inscription : " + inscription.DateInscription.Format("02/01/2006"),
		"Statut du paiement : " + inscription.StatutPaiement,
		fmt.Sprintf("Montant enregistré : %.2f €", inscription.MontantPaye),
	})
	return inscription, titreOffre, contenu, err
}

// genererAttestation archive l'attestation d'une inscription dans la table documents et renvoie
// l'identifiant du document. Il n'y a qu'une attestation automatique par inscription :
// si elle existe déjà, son identifiant est renvoyé sans en créer une autre.
func (s *Serveur) genererAttestation(inscriptionID, auteurID int) (int, error) {
	var existant int
	err := s.db.QueryRow(`SELECT id FROM documents
		WHERE type_document = 'attestation_inscription' AND inscription_id = $1 LIMIT 1`, inscriptionID).Scan(&existant)
	if err == nil {
		return existant, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	inscription, titreOffre, contenu, err := s.construireAttestation(inscriptionID)
	if err != nil {
		return 0, err
	}
	return s.enregistrerDocument("Attestation d'inscription : "+titreOffre, "attestation_inscription",
		&inscription.UtilisateurID, &inscription.TypeOffre, &inscription.OffreID, &inscription.ID, auteurID, contenu)
}

// genererBonDepot archive le bon de dépôt d'un dépôt validé et renvoie l'identifiant du document.
// Le bon donne au particulier le code d'ouverture du conteneur et le code-barre de récupération.
// Il n'y en a qu'un par dépôt (s'il existe déjà, son identifiant est renvoyé), et il est refusé
// tant que le dépôt n'a pas de codes.
func (s *Serveur) genererBonDepot(depotID, auteurID int) (int, error) {
	var existant int
	err := s.db.QueryRow("SELECT id FROM documents WHERE type_document = 'bon_depot' AND depot_id = $1 LIMIT 1", depotID).
		Scan(&existant)
	if err == nil {
		return existant, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	var deposantID int
	var prenom, nom, description string
	var codeOuverture, codeBarre, site sql.NullString
	var conteneurID sql.NullInt64
	var dateValidation sql.NullTime
	err = s.db.QueryRow(`
		SELECT d.utilisateur_id, u.prenom, u.nom, d.description_objet, d.code_ouverture, d.code_barre,
		       d.conteneur_id, c.site, d.date_validation
		FROM depots d
		JOIN utilisateurs u ON u.id = d.utilisateur_id
		LEFT JOIN conteneurs c ON c.id = d.conteneur_id
		WHERE d.id = $1`, depotID,
	).Scan(&deposantID, &prenom, &nom, &description, &codeOuverture, &codeBarre, &conteneurID, &site, &dateValidation)
	if err != nil {
		return 0, err
	}
	if !codeOuverture.Valid || !codeBarre.Valid {
		return 0, fmt.Errorf("le dépôt %d n'a pas encore de codes", depotID)
	}

	lignes := []string{
		"Déposant : " + prenom + " " + nom,
		"Objet : " + description,
	}
	if conteneurID.Valid {
		lignes = append(lignes, fmt.Sprintf("Conteneur : n°%d - %s", conteneurID.Int64, site.String))
	}
	if dateValidation.Valid {
		lignes = append(lignes, "Demande validée le : "+dateValidation.Time.Format("02/01/2006"))
	}
	lignes = append(lignes,
		"Code d'ouverture du conteneur : "+codeOuverture.String,
		"Code-barre de récupération : "+codeBarre.String,
		"Saisissez le code d'ouverture sur le conteneur pour y déposer l'objet.",
		"Le code-barre permet au professionnel qui récupère l'objet de le retirer du conteneur.",
	)
	contenu, err := genererPDFAvecAjout("Bon de dépôt", lignes, func(pdf *fpdf.Fpdf, texte func(string) string) {
		dessinerCodeBarre(pdf, texte, codeBarre.String)
	})
	if err != nil {
		return 0, err
	}

	var id int
	err = s.db.QueryRow(`
		INSERT INTO documents (type_document, titre, utilisateur_id, depot_id, cree_par, contenu_pdf)
		VALUES ('bon_depot', $1, $2, $3, $4, $5)
		RETURNING id`,
		"Bon de dépôt : "+description, deposantID, depotID, auteurID, contenu,
	).Scan(&id)
	return id, err
}

// dessinerCodeBarre ajoute au PDF un code-barre Code 128 centré, avec le code en clair dessous :
// c'est lui que le professionnel scanne (caméra du téléphone ou douchette) pour retirer l'objet
// du conteneur. texte convertit une chaîne pour la police du PDF.
func dessinerCodeBarre(pdf *fpdf.Fpdf, texte func(string) string, code string) {
	const largeur, hauteur = 110.0, 28.0
	gauche, _, droite, _ := pdf.GetMargins()
	largeurPage, _ := pdf.GetPageSize()
	x := gauche + (largeurPage-gauche-droite-largeur)/2
	pdf.Ln(6)
	y := pdf.GetY()
	cle := barcode.RegisterCode128(pdf, code)
	barcode.Barcode(pdf, cle, x, y, largeur, hauteur, false)
	pdf.SetY(y + hauteur + 2)
	pdf.SetFont("Courier", "B", 14)
	pdf.CellFormat(0, 8, code, "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(0, 6, texte("Code-barre à présenter au professionnel qui récupère l'objet"), "", 1, "C", false, 0, "")
}

// archiverAutomatiquement lance une génération de document sans jamais faire échouer l'action
// qui l'a déclenchée : une erreur est seulement écrite dans les journaux, avec la description.
func archiverAutomatiquement(description string, generer func() (int, error)) {
	if _, err := generer(); err != nil {
		log.Printf("archivage automatique impossible (%s) : %v", description, err)
	}
}

// archiverFicheOffre archive la fiche d'une offre qui vient d'être publiée, sans bloquer
// la réponse en cas d'erreur (voir [archiverAutomatiquement]).
func (s *Serveur) archiverFicheOffre(typeOffre string, id, auteurID int) {
	archiverAutomatiquement(fmt.Sprintf("fiche %s %d", typeOffre, id), func() (int, error) {
		return s.genererFicheOffre(typeOffre, id, auteurID)
	})
}

// BilanRattrapage est la réponse de [Serveur.gererRattrapageDocuments] : le nombre de documents
// générés de chaque sorte et le nombre d'erreurs.
type BilanRattrapage struct {
	Fiches       int `json:"fiches"`
	Attestations int `json:"attestations"`
	BonsDepot    int `json:"bons_depot"`
	Erreurs      int `json:"erreurs"`
}

// idsManquants exécute une requête qui sélectionne deux colonnes et renvoie les lignes sous forme
// de paires de valeurs brutes (int64 pour les entiers, string pour les textes).
func (s *Serveur) idsManquants(requete string) ([][2]any, error) {
	lignes, err := s.db.Query(requete)
	if err != nil {
		return nil, err
	}
	defer lignes.Close()
	var resultat [][2]any
	for lignes.Next() {
		var a, b any
		if err := lignes.Scan(&a, &b); err != nil {
			return nil, err
		}
		resultat = append(resultat, [2]any{a, b})
	}
	return resultat, lignes.Err()
}

// gererRattrapageDocuments traite POST /api/admin/documents/rattrapage, réservé aux administrateurs.
//
// Il génère une fois les PDF manquants pour ce qui existait avant la génération automatique :
// fiches des offres publiées ou terminées, attestations de toutes les inscriptions, bons des dépôts
// qui ont des codes. Une erreur sur un document est journalisée et comptée sans arrêter les autres.
// Il renvoie un [BilanRattrapage].
func (s *Serveur) gererRattrapageDocuments(w http.ResponseWriter, r *http.Request) {
	adminID, ok := s.exigerRole(w, r, roleAdministrateur)
	if !ok {
		return
	}
	var bilan BilanRattrapage

	fiches, err := s.idsManquants(`
		SELECT o.type, o.id FROM (
			SELECT 'formation' AS type, id FROM formations WHERE statut IN ('publie', 'termine')
			UNION ALL SELECT 'atelier', id FROM ateliers WHERE statut IN ('publie', 'termine')
			UNION ALL SELECT 'evenement', id FROM evenements WHERE statut IN ('publie', 'termine')
		) o
		WHERE NOT EXISTS (SELECT 1 FROM documents d
		                  WHERE d.type_document = 'fiche_' || o.type AND d.type_offre = o.type AND d.offre_id = o.id)
		ORDER BY o.type, o.id`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	for _, f := range fiches {
		if _, err := s.genererFicheOffre(f[0].(string), int(f[1].(int64)), adminID); err != nil {
			log.Printf("rattrapage fiche %v %v : %v", f[0], f[1], err)
			bilan.Erreurs++
		} else {
			bilan.Fiches++
		}
	}

	attestations, err := s.idsManquants(`
		SELECT i.id, i.utilisateur_id FROM inscriptions i
		WHERE NOT EXISTS (SELECT 1 FROM documents d
		                  WHERE d.type_document = 'attestation_inscription' AND d.inscription_id = i.id)
		ORDER BY i.id`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	for _, a := range attestations {
		// L'auteur d'une attestation est la personne inscrite, comme pour une inscription faite aujourd'hui
		if _, err := s.genererAttestation(int(a[0].(int64)), int(a[1].(int64))); err != nil {
			log.Printf("rattrapage attestation %v : %v", a[0], err)
			bilan.Erreurs++
		} else {
			bilan.Attestations++
		}
	}

	bons, err := s.idsManquants(`
		SELECT dp.id, dp.utilisateur_id FROM depots dp
		WHERE dp.code_ouverture IS NOT NULL AND dp.code_barre IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM documents d WHERE d.type_document = 'bon_depot' AND d.depot_id = dp.id)
		ORDER BY dp.id`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	for _, b := range bons {
		if _, err := s.genererBonDepot(int(b[0].(int64)), adminID); err != nil {
			log.Printf("rattrapage bon de dépôt %v : %v", b[0], err)
			bilan.Erreurs++
		} else {
			bilan.BonsDepot++
		}
	}

	envoyerJSON(w, http.StatusOK, bilan)
}
