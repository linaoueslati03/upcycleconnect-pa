package api

import (
	"database/sql"
	"net/http"
	"time"
)

// Barème de l'upcycling score : nombre de points gagnés pour chaque action.
// Ces constantes sont utilisées à la fois pour créditer les points et pour afficher
// le barème (voir gererBaremeScore), ce qui garantit que les deux restent identiques.
//
//   - pointsDepotRecupere : un dépôt en conteneur est récupéré ;
//   - pointsAnnonceCedee : l'auteur d'une annonce la cède (don remis ou vente payée) ;
//   - pointsInscriptionOffre : inscription à une formation, un atelier ou un événement.
const (
	pointsDepotRecupere    = 10
	pointsAnnonceCedee     = 15
	pointsInscriptionOffre = 5
)

// RegleScore est une ligne du barème renvoyé au front : Cle est la clé de traduction
// (vue-i18n) qui décrit l'action, Points le nombre de points gagnés.
type RegleScore struct {
	Cle    string `json:"cle"`
	Points int    `json:"points"`
}

// gererBaremeScore traite GET /api/score/bareme, ouverte à tous : elle renvoie la liste
// des [RegleScore], c'est-à-dire les actions qui rapportent des points et leur valeur.
func (s *Serveur) gererBaremeScore(w http.ResponseWriter, r *http.Request) {
	envoyerJSON(w, http.StatusOK, []RegleScore{
		{Cle: "score.regle.inscription", Points: pointsInscriptionOffre},
		{Cle: "score.regle.depot", Points: pointsDepotRecupere},
		{Cle: "score.regle.annonce", Points: pointsAnnonceCedee},
	})
}

// executeur est satisfaite à la fois par *sql.DB et par *sql.Tx. Elle permet à
// [ajouterPointsScore] de s'exécuter dans la transaction de l'appelant, pour que les points
// ne soient crédités que si l'action qui les rapporte est elle-même enregistrée.
type executeur interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// ajouterPointsScore crédite delta points à l'utilisateur : elle trace l'opération dans
// score_historique avec son motif, puis met à jour le total utilisateurs.upcycling_score.
//
// Elle doit être appelée avec une transaction (voir [executeur]) pour que l'historique
// et le total restent cohérents.
func ajouterPointsScore(ex executeur, utilisateurID int, delta int, motif string) error {
	if _, err := ex.Exec(
		"INSERT INTO score_historique (utilisateur_id, delta, motif) VALUES ($1, $2, $3)",
		utilisateurID, delta, motif,
	); err != nil {
		return err
	}
	_, err := ex.Exec(
		"UPDATE utilisateurs SET upcycling_score = upcycling_score + $1 WHERE id = $2",
		delta, utilisateurID,
	)
	return err
}

// gererMonScore traite GET /api/moi/score, réservée à un utilisateur connecté :
// elle renvoie son total {"upcycling_score": n}, ou 401 sans session valide.
func (s *Serveur) gererMonScore(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var score int
	err = s.db.QueryRow("SELECT upcycling_score FROM utilisateurs WHERE id = $1", utilisateurID).Scan(&score)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]int{"upcycling_score": score})
}

// LigneScoreHistorique est une opération de l'historique du score : le nombre de points
// gagnés (Delta), la raison (Motif, absente si non renseignée) et la date.
type LigneScoreHistorique struct {
	ID    int       `json:"id"`
	Delta int       `json:"delta"`
	Motif *string   `json:"motif"`
	Date  time.Time `json:"date"`
}

// gererMonScoreHistorique traite GET /api/moi/score/historique, réservée à un utilisateur
// connecté : elle renvoie ses [LigneScoreHistorique], de la plus récente à la plus ancienne
// (liste vide s'il n'a encore rien gagné), ou 401 sans session valide.
func (s *Serveur) gererMonScoreHistorique(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	lignes, err := s.db.Query(
		"SELECT id, delta, motif, date FROM score_historique WHERE utilisateur_id = $1 ORDER BY date DESC",
		utilisateurID,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	historique := make([]LigneScoreHistorique, 0)
	for lignes.Next() {
		var l LigneScoreHistorique
		var motif sql.NullString
		if err := lignes.Scan(&l.ID, &l.Delta, &motif, &l.Date); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		if motif.Valid {
			l.Motif = &motif.String
		}
		historique = append(historique, l)
	}

	envoyerJSON(w, http.StatusOK, historique)
}
