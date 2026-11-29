package api

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

// longueurMotDePasseTemporaire est la longueur des mots de passe générés lors d'une
// réinitialisation.
const longueurMotDePasseTemporaire = 16

// famillesCaracteres liste les familles de caractères des mots de passe temporaires :
// majuscules, minuscules, chiffres et symboles. Les caractères faciles à confondre
// (I, O, l, 0, 1) sont exclus pour que le mot de passe puisse être recopié sans erreur.
var famillesCaracteres = []string{
	"ABCDEFGHJKLMNPQRSTUVWXYZ",
	"abcdefghijkmnopqrstuvwxyz",
	"23456789",
	"!@#$%&*?-+",
}

// errUtilisateurIntrouvable est renvoyée quand l'utilisateur à réinitialiser n'existe pas.
var errUtilisateurIntrouvable = errors.New("utilisateur introuvable")

// caractereAuHasard tire un caractère de alphabet avec le générateur cryptographique
// crypto/rand (et non math/rand, prévisible).
func caractereAuHasard(alphabet string) (byte, error) {
	position, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
	if err != nil {
		return 0, err
	}
	return alphabet[position.Int64()], nil
}

// genererMotDePasseTemporaire crée un mot de passe de longueurMotDePasseTemporaire
// caractères contenant au moins un caractère de chaque famille de [famillesCaracteres].
//
// Un caractère de chaque famille est d'abord placé, le reste est tiré parmi toutes les
// familles, puis le tout est mélangé (mélange de Fisher-Yates) pour que les premiers
// caractères ne suivent pas toujours l'ordre des familles.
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
		j := position.Int64()
		motDePasse[i], motDePasse[j] = motDePasse[j], motDePasse[i]
	}
	return string(motDePasse), nil
}

// reinitialiserMotDePasse remplace le mot de passe de l'utilisateur par un mot de passe
// temporaire et renvoie ce dernier en clair (il n'est stocké que haché).
//
// Dans une même transaction, l'utilisateur est obligé de changer de mot de passe à sa
// prochaine connexion et toutes ses sessions sont supprimées, ce qui le déconnecte partout.
// Elle renvoie [errUtilisateurIntrouvable] si l'identifiant n'existe pas.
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

// ReinitialiserMotDePasseParEmail réinitialise le mot de passe du compte qui porte cet
// e-mail et renvoie le mot de passe temporaire. Elle sert à la commande en ligne
//
//	api reinitialiser-mot-de-passe <email>
//
// (voir cmd/api/main.go), utile par exemple si plus aucun administrateur ne peut se connecter.
func (s *Serveur) ReinitialiserMotDePasseParEmail(email string) (string, error) {
	var utilisateurID int
	err := s.db.QueryRow("SELECT id FROM utilisateurs WHERE lower(email) = $1", normaliserEmail(email)).Scan(&utilisateurID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errUtilisateurIntrouvable
	}
	if err != nil {
		return "", err
	}
	return s.reinitialiserMotDePasse(utilisateurID)
}

// gererReinitialisationMotDePasse traite PUT /api/utilisateurs/{id}/mot-de-passe,
// réservée aux administrateurs. Elle renvoie {"mot_de_passe_temporaire": …} à transmettre
// à l'utilisateur ; 404 si l'utilisateur n'existe pas.
//
// Un administrateur ne peut pas réinitialiser son propre mot de passe par cette route
// (400) : il doit passer par « Mon compte », qui exige l'ancien mot de passe.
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

	motDePasse, err := s.reinitialiserMotDePasse(id)
	if errors.Is(err, errUtilisateurIntrouvable) {
		envoyerErreur(w, http.StatusNotFound, "utilisateur introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"mot_de_passe_temporaire": motDePasse})
}
