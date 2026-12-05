package api

import "log"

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
