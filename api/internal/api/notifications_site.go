package api

import (
	"database/sql"
	"log"
	"net/http"
	"time"
)

// Notifications affichées dans le site (cloche de l'espace). Chaque appel à notifierUtilisateur()
// les enregistre ici, ce qui marche sans HTTPS ni OneSignal ; le push reste un bonus.

// baseNotifications est la connexion utilisée par [notifierUtilisateur], qui est
// appelée depuis tout le code sans accès au [Serveur]. Elle est renseignée à la
// création du serveur ; tant qu'elle vaut nil, aucune notification n'est
// enregistrée.
var baseNotifications *sql.DB

// notificationsAffichees est le nombre maximal de notifications, les plus
// récentes, renvoyées par [Serveur.gererMesNotifications].
const notificationsAffichees = 30

// NotificationSite représente une notification de la table
// notifications_utilisateurs. Lien est la page de l'espace à ouvrir au clic, ou
// nil s'il n'y en a pas.
type NotificationSite struct {
	ID           int       `json:"id"`
	Titre        string    `json:"titre"`
	Message      string    `json:"message"`
	Lien         *string   `json:"lien"`
	Lue          bool      `json:"lue"`
	DateCreation time.Time `json:"date_creation"`
}

// enregistrerNotificationSite ajoute une notification dans la cloche de
// l'utilisateur. Un lien vide est enregistré comme NULL. Une erreur est
// seulement écrite dans le journal, pour ne pas faire échouer l'action appelante.
func enregistrerNotificationSite(utilisateurID int, titre, message, lien string) {
	if baseNotifications == nil {
		return
	}
	var lienSQL any
	if lien != "" {
		lienSQL = lien
	}
	if _, err := baseNotifications.Exec(
		"INSERT INTO notifications_utilisateurs (utilisateur_id, titre, message, lien) VALUES ($1, $2, $3, $4)",
		utilisateurID, titre, message, lienSQL,
	); err != nil {
		log.Printf("notification du site impossible pour l'utilisateur %d : %v", utilisateurID, err)
	}
}

// gererMesNotifications traite GET /api/moi/notifications : pour l'utilisateur
// connecté (tout rôle), elle renvoie ses [notificationsAffichees] notifications
// les plus récentes et le nombre total de notifications non lues, affiché sur la
// cloche. Elle répond 401 sans connexion.
func (s *Serveur) gererMesNotifications(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	resultat := struct {
		Notifications []NotificationSite `json:"notifications"`
		NonLues       int                `json:"non_lues"`
	}{Notifications: make([]NotificationSite, 0)}

	if err := s.db.QueryRow("SELECT count(*) FROM notifications_utilisateurs WHERE utilisateur_id = $1 AND NOT lue",
		utilisateurID).Scan(&resultat.NonLues); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	lignes, err := s.db.Query(`
		SELECT id, titre, message, lien, lue, date_creation FROM notifications_utilisateurs
		WHERE utilisateur_id = $1 ORDER BY date_creation DESC, id DESC LIMIT $2`, utilisateurID, notificationsAffichees)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()
	for lignes.Next() {
		var n NotificationSite
		if err := lignes.Scan(&n.ID, &n.Titre, &n.Message, &n.Lien, &n.Lue, &n.DateCreation); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		resultat.Notifications = append(resultat.Notifications, n)
	}
	envoyerJSON(w, http.StatusOK, resultat)
}

// gererNotificationLue traite PUT /api/moi/notifications/{id}/lue : elle marque
// une notification comme lue et répond 204. La condition sur utilisateur_id
// empêche de modifier la notification d'un autre utilisateur, qui reçoit alors
// 404 comme pour une notification inexistante.
func (s *Serveur) gererNotificationLue(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "id invalide")
		return
	}
	resultat, err := s.db.Exec("UPDATE notifications_utilisateurs SET lue = true WHERE id = $1 AND utilisateur_id = $2",
		id, utilisateurID)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if n, _ := resultat.RowsAffected(); n == 0 {
		envoyerErreur(w, http.StatusNotFound, "notification introuvable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// gererNotificationTest traite POST /api/moi/notifications/test : l'utilisateur
// connecté s'envoie une notification de test depuis Mon compte. Elle arrive dans
// la cloche du site et, si le navigateur est abonné, en push. La réponse
// {"push": "envoyee"} ou {"push": "echec"} dit si l'envoi à OneSignal a réussi.
func (s *Serveur) gererNotificationTest(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	const titre = "Notification de test"
	const message = "Bravo, les notifications UpcycleConnect fonctionnent sur cet appareil."
	enregistrerNotificationSite(utilisateurID, titre, message, "mon-compte")
	resultat := map[string]string{"push": "envoyee"}
	if err := envoyerNotification(utilisateurID, titre, message); err != nil {
		log.Printf("notification de test OneSignal impossible pour l'utilisateur %d : %v", utilisateurID, err)
		resultat["push"] = "echec"
	}
	envoyerJSON(w, http.StatusOK, resultat)
}

// gererToutesNotificationsLues traite PUT /api/moi/notifications/lues : elle
// marque comme lues toutes les notifications de l'utilisateur connecté et répond
// 204.
func (s *Serveur) gererToutesNotificationsLues(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}
	if _, err := s.db.Exec("UPDATE notifications_utilisateurs SET lue = true WHERE utilisateur_id = $1 AND NOT lue",
		utilisateurID); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
