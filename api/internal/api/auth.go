package api

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// dureeSession est la durée de validité d'une session après la connexion.
// Passé ce délai, le jeton est refusé par [Serveur.utilisateurConnecte] et il faut se reconnecter.
const dureeSession = 24 * time.Hour

// Codes des rôles, tels qu'enregistrés dans la colonne code de la table roles ;
// ce sont ces valeurs que l'on passe à [Serveur.exigerRole].
//
// Un particulier dépose des objets, publie des annonces et s'inscrit aux offres.
// Un professionnel récupère les objets déposés ; certaines fonctions demandent en plus
// l'abonnement Premium (voir [Serveur.exigerPremium]). Un salarié doit aussi avoir une ligne
// dans la table salaries (voir [Serveur.exigerSalarie]) ; les salariés responsables valident
// les offres des autres. Un administrateur a accès à tout le back-office et a aussi les droits
// d'un salarié responsable.
const (
	roleParticulier    = "particulier"
	roleProfessionnel  = "professionnel"
	roleSalarie        = "salarie"
	roleAdministrateur = "administrateur"
)

// Statuts possibles d'un compte (colonne utilisateurs.statut). Un compte suspendu par
// un administrateur ne peut plus se connecter et ses sessions en cours sont refusées.
const (
	statutActif    = "actif"
	statutSuspendu = "suspendu"
)

// abonnementPremium est la valeur de utilisateurs.abonnement pour un professionnel abonné.
// L'autre valeur autorisée par la base est freemium.
const abonnementPremium = "premium"

// routesAvantChangementMotDePasse liste les seules routes accessibles tant que l'utilisateur doit
// changer son mot de passe (colonne doit_changer_mot_de_passe, mise à vrai par une réinitialisation
// qui lui attribue un mot de passe provisoire) : consulter son compte, changer son mot de passe ou
// sa langue, se déconnecter. Toute autre route est refusée par [Serveur.utilisateurConnecte].
var routesAvantChangementMotDePasse = []string{"/api/moi", "/api/moi/mot-de-passe", "/api/moi/langue", "/api/logout"}

// Bornes de la politique de mot de passe appliquée par [validerMotDePasse] : la longueur
// minimale est comptée en caractères, la taille maximale en octets, car bcrypt n'accepte
// pas plus de 72 octets.
const (
	longueurMinimaleMotDePasse = 12
	tailleMaximaleMotDePasse   = 72
)

// validerMotDePasse applique la politique de mot de passe et renvoie un message d'erreur prêt
// à afficher, ou une chaîne vide si le mot de passe est accepté.
//
// Il faut au moins [longueurMinimaleMotDePasse] caractères, dont une majuscule, une minuscule,
// un chiffre et un caractère spécial (tout caractère qui n'est ni une lettre ni un chiffre,
// espace compris), et au plus [tailleMaximaleMotDePasse] octets.
func validerMotDePasse(motDePasse string) string {
	var majuscule, minuscule, chiffre, special bool
	for _, caractere := range motDePasse {
		switch {
		case unicode.IsUpper(caractere):
			majuscule = true
		case unicode.IsLower(caractere):
			minuscule = true
		case unicode.IsDigit(caractere):
			chiffre = true
		default:
			special = true
		}
	}

	if utf8.RuneCountInString(motDePasse) < longueurMinimaleMotDePasse || !(majuscule && minuscule && chiffre && special) {
		return "le mot de passe doit faire au moins 12 caractères et contenir une majuscule, une minuscule, un chiffre et un caractère spécial"
	}
	if len(motDePasse) > tailleMaximaleMotDePasse {
		return "le mot de passe est trop long (72 caractères au plus)"
	}
	return ""
}

// normaliserEmail renvoie l'adresse e-mail sans espaces autour et en minuscules.
// Elle est utilisée à l'inscription et à la connexion, pour qu'une même adresse
// saisie avec des majuscules différentes désigne toujours le même compte.
func normaliserEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// identifiants est le corps JSON attendu par POST /api/login.
type identifiants struct {
	Email      string `json:"email"`
	MotDePasse string `json:"mot_de_passe"`
}

