package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// requeteRecue garde ce que le faux serveur OneSignal a reçu : l'en-tête
// Authorization et les champs utiles du corps JSON.
type requeteRecue struct {
	Autorisation string
	Corps        struct {
		AppID    string              `json:"app_id"`
		Alias    map[string][]string `json:"include_aliases"`
		Canal    string              `json:"target_channel"`
		Titres   map[string]string   `json:"headings"`
		Contenus map[string]string   `json:"contents"`
	}
}

// fauxOneSignal démarre un faux serveur OneSignal local (httptest) qui
// enregistre chaque requête reçue et répond avec le code statut et le corps
// donné par reponse (numero est le rang de la requête, à partir de 1). Il
// redirige urlOneSignal vers ce serveur et définit des clés de test.
//
// Elle renvoie la liste des requêtes reçues et une fonction à appeler en fin de
// test pour rétablir l'adresse d'origine et arrêter le serveur. Un verrou
// protège la liste, car le serveur répond dans une autre goroutine.
func fauxOneSignal(t *testing.T, statut int, reponse func(numero int) string) (*[]requeteRecue, func()) {
	t.Helper()
	var verrou sync.Mutex
	recues := make([]requeteRecue, 0)
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var recue requeteRecue
		recue.Autorisation = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&recue.Corps); err != nil {
			t.Errorf("corps illisible : %v", err)
		}
		verrou.Lock()
		recues = append(recues, recue)
		numero := len(recues)
		verrou.Unlock()
		w.WriteHeader(statut)
		fmt.Fprint(w, reponse(numero))
	}))
	ancienne := urlOneSignal
	urlOneSignal = serveur.URL
	t.Setenv("ONESIGNAL_APP_ID", "app-test")
	t.Setenv("ONESIGNAL_REST_API_KEY", "cle-test")
	return &recues, func() {
		urlOneSignal = ancienne
		serveur.Close()
	}
}

// contenuTest est une notification bilingue utilisée par les tests d'envoi.
var contenuTest = ContenuNotification{TitreFR: "Bonjour", MessageFR: "Message", TitreEN: "Hello", MessageEN: "Message EN"}

// TestEnvoiContenuEtDestinataires vérifie qu'un envoi produit une seule requête
// avec la clé d'API, l'application, le canal push, les destinataires désignés
// par leur identifiant externe et les textes français et anglais, et renvoie
// l'identifiant de notification de OneSignal.
func TestEnvoiContenuEtDestinataires(t *testing.T) {
	recues, fermer := fauxOneSignal(t, http.StatusOK, func(int) string { return `{"id":"notif-1"}` })
	defer fermer()

	identifiant, err := envoyerOneSignal([]int{4, 12}, contenuTest)
	if err != nil {
		t.Fatalf("envoi : %v", err)
	}
	if identifiant != "notif-1" {
		t.Errorf("identifiant %q, notif-1 attendu", identifiant)
	}
	if len(*recues) != 1 {
		t.Fatalf("%d requêtes envoyées, 1 attendue", len(*recues))
	}
	r := (*recues)[0]
	if r.Autorisation != "Key cle-test" || r.Corps.AppID != "app-test" || r.Corps.Canal != "push" {
		t.Errorf("en-tête ou paramètres incorrects : %+v", r)
	}
	if got := strings.Join(r.Corps.Alias["external_id"], ","); got != "4,12" {
		t.Errorf("destinataires %q, 4,12 attendu", got)
	}
	if r.Corps.Titres["fr"] != "Bonjour" || r.Corps.Titres["en"] != "Hello" ||
		r.Corps.Contenus["fr"] != "Message" || r.Corps.Contenus["en"] != "Message EN" {
		t.Errorf("titres ou contenus fr / en incorrects : %+v %+v", r.Corps.Titres, r.Corps.Contenus)
	}
}

