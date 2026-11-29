package api

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-pdf/fpdf"
)

// libellesStatut traduit le statut d'une prestation en libellé affiché dans le
// PDF.
var libellesStatut = map[string]string{"brouillon": "Brouillon", "publie": "Publiée"}

// gererPDFPrestation traite GET /api/prestations/{id}/pdf : elle génère avec la
// bibliothèque fpdf un récapitulatif A4 de la prestation (titre, catégorie,
// tarif, statut) et le renvoie en pièce jointe prestation_{id}.pdf.
//
// Une prestation publiée est accessible à tous ; une prestation en brouillon
// n'est visible que par un administrateur, les autres reçoivent 404 comme si
// elle n'existait pas.
func (s *Serveur) gererPDFPrestation(w http.ResponseWriter, r *http.Request) {
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}

	var prestation Prestation
	err = s.db.QueryRow(
		selectionPrestations+" WHERE p.id = $1", id,
	).Scan(&prestation.ID, &prestation.Titre, &prestation.CategorieID, &prestation.Categorie, &prestation.Tarif, &prestation.Statut)

	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "prestation introuvable")
		return
	}
	if prestation.Statut != "publie" {
		if _, role := s.roleConnecte(r); role != roleAdministrateur {
			envoyerErreur(w, http.StatusNotFound, "prestation introuvable")
			return
		}
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	pdf := fpdf.New("P", "mm", "A4", "")

	// Les polices standard de fpdf ne gèrent pas l'UTF-8 : texte convertit les
	// accents et le symbole euro dans l'encodage attendu par la police.
	texte := pdf.UnicodeTranslatorFromDescriptor("")

	pdf.SetTitle("Récapitulatif de la prestation", true)
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 18)
	pdf.CellFormat(0, 12, texte("Récapitulatif de la prestation"), "", 1, "C", false, 0, "")
	pdf.Ln(10)

	ajouterLigne(pdf, texte("Titre"), texte(prestation.Titre))
	ajouterLigne(pdf, texte("Catégorie"), texte(prestation.Categorie))
	ajouterLigne(pdf, texte("Tarif"), texte(fmt.Sprintf("%.2f €", prestation.Tarif)))
	ajouterLigne(pdf, texte("Statut"), texte(libellesStatut[prestation.Statut]))

	pdf.Ln(15)
	pdf.SetFont("Arial", "I", 10)
	pdf.CellFormat(0, 10, texte("Document généré automatiquement par UpcycleConnect"), "", 1, "C", false, 0, "")

	var contenu bytes.Buffer
	if err := pdf.Output(&contenu); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur lors de la génération du PDF")
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="prestation_%d.pdf"`, prestation.ID))
	w.Write(contenu.Bytes())
}

// ajouterLigne écrit une ligne de tableau dans le PDF : le libellé en gras dans
// une cellule de 50 mm, puis la valeur dans une cellule de 130 mm.
func ajouterLigne(pdf *fpdf.Fpdf, libelle, valeur string) {
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(50, 10, libelle, "1", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "", 12)
	pdf.CellFormat(130, 10, valeur, "1", 1, "L", false, 0, "")
}