// genererToken tire un jeton de session aléatoire de 32 octets avec crypto/rand et le renvoie
// en hexadécimal (64 caractères). Le jeton n'est transmis qu'une fois, au client :
// la base n'en garde que l'empreinte (voir [empreinteJeton]).
func genererToken() (string, error) {
	octets := make([]byte, 32)
	if _, err := rand.Read(octets); err != nil {
		return "", err
	}
	return hex.EncodeToString(octets), nil
}

// empreinteJeton renvoie l'empreinte SHA-256 d'un jeton, en hexadécimal.
//
// Seule cette empreinte est stockée dans sessions.empreinte_token : quelqu'un qui lirait la base
// ne pourrait pas réutiliser les sessions. Un hachage rapide suffit ici, contrairement aux mots
// de passe (bcrypt), car le jeton est long et entièrement aléatoire.
func empreinteJeton(token string) string {
	empreinte := sha256.Sum256([]byte(token))
	return hex.EncodeToString(empreinte[:])
}

// gererLogin traite POST /api/login, ouvert à tous.
//
// Il retrouve le compte par son e-mail (sans tenir compte de la casse), compare le mot de passe
// à son hachage bcrypt, refuse un compte suspendu, puis crée une session valable [dureeSession].
// La réponse contient le jeton, à renvoyer tel quel dans l'en-tête Authorization des requêtes
// suivantes, ainsi que le rôle, la langue préférée et l'indicateur doit_changer_mot_de_passe.
//
// Codes d'erreur : 400 si le JSON est invalide, 401 si l'e-mail ou le mot de passe est faux
// (même message dans les deux cas, pour ne pas révéler quelles adresses sont inscrites),
// 403 si le compte est suspendu.
func (s *Serveur) gererLogin(w http.ResponseWriter, r *http.Request) {
	var creds identifiants
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	// Trop d'échecs récents pour cet e-mail : on refuse sans même vérifier le mot de passe.
	email := normaliserEmail(creds.Email)
	if connexionBloquee(email) {
		envoyerErreur(w, http.StatusTooManyRequests, "trop de tentatives de connexion, réessayez dans 15 minutes")
		return
	}

	var utilisateurID int
	var hash, role, langue, statut string
	var doitChangerMotDePasse bool
	err := s.db.QueryRow(`
		SELECT u.id, u.mot_de_passe_hash, r.code, COALESCE(l.code, ''), u.statut, u.doit_changer_mot_de_passe
		FROM utilisateurs u
		JOIN roles r ON r.id = u.role_id
		LEFT JOIN langues l ON l.id = u.langue_preferee_id
		WHERE lower(u.email) = $1`,
		email,
	).Scan(&utilisateurID, &hash, &role, &langue, &statut, &doitChangerMotDePasse)

	if errors.Is(err, sql.ErrNoRows) {
		noterEchecConnexion(email)
		envoyerErreur(w, http.StatusUnauthorized, "email ou mot de passe incorrect")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(creds.MotDePasse)) != nil {
		noterEchecConnexion(email)
		envoyerErreur(w, http.StatusUnauthorized, "email ou mot de passe incorrect")
		return
	}
	oublierEchecsConnexion(email)

	// Le statut n'est vérifié qu'après le mot de passe : seul le titulaire du compte apprend qu'il est suspendu.
	if statut == statutSuspendu {
		envoyerErreur(w, http.StatusForbidden, "compte suspendu, contactez UpcycleConnect")
		return
	}

	token, err := genererToken()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	_, err = s.db.Exec(
		"INSERT INTO sessions (empreinte_token, utilisateur_id, date_expiration) VALUES ($1, $2, $3)",
		empreinteJeton(token), utilisateurID, time.Now().Add(dureeSession),
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]any{
		"id":                        utilisateurID,
		"token":                     token,
		"role":                      role,
		"langue":                    langue,
		"doit_changer_mot_de_passe": doitChangerMotDePasse,
	})
}

