package api

import (
	"bytes"
	"testing"
	"time"
)

// TestDecomposerTTC vérifie le calcul HT / TVA à partir du prix payé : HT + TVA doit toujours
// redonner exactement le TTC.
func TestDecomposerTTC(t *testing.T) {
	cas := []struct {
		ttc, taux, ht, tva float64
	}{
		{190, 20, 158.33, 31.67},
		{20, 20, 16.67, 3.33},
		{15.20, 20, 12.67, 2.53},
		{100, 20, 83.33, 16.67},
		{0.01, 20, 0.01, 0},
		{50, 0, 50, 0},
	}
	for _, c := range cas {
		ht, tva := decomposerTTC(c.ttc, c.taux)
		if ht != c.ht || tva != c.tva {
			t.Errorf("decomposerTTC(%v, %v) = %v, %v ; attendu %v, %v", c.ttc, c.taux, ht, tva, c.ht, c.tva)
		}
		if somme := ht + tva; somme < c.ttc-0.001 || somme > c.ttc+0.001 {
			t.Errorf("HT + TVA = %v, différent du TTC %v", somme, c.ttc)
		}
	}
}

// TestFormaterNumeroFacture vérifie le format des numéros : préfixe, année, rang sur 6 chiffres.
func TestFormaterNumeroFacture(t *testing.T) {
	if n := formaterNumeroFacture(2026, 1); n != "FAC-2026-000001" {
		t.Errorf("numéro = %q", n)
	}
	if n := formaterNumeroFacture(2027, 1234); n != "FAC-2027-001234" {
		t.Errorf("numéro = %q", n)
	}
}

// TestFormaterEuros vérifie l'écriture française des montants.
func TestFormaterEuros(t *testing.T) {
	cas := map[float64]string{
		190:       "190,00 €",
		15.2:      "15,20 €",
		10000:     "10 000,00 €",
		1234567.5: "1 234 567,50 €",
		0:         "0,00 €",
	}
	for montant, attendu := range cas {
		if obtenu := formaterEuros(montant); obtenu != attendu {
			t.Errorf("formaterEuros(%v) = %q ; attendu %q", montant, obtenu, attendu)
		}
	}
	if n := formaterNombre(8); n != "8" {
		t.Errorf("formaterNombre(8) = %q", n)
	}
	if n := formaterNombre(7.5); n != "7,5" {
		t.Errorf("formaterNombre(7.5) = %q", n)
	}
}

// TestMontantsFacture vérifie que, sans TVA (vente entre particuliers), le HT vaut le TTC.
func TestMontantsFacture(t *testing.T) {
	f := Facture{MontantTTC: 190, Emetteur: Entreprise{TauxTVA: 20}}
	if f.MontantHT() != 190 || f.MontantTVA() != 0 {
		t.Errorf("sans TVA : HT %v, TVA %v", f.MontantHT(), f.MontantTVA())
	}
	f.SoumiseTVA = true
	if f.MontantHT() != 158.33 || f.MontantTVA() != 31.67 {
		t.Errorf("avec TVA : HT %v, TVA %v", f.MontantHT(), f.MontantTVA())
	}
}

// TestGenererPDFFacture vérifie que le PDF est produit pour chaque sorte de facture.
func TestGenererPDFFacture(t *testing.T) {
	entreprise := Entreprise{
		Denomination: "UpcycleConnect", FormeJuridique: "SAS", Capital: 10000,
		Adresse: "174, rue La Fayette, 75010 Paris", Siren: "123456789", TVA: "FR32123456789", TauxTVA: 20,
	}
	maintenant := time.Date(2026, 12, 5, 14, 0, 0, 0, time.Local)
	factures := map[string]Facture{
		"formation pour un particulier": {
			Titre: "Facture", Numero: "FAC-2026-000001", DateEmission: maintenant, DateOperation: maintenant,
			Emetteur: entreprise, Client: ClientFacture{Nom: "Paul Durand", Email: "paul@example.com"},
			Designation: "Formation « Restaurer un meuble ancien »", MontantTTC: 60, SoumiseTVA: true,
			Nature: "Prestation de services", ReferencePaiement: "pi_test",
		},
		"vente entre particuliers": {
			Titre: "Facture", Numero: "FAC-2026-000002", DateEmission: maintenant, DateOperation: maintenant,
			Emetteur: entreprise, PourLeCompteDe: "Camille André, particulier",
			Client:      ClientFacture{Nom: "Paul Durand", Email: "paul@example.com"},
			Designation: "Achat de l'objet « Lot de planches en chêne »", MontantTTC: 190,
			MentionTVA: "TVA non applicable : vente d'un bien d'occasion par un particulier",
			Nature:     "Livraison de biens", Mentions: []string{"Ce prix comprend la commission."},
		},
		"abonnement d'un professionnel": {
			Titre: "Facture", Numero: "FAC-2026-000003", DateEmission: maintenant, DateOperation: maintenant,
			Emetteur: entreprise,
			Client: ClientFacture{Nom: "Atelier Bois", Email: "pro@example.com", Siren: "552100554",
				Adresse: "3 rue des Artisans, 93100 Montreuil", Professionnel: true},
			Designation: "Abonnement « Premium »", MontantTTC: 20, SoumiseTVA: true, Nature: "Prestation de services",
		},
	}
	for nom, f := range factures {
		contenu, err := genererPDFFacture(f)
		if err != nil {
			t.Fatalf("%s : %v", nom, err)
		}
		if !bytes.HasPrefix(contenu, []byte("%PDF")) {
			t.Errorf("%s : le contenu n'est pas un PDF", nom)
		}
	}
}
