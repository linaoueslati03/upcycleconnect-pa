package api

import (
	"encoding/json"
	"log"
	"net/http"
)

// RequeteNotification est le corps attendu par POST /api/notifications.
type RequeteNotification struct {
	UtilisateurID int    `json:"utilisateur_id"`
	Titre         string `json:"titre"`
	Message       string `json:"message"`
}

// envoyerNotification envoie une notification push OneSignal à un seul
// utilisateur. Le même texte sert pour le français et l'anglais, car les
// notifications métier sont rédigées dans une seule langue.
func envoyerNotification(utilisateurID int, titre, message string) error {
	_, err := envoyerOneSignal([]int{utilisateurID}, ContenuNotification{
		TitreFR: titre, MessageFR: message, TitreEN: titre, MessageEN: message,
	})
	return err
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

// gererEnvoiNotification traite POST /api/notifications : elle envoie une
// notification push (sans l'enregistrer dans la cloche du site). Il faut être
// connecté, et l'on ne peut l'envoyer qu'à soi-même.
//
// Réponses : 400 si le corps est invalide ou incomplet, 401 sans connexion, 403
// si le destinataire n'est pas l'utilisateur connecté, 502 si OneSignal refuse
// l'envoi.
func (s *Serveur) gererEnvoiNotification(w http.ResponseWriter, r *http.Request) {
	var demande RequeteNotification

	if err := json.NewDecoder(r.Body).Decode(&demande); err != nil {
		envoyerJSON(w, http.StatusBadRequest, map[string]string{
			"erreur": "Requête invalide",
		})
		return
	}

	if demande.UtilisateurID <= 0 || demande.Titre == "" || demande.Message == "" {
		envoyerJSON(w, http.StatusBadRequest, map[string]string{
			"erreur": "Identifiant, titre et message obligatoires",
		})
		return
	}

	idConnecte, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerJSON(w, http.StatusUnauthorized, map[string]string{
			"erreur": "Authentification requise",
		})
		return
	}

	if idConnecte != demande.UtilisateurID {
		envoyerJSON(w, http.StatusForbidden, map[string]string{
			"erreur": "Vous ne pouvez pas envoyer une notification à cet utilisateur",
		})
		return
	}

	if err := envoyerNotification(
		demande.UtilisateurID,
		demande.Titre,
		demande.Message,
	); err != nil {
		envoyerJSON(w, http.StatusBadGateway, map[string]string{
			"erreur": "Impossible d'envoyer la notification",
		})
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{
		"message": "Notification envoyée",
	})
}
