package api

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
)

// envoyerNotification envoie une notification push OneSignal à un seul utilisateur, en
// français et en anglais : OneSignal affiche la version qui correspond à la langue de
// l'appareil. Le texte anglais est pris dans le fichier en.json (voir [traduireNotification]).
func envoyerNotification(utilisateurID int, titre, message string) error {
	_, err := envoyerOneSignal([]int{utilisateurID}, ContenuNotification{
		TitreFR: titre, MessageFR: message,
		TitreEN: traduireNotification(titre, "en"), MessageEN: traduireNotification(message, "en"),
	})
	return err
}

// Expressions qui repèrent les parties variables d'une notification : le motif d'un refus
// (après « Motif : »), les titres entre guillemets « … » et les nombres.
var (
	expressionMotif    = regexp.MustCompile(`(?s)Motif : (.*)$`)
	expressionTitre    = regexp.MustCompile(`« ([^»]*) »`)
	expressionNombre   = regexp.MustCompile(`\d+`)
	expressionVariable = regexp.MustCompile(`\{([mtn])\}`)
)

// traduireNotification traduit un texte de notification (rédigé en français) dans la langue
// donnée, avec la section « notifications_api » du fichier de langue, comme le fait le front
// pour la cloche (traduireTexteApi dans assets/js/api.js). Les parties variables sont remplacées
// par {m} (motif), {t} (titre entre « ») et {n} (nombre) pour trouver la traduction, puis remises
// à leur place. Sans fichier ou sans traduction, le texte français est renvoyé.
func traduireNotification(texte, langue string) string {
	contenu, err := os.ReadFile(filepath.Join(dossierTraductions(), langue+".json"))
	if err != nil {
		return texte
	}
	var fichier struct {
		Notifications map[string]string `json:"notifications_api"`
	}
	if json.Unmarshal(contenu, &fichier) != nil {
		return texte
	}

	variables := map[string][]string{}
	cle := expressionMotif.ReplaceAllStringFunc(texte, func(partie string) string {
		variables["m"] = append(variables["m"], expressionMotif.FindStringSubmatch(partie)[1])
		return "Motif : {m}"
	})
	cle = expressionTitre.ReplaceAllStringFunc(cle, func(partie string) string {
		variables["t"] = append(variables["t"], expressionTitre.FindStringSubmatch(partie)[1])
		return "« {t} »"
	})
	cle = expressionNombre.ReplaceAllStringFunc(cle, func(partie string) string {
		variables["n"] = append(variables["n"], partie)
		return "{n}"
	})

	traduction, existe := fichier.Notifications[cle]
	if !existe {
		return texte
	}
	return expressionVariable.ReplaceAllStringFunc(traduction, func(partie string) string {
		nom := partie[1:2]
		if len(variables[nom]) == 0 {
			return ""
		}
		valeur := variables[nom][0]
		variables[nom] = variables[nom][1:]
		return valeur
	})
}

// notifierUtilisateur notifie un utilisateur sans lien vers une page : voir
// [notifierAvecLien].
func notifierUtilisateur(utilisateurID int, titre, message string) {
	notifierAvecLien(utilisateurID, titre, message, "")
}

// notifierAvecLien enregistre une notification dans le site (cloche de l'espace),
// puis l'envoie en push OneSignal. Le lien (facultatif) est la page de l'espace à
// ouvrir depuis la notification.
//
// Elle est appelée depuis tout le code métier et ne renvoie rien : un échec du
// push est seulement écrit dans le journal, pour ne jamais faire échouer
// l'action qui a déclenché la notification. Un identifiant nul ou négatif est
// ignoré.
func notifierAvecLien(utilisateurID int, titre, message, lien string) {
	if utilisateurID <= 0 {
		return
	}
	enregistrerNotificationSite(utilisateurID, titre, message, lien)
	if err := envoyerNotification(utilisateurID, titre, message); err != nil {
		log.Printf("notification OneSignal impossible pour l'utilisateur %d : %v", utilisateurID, err)
	}
}
