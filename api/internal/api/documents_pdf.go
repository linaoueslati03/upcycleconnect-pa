package api

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"encoding/json"

	"github.com/go-pdf/fpdf"
)

// ---------- Génération et archivage communs ----------

// DocumentArchive décrit un PDF archivé dans la table documents, sans son contenu. Les
// champs facultatifs (bénéficiaire, offre, inscription) sont omis du JSON quand ils sont nuls.
type DocumentArchive struct {
	ID             int       `json:"id"`
	TypeDocument   string    `json:"type_document"`
	Titre          string    `json:"titre"`
	UtilisateurID  *int      `json:"utilisateur_id,omitempty"`
	TypeOffre      *string   `json:"type_offre,omitempty"`
	OffreID        *int      `json:"offre_id,omitempty"`
	InscriptionID  *int      `json:"inscription_id,omitempty"`
	DateCreation   time.Time `json:"date_creation"`
}

// genererPDF produit un PDF A4 d'une page avec un titre centré, une ligne de texte par
// élément de lignes et une mention de bas de page. Elle renvoie le contenu du fichier.
func genererPDF(titre string, lignes []string) ([]byte, error) {
	return genererPDFAvecAjout(titre, lignes, nil)
}

// genererPDFAvecAjout fait la même mise en page que [genererPDF], avec un bloc dessiné par
// ajout après les lignes (par exemple un code-barre). ajout reçoit le document et la
// fonction texte, qui convertit une chaîne UTF-8 dans l'encodage des polices standard de
// fpdf : sans elle, les lettres accentuées s'afficheraient mal.
func genererPDFAvecAjout(titre string, lignes []string, ajout func(pdf *fpdf.Fpdf, texte func(string) string)) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	texte := pdf.UnicodeTranslatorFromDescriptor("")

	pdf.SetTitle(titre, true)
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 18)
	pdf.MultiCell(0, 10, texte(titre), "", "C", false)
	pdf.Ln(8)

	pdf.SetFont("Arial", "", 12)

	for _, ligne := range lignes {
		pdf.MultiCell(0, 8, texte(ligne), "", "L", false)
		pdf.Ln(2)
	}

	if ajout != nil {
		ajout(pdf, texte)
	}

	pdf.Ln(10)
	pdf.SetFont("Arial", "I", 9)
	pdf.CellFormat(
		0, 8,
		texte("Document généré automatiquement par UpcycleConnect"),
		"", 1, "C", false, 0, "",
	)

	var contenu bytes.Buffer
	if err := pdf.Output(&contenu); err != nil {
		return nil, err
	}

	return contenu.Bytes(), nil
}

// enregistrerDocument archive un PDF dans la table documents et renvoie son identifiant.
// utilisateurID est le bénéficiaire (nil pour une fiche d'offre, commune à tous) ; typeOffre,
// offreID et inscriptionID rattachent le document à une offre ou une inscription ; creePar
// est la personne qui l'a généré.
func (s *Serveur) enregistrerDocument(
	titre string,
	typeDocument string,
	utilisateurID *int,
	typeOffre *string,
	offreID *int,
	inscriptionID *int,
	creePar int,
	contenu []byte,
) (int, error) {
	var id int

	err := s.db.QueryRow(`
		INSERT INTO documents (
			type_document, titre, utilisateur_id,
			type_offre, offre_id, inscription_id,
			cree_par, contenu_pdf
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`,
		typeDocument,
		titre,
		utilisateurID,
		typeOffre,
		offreID,
		inscriptionID,
		creePar,
		contenu,
	).Scan(&id)

	return id, err
}