// TestEnvoiDecoupeParPaquets vérifie qu'une liste plus longue que
// destinatairesParEnvoi est découpée en plusieurs requêtes (3 ici) sans perdre
// de destinataire, et que les identifiants renvoyés sont réunis par des virgules.
func TestEnvoiDecoupeParPaquets(t *testing.T) {
	recues, fermer := fauxOneSignal(t, http.StatusOK, func(n int) string { return fmt.Sprintf(`{"id":"notif-%d"}`, n) })
	defer fermer()

	destinataires := make([]int, 2*destinatairesParEnvoi+5)
	for i := range destinataires {
		destinataires[i] = i + 1
	}
	identifiant, err := envoyerOneSignal(destinataires, contenuTest)
	if err != nil {
		t.Fatalf("envoi : %v", err)
	}
	if len(*recues) != 3 {
		t.Fatalf("%d requêtes, 3 attendues", len(*recues))
	}
	total := 0
	for _, r := range *recues {
		total += len(r.Corps.Alias["external_id"])
	}
	if total != len(destinataires) || identifiant != "notif-1,notif-2,notif-3" {
		t.Errorf("%d destinataires envoyés sur %d, identifiants %q", total, len(destinataires), identifiant)
	}
}

// TestEnvoiErreurs vérifie que l'envoi renvoie une erreur explicite quand
// OneSignal répond par un code HTTP d'erreur, signale qu'aucun destinataire
// n'est abonné, ou renvoie une réponse qui n'est pas du JSON.
func TestEnvoiErreurs(t *testing.T) {
	cas := map[string]struct {
		statut  int
		reponse string
		attendu string
	}{
		"refus HTTP":        {http.StatusBadRequest, `{"errors":["bad request"]}`, "HTTP 400"},
		"aucun abonné":      {http.StatusOK, `{"id":"","errors":["All included players are not subscribed"]}`, "aucun destinataire abonné"},
		"réponse illisible": {http.StatusOK, `pas du json`, "illisible"},
	}
	for nom, c := range cas {
		t.Run(nom, func(t *testing.T) {
			_, fermer := fauxOneSignal(t, c.statut, func(int) string { return c.reponse })
			defer fermer()
			_, err := envoyerOneSignal([]int{1}, contenuTest)
			if err == nil || !strings.Contains(err.Error(), c.attendu) {
				t.Errorf("erreur %v, %q attendu", err, c.attendu)
			}
		})
	}
}

// TestEnvoiSansConfiguration vérifie que l'envoi est refusé, sans appel réseau,
// quand les variables ONESIGNAL_APP_ID et ONESIGNAL_REST_API_KEY sont vides.
func TestEnvoiSansConfiguration(t *testing.T) {
	t.Setenv("ONESIGNAL_APP_ID", "")
	t.Setenv("ONESIGNAL_REST_API_KEY", "")
	if _, err := envoyerOneSignal([]int{1}, contenuTest); err == nil || !strings.Contains(err.Error(), "configuration") {
		t.Errorf("erreur %v, configuration manquante attendue", err)
	}
}

// TestValidationDemande vérifie les règles de validation d'une notification
// envoyée par l'administrateur (cible connue, titre et message obligatoires,
// destinataire pour la cible utilisateur, classe prédite connue, longueur
// maximale du titre) et que les textes anglais vides reprennent le français,
// espaces retirés.
func TestValidationDemande(t *testing.T) {
	classes := []string{"formation", "depot"}
	id := 5
	cas := []struct {
		nom     string
		demande DemandeNotification
		valide  bool
	}{
		{"tous", DemandeNotification{Cible: "tous", TitreFR: "T", MessageFR: "M"}, true},
		{"cible inconnue", DemandeNotification{Cible: "salaries", TitreFR: "T", MessageFR: "M"}, false},
		{"sans titre", DemandeNotification{Cible: "tous", MessageFR: "M"}, false},
		{"utilisateur sans id", DemandeNotification{Cible: "utilisateur", TitreFR: "T", MessageFR: "M"}, false},
		{"utilisateur", DemandeNotification{Cible: "utilisateur", DestinataireID: &id, TitreFR: "T", MessageFR: "M"}, true},
		{"prédiction inconnue", DemandeNotification{Cible: "prediction", ClassePredite: "cours", TitreFR: "T", MessageFR: "M"}, false},
		{"prédiction", DemandeNotification{Cible: "prediction", ClassePredite: "depot", TitreFR: "T", MessageFR: "M"}, true},
		{"titre trop long", DemandeNotification{Cible: "tous", TitreFR: strings.Repeat("é", longueurMaxTitre+1), MessageFR: "M"}, false},
	}
	for _, c := range cas {
		d := c.demande
		if valide := d.valider(classes) == ""; valide != c.valide {
			t.Errorf("%s : valide=%v, %v attendu", c.nom, valide, c.valide)
		}
	}

	d := DemandeNotification{Cible: "tous", TitreFR: " Titre ", MessageFR: "Message"}
	d.valider(classes)
	if d.TitreEN != "Titre" || d.MessageEN != "Message" {
		t.Errorf("l'anglais vide doit reprendre le français : %+v", d)
	}
}