// gererLogout traite POST /api/logout : il supprime la session du jeton présent dans l'en-tête
// Authorization. Il renvoie 400 si l'en-tête manque ; un jeton inconnu ou déjà expiré
// est accepté sans erreur.
func (s *Serveur) gererLogout(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("Authorization")
	if token == "" {
		envoyerErreur(w, http.StatusBadRequest, "token manquant")
		return
	}

	if _, err := s.db.Exec("DELETE FROM sessions WHERE empreinte_token = $1", empreinteJeton(token)); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	envoyerJSON(w, http.StatusOK, map[string]string{"message": "déconnecté"})
}

// utilisateurConnecte renvoie l'identifiant de l'utilisateur à qui appartient le jeton
// de l'en-tête Authorization (le jeton brut, sans préfixe « Bearer »).
//
// Il renvoie une erreur si le jeton manque, si la session n'existe pas ou a expiré, si le compte
// n'est pas actif (un compte suspendu perd donc aussitôt ses sessions en cours), ou si
// l'utilisateur doit changer son mot de passe et que la route demandée ne fait pas partie de
// [routesAvantChangementMotDePasse].
//
// Il n'écrit rien dans la réponse (c'est à l'appelant de renvoyer 401) et ne vérifie pas le rôle :
// pour cela, voir [Serveur.exigerRole].
func (s *Serveur) utilisateurConnecte(r *http.Request) (int, error) {
	token := r.Header.Get("Authorization")
	if token == "" {
		return 0, errors.New("token manquant")
	}

	var utilisateurID int
	var doitChangerMotDePasse bool
	err := s.db.QueryRow(`
		SELECT s.utilisateur_id, u.doit_changer_mot_de_passe
		FROM sessions s
		JOIN utilisateurs u ON u.id = s.utilisateur_id
		WHERE s.empreinte_token = $1 AND s.date_expiration > now() AND u.statut = $2`,
		empreinteJeton(token), statutActif,
	).Scan(&utilisateurID, &doitChangerMotDePasse)
	if err != nil {
		return 0, errors.New("session invalide ou expirée")
	}
	if doitChangerMotDePasse && !slices.Contains(routesAvantChangementMotDePasse, r.URL.Path) {
		return 0, errors.New("changement de mot de passe obligatoire")
	}

	return utilisateurID, nil
}

// exigerRole vérifie que la requête vient d'un utilisateur connecté dont le rôle fait partie
// de rolesAutorises, et renvoie son identifiant avec true.
//
// En cas de refus, la réponse d'erreur est déjà écrite et le booléen vaut false : le handler
// doit simplement s'arrêter. Erreurs : 401 sans session valide, 403 si le rôle n'est pas autorisé.
// C'est le contrôle d'accès placé au début de la plupart des handlers :
//
//	utilisateurID, ok := s.exigerRole(w, r, roleSalarie, roleAdministrateur)
//	if !ok {
//		return
//	}
//
// Le rôle est relu en base à chaque requête : un changement de rôle s'applique immédiatement,
// sans attendre une nouvelle connexion.
func (s *Serveur) exigerRole(w http.ResponseWriter, r *http.Request, rolesAutorises ...string) (int, bool) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return 0, false
	}

	var role string
	err = s.db.QueryRow(
		"SELECT r.code FROM utilisateurs u JOIN roles r ON r.id = u.role_id WHERE u.id = $1",
		utilisateurID,
	).Scan(&role)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return 0, false
	}

	if !slices.Contains(rolesAutorises, role) {
		envoyerErreur(w, http.StatusForbidden, "accès refusé")
		return 0, false
	}

	return utilisateurID, true
}

