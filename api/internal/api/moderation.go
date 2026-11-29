package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

// nomComplet est l'expression SQL du prénom et du nom complets (alias u pour utilisateurs).
// La modération affiche le nom entier, contrairement au forum public qui n'en montre que
// l'initiale.
const nomComplet = `u.prenom || ' ' || u.nom`

// SignalementModeration est un signalement vu par un modérateur : le motif, qui a signalé,
// le message visé (contenu, statut, auteur) et le sujet qui le contient.
type SignalementModeration struct {
	ID            int       `json:"id"`
	Motif         *string   `json:"motif"`
	Statut        string    `json:"statut"`
	CreatedAt     time.Time `json:"created_at"`
	SignalePar    string    `json:"signale_par"`
	MessageID     int       `json:"message_id"`
	Contenu       string    `json:"contenu"`
	StatutMessage string    `json:"statut_message"`
	AuteurMessage string    `json:"auteur_message"`
	SujetID       int       `json:"sujet_id"`
	TitreSujet    string    `json:"titre_sujet"`
}

// SujetModeration est un sujet du forum vu par un modérateur, avec le contenu de son premier
// message pour pouvoir le valider sans ouvrir le sujet.
type SujetModeration struct {
	ID         int       `json:"id"`
	Titre      string    `json:"titre"`
	Auteur     string    `json:"auteur"`
	Statut     string    `json:"statut"`
	Visibilite string    `json:"visibilite"`
	Categorie  string    `json:"categorie"`
	Epingle    bool      `json:"epingle"`
	Contenu    string    `json:"contenu"`
	CreatedAt  time.Time `json:"created_at"`
}

// DecisionEntree est le corps JSON des décisions de modération : le nouveau statut.
type DecisionEntree struct {
	Statut string `json:"statut"`
}

// lireDecision décode le corps JSON d'une décision et vérifie que le statut demandé fait
// partie de statutsAutorises. Sinon elle répond elle-même 400 et renvoie false.
func lireDecision(w http.ResponseWriter, r *http.Request, statutsAutorises ...string) (string, bool) {
	var entree DecisionEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return "", false
	}
	for _, statut := range statutsAutorises {
		if entree.Statut == statut {
			return entree.Statut, true
		}
	}
	envoyerErreur(w, http.StatusBadRequest, "statut invalide")
	return "", false
}

// journaliserModeration enregistre une action de modération dans la table moderation_actions
// (qui a fait quoi, sur quel élément), dans la même transaction que l'action elle-même :
// si l'une échoue, l'autre est annulée, et le journal reste fidèle.
func journaliserModeration(tx *sql.Tx, moderateurID int, cibleType string, cibleID int, action string) error {
	_, err := tx.Exec(
		"INSERT INTO moderation_actions (moderateur_id, cible_type, cible_id, action) VALUES ($1, $2, $3, $4)",
		moderateurID, cibleType, cibleID, action,
	)
	return err
}

// gererListeSignalements traite GET /api/moderation/signalements?statut=, réservée aux
// salariés et administrateurs : les signalements du statut demandé (« a_traiter » par
// défaut, « tous » pour tout voir), du plus récent au plus ancien.
func (s *Serveur) gererListeSignalements(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.exigerSalarieOuAdmin(w, r); !ok {
		return
	}

	statut := r.URL.Query().Get("statut")
	if statut == "" {
		statut = "a_traiter"
	}

	lignes, err := s.db.Query(`
		SELECT sg.id, sg.motif, sg.statut, sg.created_at, `+nomComplet+`,
		       m.id, m.contenu, m.statut, auteur.prenom || ' ' || auteur.nom, su.id, su.titre
		FROM forum_signalements sg
		JOIN utilisateurs u ON u.id = sg.signale_par_utilisateur_id
		JOIN forum_messages m ON m.id = sg.message_id
		JOIN utilisateurs auteur ON auteur.id = m.auteur_utilisateur_id
		JOIN forum_sujets su ON su.id = m.sujet_id
		WHERE $1 = 'tous' OR sg.statut = $1
		ORDER BY sg.created_at DESC`, statut)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	signalements := make([]SignalementModeration, 0)
	for lignes.Next() {
		var sg SignalementModeration
		if err := lignes.Scan(&sg.ID, &sg.Motif, &sg.Statut, &sg.CreatedAt, &sg.SignalePar, &sg.MessageID, &sg.Contenu,
			&sg.StatutMessage, &sg.AuteurMessage, &sg.SujetID, &sg.TitreSujet); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		signalements = append(signalements, sg)
	}

	envoyerJSON(w, http.StatusOK, signalements)
}