// dossierLocalesTest est le dossier des fichiers de langue vu depuis ce paquet (api/internal/api).
var dossierLocalesTest = filepath.Join("..", "..", "..", "front", "assets", "locales")

// TestNotificationAutomatiqueBilingue vérifie qu'une notification automatique
// ([envoyerNotification]) est envoyée au bon destinataire, en français et avec
// sa traduction anglaise prise dans en.json.
func TestNotificationAutomatiqueBilingue(t *testing.T) {
	t.Setenv("DOSSIER_TRADUCTIONS", dossierLocalesTest)
	recues, fermer := fauxOneSignal(t, http.StatusOK, func(int) string { return `{"id":"notif-auto"}` })
	defer fermer()

	if err := envoyerNotification(7, "Dépôt validé", "Ta demande de dépôt a été validée."); err != nil {
		t.Fatalf("envoi : %v", err)
	}
	r := (*recues)[0]
	if r.Corps.Titres["fr"] != "Dépôt validé" || r.Corps.Contenus["fr"] != "Ta demande de dépôt a été validée." {
		t.Errorf("texte français incorrect : %+v %+v", r.Corps.Titres, r.Corps.Contenus)
	}
	if r.Corps.Titres["en"] != "Deposit approved" || r.Corps.Contenus["en"] != "Your deposit request has been approved." {
		t.Errorf("texte anglais incorrect : %+v %+v", r.Corps.Titres, r.Corps.Contenus)
	}
	if got := strings.Join(r.Corps.Alias["external_id"], ","); got != "7" {
		t.Errorf("destinataire %q, 7 attendu", got)
	}
}

// TestTraduireNotification vérifie la traduction anglaise des notifications push, avec les
// parties variables (titres entre « », motif d'un refus) remises à leur place.
func TestTraduireNotification(t *testing.T) {
	t.Setenv("DOSSIER_TRADUCTIONS", dossierLocalesTest)
	cas := map[string]string{
		"Annonce refusée": "Listing rejected",
		"Ton annonce « Chaise 2 places » a été refusée. Motif : photo floue":                                                         `Your listing "Chaise 2 places" was rejected. Reason: photo floue`,
		"Ton don « Lampe » a été réservé par « Camille A. ». Retrouve ses coordonnées dans Mes annonces pour convenir de la remise.": `Your donation "Lampe" was reserved by "Camille A.". Find their contact details in My listings to arrange the handover.`,
		"« Chaise » vient d'être déposé à « Paris 11e » (matériau : « bois »).":                                                      `"Chaise" has just been deposited at "Paris 11e" (material: "bois").`,
		"« Chaise » vient d'être déposé.":                                                                                            `"Chaise" has just been deposited.`,
		"Texte sans traduction":                                                                                                      "Texte sans traduction",
	}
	for francais, attendu := range cas {
		if obtenu := traduireNotification(francais, "en"); obtenu != attendu {
			t.Errorf("traduireNotification(%q) = %q ; attendu %q", francais, obtenu, attendu)
		}
	}
	// Langue sans fichier : le texte reste en français.
	if obtenu := traduireNotification("Annonce refusée", "zz"); obtenu != "Annonce refusée" {
		t.Errorf("langue inconnue : %q", obtenu)
	}
}
