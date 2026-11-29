package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// MonCompte est la fiche renvoyée à l'utilisateur connecté sur son propre compte :
// les champs communs d'[Utilisateur], complétés de ceux qui ne concernent que lui.
//
// TutorielVu indique si le tutoriel de première connexion a déjà été vu.
// DoitChangerMotDePasse est vrai après une réinitialisation par un administrateur : tant
// qu'il l'est, l'API refuse les autres routes (voir utilisateurConnecte) et le front demande
// à l'utilisateur de choisir un nouveau mot de passe. Abonnement, Siret et
// AdresseEntreprise concernent les comptes professionnels.
type MonCompte struct {
	Utilisateur
	TutorielVu            bool    `json:"tutoriel_vu"`
	DoitChangerMotDePasse bool    `json:"doit_changer_mot_de_passe"`
	Abonnement            string  `json:"abonnement"`
	Siret                 *string `json:"siret"`
	AdresseEntreprise     *string `json:"adresse_entreprise"`
}

// MotDePasseEntree est le corps JSON attendu par PUT /api/moi/mot-de-passe.
type MotDePasseEntree struct {
	AncienMotDePasse  string `json:"ancien_mot_de_passe"`
	NouveauMotDePasse string `json:"nouveau_mot_de_passe"`
}

// MonCompteEntree est le corps JSON attendu par PUT /api/moi ; LanguePrefereeID peut
// être null pour revenir à la langue par défaut.
type MonCompteEntree struct {
	Nom              string `json:"nom"`
	Prenom           string `json:"prenom"`
	Email            string `json:"email"`
	LanguePrefereeID *int   `json:"langue_preferee_id"`
}

// gererMonCompte traite GET /api/moi, réservée à un utilisateur connecté (401 sinon) :
// elle renvoie son [MonCompte]. Cette route reste accessible quand un changement de mot
// de passe est exigé, pour que le front puisse le détecter.
func (s *Serveur) gererMonCompte(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var u MonCompte
	var langueID sql.NullInt64
	err = s.db.QueryRow(`
		SELECT id, role_id, nom, prenom, email, statut, langue_preferee_id, upcycling_score, date_creation, tutoriel_vu,
		       doit_changer_mot_de_passe, abonnement, siret, adresse_entreprise
		FROM utilisateurs WHERE id = $1`, utilisateurID,
	).Scan(&u.ID, &u.RoleID, &u.Nom, &u.Prenom, &u.Email, &u.Statut, &langueID, &u.UpcyclingScore, &u.DateCreation, &u.TutorielVu,
		&u.DoitChangerMotDePasse, &u.Abonnement, &u.Siret, &u.AdresseEntreprise)

	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if langueID.Valid {
		v := int(langueID.Int64)
		u.LanguePrefereeID = &v
	}

	envoyerJSON(w, http.StatusOK, u)
}

// gererModificationMonCompte traite PUT /api/moi, réservée à un utilisateur connecté :
// il modifie ses nom, prénom, e-mail et langue préférée (corps [MonCompteEntree]).
// Elle renvoie l'[Utilisateur] mis à jour ; 400 si un champ obligatoire manque ou si
// l'e-mail est invalide, 409 si l'e-mail est déjà pris (voir gererErreurPostgres).
func (s *Serveur) gererModificationMonCompte(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var entree MonCompteEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	// Même forme qu'à l'inscription (minuscules, sans espaces), pour que la connexion retrouve le compte
	entree.Email = normaliserEmail(entree.Email)
	if strings.TrimSpace(entree.Nom) == "" || strings.TrimSpace(entree.Prenom) == "" || strings.TrimSpace(entree.Email) == "" {
		envoyerErreur(w, http.StatusBadRequest, "champs obligatoires manquants")
		return
	}
	if !strings.Contains(entree.Email, "@") {
		envoyerErreur(w, http.StatusBadRequest, "email invalide")
		return
	}

	var u Utilisateur
	err = s.db.QueryRow(`
		UPDATE utilisateurs SET nom = $1, prenom = $2, email = $3, langue_preferee_id = $4
		WHERE id = $5
		RETURNING id, role_id, statut, upcycling_score, date_creation`,
		entree.Nom, entree.Prenom, entree.Email, entree.LanguePrefereeID, utilisateurID,
	).Scan(&u.ID, &u.RoleID, &u.Statut, &u.UpcyclingScore, &u.DateCreation)

	if err != nil {
		gererErreurPostgres(w, err)
		return
	}

	u.Nom = entree.Nom
	u.Prenom = entree.Prenom
	u.Email = entree.Email
	u.LanguePrefereeID = entree.LanguePrefereeID

	envoyerJSON(w, http.StatusOK, u)
}

// gererTutorielVu traite PUT /api/moi/tutoriel, réservée à un utilisateur connecté :
// elle note que le tutoriel a été vu (et à quelle date), pour ne plus l'afficher.
func (s *Serveur) gererTutorielVu(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	_, err = s.db.Exec(
		"UPDATE utilisateurs SET tutoriel_vu = TRUE, date_tutoriel_vu = now() WHERE id = $1",
		utilisateurID,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"message": "tutoriel marqué comme vu"})
}

// gererChangementMotDePasse traite PUT /api/moi/mot-de-passe, réservée à un utilisateur
// connecté (corps [MotDePasseEntree]). Le nouveau mot de passe doit respecter les règles
// de validerMotDePasse et l'ancien doit être correct, sinon 400.
//
// Le nouveau mot de passe est enregistré haché avec bcrypt, et l'obligation de changer
// de mot de passe (après une réinitialisation) est levée.
func (s *Serveur) gererChangementMotDePasse(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var entree MotDePasseEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	if message := validerMotDePasse(entree.NouveauMotDePasse); message != "" {
		envoyerErreur(w, http.StatusBadRequest, message)
		return
	}

	var hashActuel string
	if err := s.db.QueryRow("SELECT mot_de_passe_hash FROM utilisateurs WHERE id = $1", utilisateurID).Scan(&hashActuel); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hashActuel), []byte(entree.AncienMotDePasse)) != nil {
		envoyerErreur(w, http.StatusBadRequest, "ancien mot de passe incorrect")
		return
	}

	nouveauHash, err := bcrypt.GenerateFromPassword([]byte(entree.NouveauMotDePasse), bcrypt.DefaultCost)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if _, err := s.db.Exec("UPDATE utilisateurs SET mot_de_passe_hash = $1, doit_changer_mot_de_passe = FALSE WHERE id = $2", string(nouveauHash), utilisateurID); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"message": "mot de passe modifié"})
}
