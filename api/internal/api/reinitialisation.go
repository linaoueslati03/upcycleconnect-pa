package api

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/smtp"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// longueurMotDePasseTemporaire est la longueur des mots de passe générés lors d'une
// réinitialisation.
const longueurMotDePasseTemporaire = 16

// famillesCaracteres liste les familles de caractères des mots de passe temporaires.
var famillesCaracteres = []string{
	"ABCDEFGHJKLMNPQRSTUVWXYZ",
	"abcdefghijkmnopqrstuvwxyz",
	"23456789",
	"!@#$%&*?-+",
}

// errUtilisateurIntrouvable est renvoyée quand l'utilisateur à réinitialiser n'existe pas.
var errUtilisateurIntrouvable = errors.New("utilisateur introuvable")

// caractereAuHasard tire un caractère avec le générateur cryptographique.
func caractereAuHasard(alphabet string) (byte, error) {
	position, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
	if err != nil {
		return 0, err
	}
	return alphabet[position.Int64()], nil
}

// genererMotDePasseTemporaire crée un mot de passe aléatoire de 16 caractères.
func genererMotDePasseTemporaire() (string, error) {
	tousLesCaracteres := ""
	motDePasse := make([]byte, 0, longueurMotDePasseTemporaire)

	for _, famille := range famillesCaracteres {
		tousLesCaracteres += famille
		caractere, err := caractereAuHasard(famille)
		if err != nil {
			return "", err
		}
		motDePasse = append(motDePasse, caractere)
	}

	for len(motDePasse) < longueurMotDePasseTemporaire {
		caractere, err := caractereAuHasard(tousLesCaracteres)
		if err != nil {
			return "", err
		}
		motDePasse = append(motDePasse, caractere)
	}

	for i := len(motDePasse) - 1; i > 0; i-- {
		position, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		j := int(position.Int64())
		motDePasse[i], motDePasse[j] = motDePasse[j], motDePasse[i]
	}

	return string(motDePasse), nil
}

// envoyerEmailSMTP transmet un e-mail au serveur Postfix de la DMZ.
// Variables d'environnement : SMTP_HOST, SMTP_PORT et SMTP_FROM.
// Ce serveur Postfix accepte ici les connexions du réseau applicatif sans authentification.
func envoyerEmailSMTP(destinataire, sujet, corps string) error {
	hote := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	expediteur := os.Getenv("SMTP_FROM")

	if hote == "" {
		hote = "192.168.100.10"
	}
	if port == "" {
		port = "25"
	}
	if expediteur == "" {
		expediteur = "noreply@upcycleconnect.local"
	}

	if strings.TrimSpace(destinataire) == "" {
		return errors.New("adresse e-mail du destinataire vide")
	}

	message := fmt.Sprintf(
		"From: UpcycleConnect <%s>\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		expediteur, destinataire, sujet, corps,
	)

	return smtp.SendMail(
		hote+":"+port,
		nil,
		expediteur,
		[]string{destinataire},
		[]byte(message),
	)
}

// reinitialiserMotDePasse remplace le mot de passe par un mot de passe temporaire.
// Toutes les sessions de l'utilisateur sont supprimées.
func (s *Serveur) reinitialiserMotDePasse(utilisateurID int) (string, error) {
	motDePasse, err := genererMotDePasseTemporaire()
	if err != nil {
		return "", err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(motDePasse), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	resultat, err := tx.Exec(
		"UPDATE utilisateurs SET mot_de_passe_hash = $1, doit_changer_mot_de_passe = TRUE WHERE id = $2",
		string(hash), utilisateurID,
	)
	if err != nil {
		return "", err
	}

	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		return "", errUtilisateurIntrouvable
	}

	if _, err := tx.Exec("DELETE FROM sessions WHERE utilisateur_id = $1", utilisateurID); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}

	return motDePasse, nil
}

// ReinitialiserMotDePasseParEmail est conservée pour la commande de secours en ligne.
// Elle ne déclenche pas d'e-mail : elle renvoie le mot de passe à l'administrateur système.
func (s *Serveur) ReinitialiserMotDePasseParEmail(email string) (string, error) {
	var utilisateurID int
	err := s.db.QueryRow(
		"SELECT id FROM utilisateurs WHERE lower(email) = $1",
		strings.ToLower(strings.TrimSpace(email)),
	).Scan(&utilisateurID)

	if errors.Is(err, sql.ErrNoRows) {
		return "", errUtilisateurIntrouvable
	}
	if err != nil {
		return "", err
	}

	return s.reinitialiserMotDePasse(utilisateurID)
}

// gererReinitialisationMotDePasse traite PUT /api/utilisateurs/{id}/mot-de-passe.
// Après la réinitialisation administrative, le mot de passe temporaire est envoyé par e-mail.
func (s *Serveur) gererReinitialisationMotDePasse(w http.ResponseWriter, r *http.Request) {
	adminID, ok := s.exigerRole(w, r, roleAdministrateur)
	if !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	if id == adminID {
		envoyerErreur(w, http.StatusBadRequest, "changez votre propre mot de passe depuis « Mon compte »")
		return
	}

	var email string
	if err := s.db.QueryRow("SELECT email FROM utilisateurs WHERE id = $1", id).Scan(&email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			envoyerErreur(w, http.StatusNotFound, "utilisateur introuvable")
			return
		}
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	motDePasse, err := s.reinitialiserMotDePasse(id)
	if errors.Is(err, errUtilisateurIntrouvable) {
		envoyerErreur(w, http.StatusNotFound, "utilisateur introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	corps := fmt.Sprintf(
		"Bonjour,\n\nUn administrateur a réinitialisé votre mot de passe UpcycleConnect.\n\nVotre mot de passe temporaire est : %s\n\nConnectez-vous puis choisissez immédiatement un nouveau mot de passe.\n\nSi vous n'êtes pas à l'origine de cette demande, contactez l'équipe UpcycleConnect.\n",
		motDePasse,
	)

	if err := envoyerEmailSMTP(email, "Réinitialisation de votre mot de passe UpcycleConnect", corps); err != nil {
		// Le mot de passe a déjà été modifié en base : on journalise l'échec SMTP
		// et on avertit l'administrateur de contacter l'utilisateur autrement.
		log.Printf("échec envoi e-mail de réinitialisation à %s : %v", email, err)
		envoyerErreur(w, http.StatusBadGateway, "mot de passe réinitialisé mais e-mail non envoyé ; contactez l'utilisateur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{
		"message": "mot de passe temporaire envoyé par e-mail",
	})
}