// envoyerPDF envoie un PDF en téléchargement sous le nom nomFichier.
//
// Les guillemets et retours à la ligne sont retirés du nom avant de l'écrire dans l'en-tête
// Content-Disposition, pour qu'il ne puisse pas casser l'en-tête ni en ajouter un autre.
func envoyerPDF(w http.ResponseWriter, contenu []byte, nomFichier string) {
	nomFichier = strings.ReplaceAll(nomFichier, `"`, "")
	nomFichier = strings.ReplaceAll(nomFichier, "\r", "")
	nomFichier = strings.ReplaceAll(nomFichier, "\n", "")

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set(
		"Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"`, nomFichier),
	)
	w.Header().Set("Content-Length", fmt.Sprint(len(contenu)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(contenu)
}

// ---------- Fiche d’atelier, d’événement ou de formation ----------

// gererCreationFicheOffrePDF traite POST /api/documents/offres/{type}/{id}, ouverte à tout
// utilisateur connecté (401 sinon) : génère et archive la fiche PDF d'un atelier, d'un
// événement ou d'une formation.
//
// Une offre non publiée n'est accessible qu'aux salariés et administrateurs (404 pour les
// autres). Renvoie 201 avec l'identifiant du document et le chemin de téléchargement ; 400 si
// le type d'offre est inconnu. Chaque appel archive un nouveau document.
func (s *Serveur) gererCreationFicheOffrePDF(
	w http.ResponseWriter,
	r *http.Request,
) {
	typeOffre := r.PathValue("type")

	if _, ok := tableParTypeOffre[typeOffre]; !ok {
		envoyerErreur(w, http.StatusBadRequest, "type d'offre invalide")
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	titre, statut, contenu, err := s.construireFicheOffre(typeOffre, id)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "offre introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur de génération du PDF")
		return
	}

	// Une offre non publiée est réservée au personnel.
	if statut != "publie" &&
		role != roleSalarie &&
		role != roleAdministrateur {
		envoyerErreur(w, http.StatusNotFound, "offre introuvable")
		return
	}

	documentID, err := s.enregistrerDocument(
		"Fiche "+libellesTypeOffre[typeOffre]+" : "+titre,
		"fiche_"+typeOffre,
		nil,
		&typeOffre,
		&id,
		nil,
		utilisateurID,
		contenu,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur d'archivage du PDF")
		return
	}

	// La réponse indique l'identifiant du PDF archivé.
	envoyerJSON(w, http.StatusCreated, map[string]any{
		"id":       documentID,
		"titre":    titre,
		"pdf":      "/api/documents/" + fmt.Sprint(documentID) + "/pdf",
		"message":  "PDF généré et archivé",
	})
}

// ---------- Attestation d’inscription ----------

// gererCreationAttestationPDF traite POST /api/inscriptions/{id}/attestation : génère et
// archive l'attestation PDF d'une inscription.
//
// Un particulier ne peut générer que l'attestation de ses propres inscriptions ; les salariés
// et administrateurs peuvent générer celle de n'importe quelle inscription ; les autres rôles
// reçoivent 403. Renvoie 201 avec l'identifiant du document, 404 si l'inscription n'existe pas.
func (s *Serveur) gererCreationAttestationPDF(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	inscription, titreOffre, contenu, err := s.construireAttestation(id)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "inscription introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur de génération du PDF")
		return
	}

	// Un particulier ne peut générer que sa propre attestation.
	if role == roleParticulier && inscription.UtilisateurID != utilisateurID {
		envoyerErreur(w, http.StatusForbidden, "accès refusé")
		return
	}
	if role != roleParticulier &&
		role != roleSalarie &&
		role != roleAdministrateur {
		envoyerErreur(w, http.StatusForbidden, "accès refusé")
		return
	}

	documentID, err := s.enregistrerDocument(
		"Attestation d'inscription : "+titreOffre,
		"attestation_inscription",
		&inscription.UtilisateurID,
		&inscription.TypeOffre,
		&inscription.OffreID,
		&inscription.ID,
		utilisateurID,
		contenu,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur d'archivage du PDF")
		return
	}

	envoyerJSON(w, http.StatusCreated, map[string]any{
		"id":      documentID,
		"titre":   "Attestation d'inscription : " + titreOffre,
		"pdf":     "/api/documents/" + fmt.Sprint(documentID) + "/pdf",
		"message": "Attestation générée et archivée",
	})
}

// ---------- Contrat ou document administratif ----------

// DocumentAdministratifEntree est le corps JSON attendu pour créer un contrat ou un document
// administratif. Chaque ligne de Contenu devient une ligne du PDF.
type DocumentAdministratifEntree struct {
	UtilisateurID int    `json:"utilisateur_id"`
	TypeDocument  string `json:"type_document"`
	Titre         string `json:"titre"`
	Contenu       string `json:"contenu"`
}

// gererCreationDocumentAdministratif traite POST /api/admin/documents, réservée aux
// administrateurs et salariés : génère un contrat ou un document administratif pour un
// utilisateur et l'archive à son nom.
//
// Renvoie 201 avec l'identifiant du document, 400 si un champ manque ou si le type n'est ni
// « contrat » ni « document_administratif », 404 si le bénéficiaire n'existe pas.
func (s *Serveur) gererCreationDocumentAdministratif(
	w http.ResponseWriter,
	r *http.Request,
) {
	createurID, ok := s.exigerRole(
		w, r, roleAdministrateur, roleSalarie,
	)
	if !ok {
		return
	}

	var entree DocumentAdministratifEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps JSON invalide")
		return
	}

	if strings.TrimSpace(entree.Titre) == "" ||
		strings.TrimSpace(entree.Contenu) == "" ||
		entree.UtilisateurID <= 0 {
		envoyerErreur(w, http.StatusBadRequest, "bénéficiaire, titre et contenu obligatoires")
		return
	}

	if entree.TypeDocument != "contrat" &&
		entree.TypeDocument != "document_administratif" {
		envoyerErreur(w, http.StatusBadRequest, "type de document invalide")
		return
	}

	var existe bool
	err := s.db.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM utilisateurs WHERE id = $1)",
		entree.UtilisateurID,
	).Scan(&existe)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if !existe {
		envoyerErreur(w, http.StatusNotFound, "bénéficiaire introuvable")
		return
	}

	contenu, err := genererPDF(
		entree.Titre,
		strings.Split(entree.Contenu, "\n"),
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur de génération du PDF")
		return
	}

	documentID, err := s.enregistrerDocument(
		entree.Titre,
		entree.TypeDocument,
		&entree.UtilisateurID,
		nil,
		nil,
		nil,
		createurID,
		contenu,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur d'archivage du PDF")
		return
	}

	envoyerJSON(w, http.StatusCreated, map[string]any{
		"id":      documentID,
		"titre":   entree.Titre,
		"pdf":     "/api/documents/" + fmt.Sprint(documentID) + "/pdf",
		"message": "Document généré et archivé",
	})
}

// ---------- Documents personnels ----------

// gererMesDocuments traite GET /api/moi/documents, réservée aux utilisateurs connectés : les
// documents archivés au nom de l'utilisateur (attestations, contrats…), du plus récent au plus
// ancien, sans leur contenu.
func (s *Serveur) gererMesDocuments(
	w http.ResponseWriter,
	r *http.Request,
) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	lignes, err := s.db.Query(`
		SELECT id, type_document, titre, utilisateur_id,
		       type_offre, offre_id, inscription_id, date_creation
		FROM documents
		WHERE utilisateur_id = $1
		ORDER BY date_creation DESC
	`, utilisateurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	documents := make([]DocumentArchive, 0)

	for lignes.Next() {
		var d DocumentArchive
		var utilisateurIDSQL, offreIDSQL, inscriptionIDSQL sql.NullInt64
		var typeOffreSQL sql.NullString

		if err := lignes.Scan(
			&d.ID,
			&d.TypeDocument,
			&d.Titre,
			&utilisateurIDSQL,
			&typeOffreSQL,
			&offreIDSQL,
			&inscriptionIDSQL,
			&d.DateCreation,
		); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}

		if utilisateurIDSQL.Valid {
			v := int(utilisateurIDSQL.Int64)
			d.UtilisateurID = &v
		}
		if typeOffreSQL.Valid {
			v := typeOffreSQL.String
			d.TypeOffre = &v
		}
		if offreIDSQL.Valid {
			v := int(offreIDSQL.Int64)
			d.OffreID = &v
		}
		if inscriptionIDSQL.Valid {
			v := int(inscriptionIDSQL.Int64)
			d.InscriptionID = &v
		}

		documents = append(documents, d)
	}

	if err := lignes.Err(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, documents)
}

// ---------- Téléchargement d'un PDF avec contrôle des droits ----------

// gererTelechargementDocument traite GET /api/documents/{id}/pdf, réservée aux utilisateurs
// connectés, et renvoie le fichier PDF lui-même.
//
// Ont accès : un administrateur ; le bénéficiaire du document ; le salarié qui l'a généré ;
// et tout utilisateur connecté pour la fiche d'une offre publiée. Pour les autres, la réponse
// est 404, comme pour un document inexistant, afin de ne pas révéler son existence.
func (s *Serveur) gererTelechargementDocument(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	utilisateurID, role := s.roleConnecte(r)
	if utilisateurID == 0 {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var d DocumentArchive
	var contenu []byte
	var creePar sql.NullInt64

	err = s.db.QueryRow(`
		SELECT id, type_document, titre, utilisateur_id,
		       type_offre, offre_id, inscription_id, cree_par,
		       date_creation, contenu_pdf
		FROM documents
		WHERE id = $1
	`, id).Scan(
		&d.ID,
		&d.TypeDocument,
		&d.Titre,
		&d.UtilisateurID,
		&d.TypeOffre,
		&d.OffreID,
		&d.InscriptionID,
		&creePar,
		&d.DateCreation,
		&contenu,
	)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "document introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	autorise := role == roleAdministrateur

	if d.UtilisateurID != nil && *d.UtilisateurID == utilisateurID {
		autorise = true
	}
	if role == roleSalarie && creePar.Valid &&
		int(creePar.Int64) == utilisateurID {
		autorise = true
	}

	// Une fiche d'offre publiée peut être consultée par tout utilisateur connecté.
	if !autorise &&
		(d.TypeDocument == "fiche_atelier" ||
			d.TypeDocument == "fiche_evenement" ||
			d.TypeDocument == "fiche_formation") &&
		d.TypeOffre != nil &&
		d.OffreID != nil {
		tables := map[string]string{
			"atelier":   "ateliers",
			"evenement": "evenements",
			"formation": "formations",
		}

		if table, ok := tables[*d.TypeOffre]; ok {
			var statut string
			err := s.db.QueryRow(
				"SELECT statut FROM "+table+" WHERE id = $1",
				*d.OffreID,
			).Scan(&statut)

			if err == nil && statut == "publie" {
				autorise = true
			}
		}
	}

	if !autorise {
		// Ne pas révéler l'existence d'un document privé.
		envoyerErreur(w, http.StatusNotFound, "document introuvable")
		return
	}

	nomFichier := fmt.Sprintf("document_%d.pdf", d.ID)
	envoyerPDF(w, contenu, nomFichier)
}