// exigerSalarie réserve une route aux salariés : l'utilisateur doit avoir le rôle salarie
// et une ligne dans la table salaries. Les administrateurs ne passent pas ici
// (voir [Serveur.exigerSalarieOuAdmin]).
//
// estResponsable reprend salaries.est_responsable : un responsable peut modifier les offres
// des autres salariés (il ne les valide pas : seule la page Validations de l'administrateur
// publie une offre, voir [Serveur.gererDecisionOffre]). Si ok vaut false, l'erreur est déjà écrite :
// 401 sans session valide, 403 « réservé aux salariés » pour les autres comptes.
func (s *Serveur) exigerSalarie(w http.ResponseWriter, r *http.Request) (id int, estResponsable bool, ok bool) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return 0, false, false
	}

	err = s.db.QueryRow(`
		SELECT s.est_responsable
		FROM salaries s
		JOIN utilisateurs u ON u.id = s.utilisateur_id
		JOIN roles r ON r.id = u.role_id
		WHERE s.utilisateur_id = $1 AND r.code = $2`,
		utilisateurID, roleSalarie,
	).Scan(&estResponsable)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusForbidden, "réservé aux salariés")
		return 0, false, false
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return 0, false, false
	}

	return utilisateurID, estResponsable, true
}

// exigerSalarieOuAdmin ouvre une route aux salariés et aux administrateurs ; elle sert à la
// gestion des formations, ateliers et événements.
//
// Un administrateur passe toujours, sans ligne dans la table salaries, et reçoit estResponsable
// à true : il peut modifier ou supprimer toutes les offres. Les autres comptes passent par
// [Serveur.exigerSalarie], qui écrit l'erreur (401 ou 403) et donne estResponsable selon
// salaries.est_responsable.
func (s *Serveur) exigerSalarieOuAdmin(w http.ResponseWriter, r *http.Request) (id int, estResponsable bool, ok bool) {
	utilisateurID, role := s.roleConnecte(r)
	if role == roleAdministrateur {
		return utilisateurID, true, true
	}
	return s.exigerSalarie(w, r)
}

// exigerPremium réserve une route aux professionnels abonnés Premium
// (utilisateurs.abonnement vaut [abonnementPremium]) ; les administrateurs passent sans abonnement.
//
// Si le booléen vaut false, l'erreur est déjà écrite : 401 sans session valide, 403 « accès refusé »
// pour un autre rôle, 403 « réservé aux abonnés Premium » pour un professionnel freemium.
func (s *Serveur) exigerPremium(w http.ResponseWriter, r *http.Request) (int, bool) {
	utilisateurID, ok := s.exigerRole(w, r, roleProfessionnel, roleAdministrateur)
	if !ok {
		return 0, false
	}

	var role, abonnement string
	err := s.db.QueryRow(
		"SELECT r.code, u.abonnement FROM utilisateurs u JOIN roles r ON r.id = u.role_id WHERE u.id = $1",
		utilisateurID,
	).Scan(&role, &abonnement)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return 0, false
	}

	if role == roleProfessionnel && abonnement != abonnementPremium {
		envoyerErreur(w, http.StatusForbidden, "réservé aux abonnés Premium")
		return 0, false
	}
	return utilisateurID, true
}

// roleConnecte renvoie l'identifiant et le code du rôle de l'utilisateur connecté,
// ou 0 et une chaîne vide s'il n'y a pas de session valide.
//
// Contrairement à [Serveur.exigerRole], il n'écrit aucune erreur : il sert aux routes publiques
// dont la réponse dépend de la personne connectée (par exemple les listes d'offres, qui montrent
// aussi les brouillons aux salariés et aux administrateurs).
func (s *Serveur) roleConnecte(r *http.Request) (int, string) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		return 0, ""
	}
	var role string
	err = s.db.QueryRow(
		"SELECT r.code FROM utilisateurs u JOIN roles r ON r.id = u.role_id WHERE u.id = $1", utilisateurID,
	).Scan(&role)
	if err != nil {
		return 0, ""
	}
	return utilisateurID, role
}
