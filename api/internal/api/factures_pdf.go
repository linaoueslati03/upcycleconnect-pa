package api

// Mise en page PDF des factures (A4, bibliothèque fpdf). Les données viennent de factures.go.
// De haut en bas : l'émetteur et le titre, le client, le tableau de la ligne facturée, les
// totaux, le paiement, puis les mentions obligatoires et l'identité légale en pied de page.

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Couleurs de la facture (rouge, vert, bleu), reprises de la charte du site.
var (
	couleurVert  = [3]int{46, 125, 50}
	couleurGris  = [3]int{110, 110, 110}
	couleurFond  = [3]int{238, 245, 238}
	couleurTexte = [3]int{33, 33, 33}
)

// genererPDFFacture produit le PDF d'une facture et renvoie son contenu.
func genererPDFFacture(f Facture) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	// texte convertit l'UTF-8 dans l'encodage des polices standard (accents, €).
	texte := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetTitle(f.Titre+" "+f.Numero, true)
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 30)

	// Pied de page de chaque page : identité légale de l'émetteur et numéro de page.
	e := f.Emetteur
	pdf.SetFooterFunc(func() {
		pdf.SetY(-24)
		pdf.SetDrawColor(couleurGris[0], couleurGris[1], couleurGris[2])
		pdf.Line(15, pdf.GetY(), 195, pdf.GetY())
		pdf.Ln(2)
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(couleurGris[0], couleurGris[1], couleurGris[2])
		pdf.MultiCell(0, 4, texte(fmt.Sprintf("%s, %s au capital de %s, %s. SIREN %s. N° de TVA intracommunautaire : %s.",
			e.Denomination, e.FormeJuridique, formaterEuros(e.Capital), e.Adresse, formaterSiren(e.Siren), e.TVA)), "", "C", false)
		pdf.CellFormat(0, 4, texte(fmt.Sprintf("%s · page %d/{nb}", f.Numero, pdf.PageNo())), "", 0, "C", false, 0, "")
	})
	pdf.AliasNbPages("{nb}")
	pdf.AddPage()

	// --- En-tête : émetteur à gauche, titre et numéro à droite
	pdf.SetTextColor(couleurVert[0], couleurVert[1], couleurVert[2])
	pdf.SetFont("Arial", "B", 18)
	pdf.Cell(95, 9, texte(e.Denomination))
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(85, 9, texte(strings.ToUpper(f.Titre)), "", 1, "R", false, 0, "")

	pdf.SetTextColor(couleurTexte[0], couleurTexte[1], couleurTexte[2])
	pdf.SetFont("Arial", "", 10)
	yHaut := pdf.GetY()
	pdf.MultiCell(95, 5, texte(fmt.Sprintf("%s au capital de %s\n%s\nSIREN %s\nTVA : %s",
		e.FormeJuridique, formaterEuros(e.Capital), e.Adresse, formaterSiren(e.Siren), e.TVA)), "", "L", false)
	yBasGauche := pdf.GetY()

	pdf.SetXY(110, yHaut)
	pdf.MultiCell(85, 5, texte(fmt.Sprintf("N° %s\nDate d'émission : %s\nDate de la vente : %s",
		f.Numero, f.DateEmission.Format("02/01/2006"), f.DateOperation.Format("02/01/2006"))), "", "R", false)
	pdf.SetY(max(yBasGauche, pdf.GetY()) + 6)

	// --- Facture établie pour le compte du vendeur (vente d'un objet entre membres)
	if f.PourLeCompteDe != "" {
		pdf.SetFont("Arial", "I", 10)
		pdf.MultiCell(0, 5, texte("Facture établie par "+e.Denomination+" au nom et pour le compte du vendeur : "+f.PourLeCompteDe+"."), "", "L", false)
		pdf.Ln(3)
	}

	// --- Client, dans un cadre à droite
	lignesClient := []string{f.Client.Nom}
	if f.Client.Professionnel && f.Client.Siren != "" {
		lignesClient = append(lignesClient, "SIREN "+formaterSiren(f.Client.Siren))
	}
	if f.Client.Adresse != "" {
		lignesClient = append(lignesClient, f.Client.Adresse)
	}
	lignesClient = append(lignesClient, f.Client.Email)

	pdf.SetX(110)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetFillColor(couleurFond[0], couleurFond[1], couleurFond[2])
	pdf.CellFormat(85, 7, texte("Facturé à"), "", 1, "L", true, 0, "")
	pdf.SetFont("Arial", "", 10)
	for _, ligne := range lignesClient {
		pdf.SetX(110)
		pdf.CellFormat(85, 5, texte(ligne), "", 1, "L", false, 0, "")
	}
	pdf.Ln(8)

	// --- Tableau : une ligne facturée
	colonnes := []struct {
		titre   string
		largeur float64
		align   string
	}{
		{"Désignation", 84, "L"}, {"Qté", 12, "C"}, {"Prix unitaire HT", 30, "R"}, {"TVA", 20, "C"}, {"Total HT", 34, "R"},
	}
	pdf.SetFont("Arial", "B", 9)
	pdf.SetFillColor(couleurVert[0], couleurVert[1], couleurVert[2])
	pdf.SetTextColor(255, 255, 255)
	for _, c := range colonnes {
		pdf.CellFormat(c.largeur, 8, texte(c.titre), "", 0, c.align, true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetTextColor(couleurTexte[0], couleurTexte[1], couleurTexte[2])
	pdf.SetFont("Arial", "", 9)
	taux := "—"
	if f.SoumiseTVA {
		taux = formaterNombre(e.TauxTVA) + " %"
	}
	// La désignation peut tenir sur plusieurs lignes : on l'écrit d'abord, et la hauteur qu'elle
	// a prise fixe celle des autres cases de la ligne.
	y := pdf.GetY()
	pdf.MultiCell(colonnes[0].largeur, 5, texte(f.Designation), "B", "L", false)
	hauteur := pdf.GetY() - y
	pdf.SetXY(15+colonnes[0].largeur, y)
	valeurs := []string{"1", formaterEuros(f.MontantHT()), taux, formaterEuros(f.MontantHT())}
	for i, v := range valeurs {
		pdf.CellFormat(colonnes[i+1].largeur, hauteur, texte(v), "B", 0, colonnes[i+1].align, false, 0, "")
	}
	pdf.Ln(hauteur + 4)

	// --- Totaux, alignés à droite
	totaux := [][2]string{{"Total HT", formaterEuros(f.MontantHT())}}
	if f.SoumiseTVA {
		totaux = append(totaux, [2]string{"TVA " + formaterNombre(e.TauxTVA) + " %", formaterEuros(f.MontantTVA())})
	}
	for _, t := range totaux {
		pdf.SetX(125)
		pdf.CellFormat(36, 6, texte(t[0]), "", 0, "L", false, 0, "")
		pdf.CellFormat(34, 6, texte(t[1]), "", 1, "R", false, 0, "")
	}
	pdf.SetX(125)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetFillColor(couleurFond[0], couleurFond[1], couleurFond[2])
	pdf.CellFormat(36, 8, texte("Total TTC"), "", 0, "L", true, 0, "")
	pdf.CellFormat(34, 8, texte(formaterEuros(f.MontantTTC)), "", 1, "R", true, 0, "")
	pdf.Ln(2)
	if !f.SoumiseTVA && f.MentionTVA != "" {
		pdf.SetFont("Arial", "I", 9)
		pdf.MultiCell(0, 5, texte(f.MentionTVA+"."), "", "R", false)
	}
	pdf.Ln(6)

	// --- Paiement
	pdf.SetFont("Arial", "B", 10)
	pdf.Cell(0, 6, texte("Paiement"))
	pdf.Ln(6)
	pdf.SetFont("Arial", "", 9)
	mode := f.ModePaiement
	if mode == "" {
		mode = "par carte bancaire (Stripe)"
	}
	paiement := "Facture acquittée le " + f.DateOperation.Format("02/01/2006") + " " + mode
	if f.ReferencePaiement != "" {
		paiement += ", référence " + f.ReferencePaiement
	}
	pdf.MultiCell(0, 5, texte(paiement+"."), "", "L", false)
	for _, m := range f.Mentions {
		pdf.MultiCell(0, 5, texte(m), "", "L", false)
	}
	pdf.Ln(4)

	// --- Mentions obligatoires (F31808, F23208, F23211)
	mentions := []string{
		"Nature de l'opération : " + f.Nature + ".",
		"Date de règlement : " + f.DateOperation.Format("02/01/2006") + " (paiement à la commande).",
		"Escompte pour paiement anticipé : néant.",
		"Pénalités de retard : taux directeur de la Banque centrale européenne majoré de 10 points, " +
			"exigibles sans rappel à compter du lendemain de la date de règlement.",
	}
	// L'indemnité forfaitaire ne peut être réclamée qu'à un client professionnel (F31808).
	if f.Client.Professionnel {
		mentions = append(mentions, "Indemnité forfaitaire pour frais de recouvrement en cas de retard de paiement : 40 €.")
	}
	pdf.SetFont("Arial", "B", 10)
	pdf.Cell(0, 6, texte("Conditions"))
	pdf.Ln(6)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(couleurGris[0], couleurGris[1], couleurGris[2])
	for _, m := range mentions {
		pdf.MultiCell(0, 4.5, texte(m), "", "L", false)
	}

	var contenu bytes.Buffer
	if err := pdf.Output(&contenu); err != nil {
		return nil, err
	}
	return contenu.Bytes(), nil
}

// formaterSiren écrit un SIREN par groupes de trois chiffres : 123456789 → « 123 456 789 ».
func formaterSiren(siren string) string {
	if len(siren) != 9 {
		return siren
	}
	return siren[:3] + " " + siren[3:6] + " " + siren[6:]
}
