package api

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/linaoueslati03/upcycleconnect-pa/api/internal/ml"
)

// Serveur regroupe ce dont les fonctions de l'API ont besoin : la connexion à la base
// PostgreSQL et le modèle de prédiction (paquet ml) utilisé par les routes de prédictions.
// Chaque route est une méthode de Serveur (voir [Serveur.Routes]).
type Serveur struct {
	db     *sql.DB
	modele *ml.Modele
}

// NouveauServeur crée le serveur de l'API à partir de la connexion à la base et du modèle
// de prédiction.
//
// Il renseigne aussi la variable de paquet baseNotifications, pour que les notifications
// du site puissent être enregistrées depuis des fonctions qui n'ont pas accès au serveur.
func NouveauServeur(db *sql.DB, modele *ml.Modele) *Serveur {
	baseNotifications = db
	return &Serveur{db: db, modele: modele}
}

// gererSante traite GET /api/sante, ouverte à tous : elle vérifie que la base répond.
// Elle renvoie {"statut": "ok"}, ou 503 si la base est injoignable (utile pour la
// surveillance du conteneur et pour vérifier un déploiement).
func (s *Serveur) gererSante(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(); err != nil {
		log.Println("base de données injoignable :", err)
		envoyerJSON(w, http.StatusServiceUnavailable, map[string]string{"statut": "erreur", "message": "base de données injoignable"})
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"statut": "ok"})
}