// gererDecisionSignalement traite PUT /api/moderation/signalements/{id}, réservée aux
// salariés et administrateurs : classe un signalement en « traite » ou « rejete ».
//
// Le message visé n'est pas modifié ici (voir [Serveur.gererStatutMessage] pour le masquer).
// La décision est journalisée. Renvoie 404 si le signalement n'existe pas.
func (s *Serveur) gererDecisionSignalement(w http.ResponseWriter, r *http.Request) {
	moderateurID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	statut, ok := lireDecision(w, r, "traite", "rejete")
	if !ok {
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	resultat, err := tx.Exec("UPDATE forum_signalements SET statut = $1 WHERE id = $2", statut, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "signalement introuvable")
		return
	}

	if err := journaliserModeration(tx, moderateurID, "signalement", id, statut); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"statut": statut})
}

// gererStatutMessage traite PUT /api/forums/messages/{id}/statut, réservée aux salariés et
// administrateurs : masque un message ou le rend de nouveau visible.
//
// Masquer un message clôt aussi ses signalements encore à traiter. Un message masqué
// disparaît du forum et des compteurs. La décision est journalisée.
func (s *Serveur) gererStatutMessage(w http.ResponseWriter, r *http.Request) {
	moderateurID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	statut, ok := lireDecision(w, r, "masque", "visible")
	if !ok {
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	resultat, err := tx.Exec("UPDATE forum_messages SET statut = $1 WHERE id = $2", statut, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "message introuvable")
		return
	}

	if statut == "masque" {
		_, err := tx.Exec("UPDATE forum_signalements SET statut = 'traite' WHERE message_id = $1 AND statut = 'a_traiter'", id)
		if err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
	}

	if err := journaliserModeration(tx, moderateurID, "message", id, statut); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"statut": statut})
}

// gererListeSujetsModeration traite GET /api/moderation/sujets?statut=, réservée aux salariés
// et administrateurs : les sujets du statut demandé (« en_attente » par défaut, « tous » pour
// tout voir), du plus récent au plus ancien.
func (s *Serveur) gererListeSujetsModeration(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.exigerSalarieOuAdmin(w, r); !ok {
		return
	}

	statut := r.URL.Query().Get("statut")
	if statut == "" {
		statut = "en_attente"
	}

	lignes, err := s.db.Query(`
		SELECT f.id, f.titre, `+nomComplet+`, f.statut, f.visibilite, c.code, f.epingle, f.created_at,
		       COALESCE((SELECT m.contenu FROM forum_messages m WHERE m.sujet_id = f.id
		                 ORDER BY m.created_at, m.id LIMIT 1), '')
		FROM forum_sujets f
		JOIN utilisateurs u ON u.id = f.auteur_utilisateur_id
		JOIN forum_categories c ON c.id = f.categorie_id
		WHERE $1 = 'tous' OR f.statut = $1
		ORDER BY f.created_at DESC`, statut)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	sujets := make([]SujetModeration, 0)
	for lignes.Next() {
		var su SujetModeration
		if err := lignes.Scan(&su.ID, &su.Titre, &su.Auteur, &su.Statut, &su.Visibilite, &su.Categorie, &su.Epingle,
			&su.CreatedAt, &su.Contenu); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		sujets = append(sujets, su)
	}

	envoyerJSON(w, http.StatusOK, sujets)
}

// gererStatutSujet traite PUT /api/forums/sujets/{id}/statut, réservée aux salariés et
// administrateurs : valide un sujet (il devient visible selon sa visibilité) ou le refuse
// (il n'est plus visible que des modérateurs). La décision est journalisée.
func (s *Serveur) gererStatutSujet(w http.ResponseWriter, r *http.Request) {
	moderateurID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	statut, ok := lireDecision(w, r, "valide", "rejete")
	if !ok {
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	resultat, err := tx.Exec("UPDATE forum_sujets SET statut = $1 WHERE id = $2", statut, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "sujet introuvable")
		return
	}

	if err := journaliserModeration(tx, moderateurID, "sujet", id, statut); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"statut": statut})
}

// EpingleEntree est le corps JSON attendu pour épingler ou désépingler un sujet.
type EpingleEntree struct {
	Epingle bool `json:"epingle"`
}

// gererEpingleSujet traite PUT /api/forums/sujets/{id}/epingle, réservée aux salariés et
// administrateurs : épingle un sujet validé (il passe en tête de la liste des sujets) ou le
// désépingle. Renvoie 404 si le sujet n'existe pas ou n'est pas validé. L'action est journalisée.
func (s *Serveur) gererEpingleSujet(w http.ResponseWriter, r *http.Request) {
	moderateurID, _, ok := s.exigerSalarieOuAdmin(w, r)
	if !ok {
		return
	}
	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	var entree EpingleEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	resultat, err := tx.Exec("UPDATE forum_sujets SET epingle = $1 WHERE id = $2 AND statut = 'valide'", entree.Epingle, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "sujet validé introuvable")
		return
	}
	action := "desepingle"
	if entree.Epingle {
		action = "epingle"
	}
	if err := journaliserModeration(tx, moderateurID, "sujet", id, action); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]bool{"epingle": entree.Epingle})
}
