package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/lib/pq"
)

// langueParDefaut est la langue de référence du site : elle ne peut être ni désactivée ni
// supprimée, et son fichier fr.json sert de modèle pour vérifier les traductions importées.
const langueParDefaut = "fr"

// formatCodeLangue accepte un code de deux lettres minuscules, éventuellement suivi d'une variante
// régionale (par exemple es ou pt-br).
var formatCodeLangue = regexp.MustCompile(`^[a-z]{2}(-[a-z]{2})?$`)

// LangueAdmin est une langue telle qu'affichée dans le back-office, avec le nombre d'utilisateurs
// qui l'ont choisie.
type LangueAdmin struct {
	ID             int    `json:"id"`
	Code           string `json:"code"`
	Libelle        string `json:"libelle"`
	Actif          bool   `json:"actif"`
	NbUtilisateurs int    `json:"nb_utilisateurs"`
}

// LangueEntree est le corps JSON de la création et de la modification d'une langue. Actif est un
// pointeur pour distinguer un champ absent d'un champ à false.
type LangueEntree struct {
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Actif   *bool  `json:"actif"`
}

// gererListeLanguesAdmin traite GET /api/admin/langues, réservé aux administrateurs : toutes
// les langues, actives ou non, triées par nom.
func (s *Serveur) gererListeLanguesAdmin(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	lignes, err := s.db.Query(`
		SELECT l.id, l.code, l.libelle, l.actif, COUNT(u.id)
		FROM langues l
		LEFT JOIN utilisateurs u ON u.langue_preferee_id = l.id
		GROUP BY l.id
		ORDER BY l.libelle`)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	langues := make([]LangueAdmin, 0)
	for lignes.Next() {
		var l LangueAdmin
		if err := lignes.Scan(&l.ID, &l.Code, &l.Libelle, &l.Actif, &l.NbUtilisateurs); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		langues = append(langues, l)
	}

	envoyerJSON(w, http.StatusOK, langues)
}

// gererCreationLangue traite POST /api/admin/langues, réservé aux administrateurs.
//
// La langue est créée désactivée, le temps d'importer son fichier de traduction. Il renvoie 400
// si le code ou le nom est invalide, 409 si le code existe déjà (violation d'unicité 23505
// de PostgreSQL), et 201 avec la langue créée.
func (s *Serveur) gererCreationLangue(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	var entree LangueEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	entree.Code = strings.ToLower(strings.TrimSpace(entree.Code))
	entree.Libelle = strings.TrimSpace(entree.Libelle)
	if !formatCodeLangue.MatchString(entree.Code) {
		envoyerErreur(w, http.StatusBadRequest, "code de langue invalide (deux lettres, par exemple es ou de)")
		return
	}
	if entree.Libelle == "" {
		envoyerErreur(w, http.StatusBadRequest, "nom de la langue obligatoire")
		return
	}

	l := LangueAdmin{Code: entree.Code, Libelle: entree.Libelle}
	err := s.db.QueryRow(
		"INSERT INTO langues (code, libelle, actif) VALUES ($1, $2, FALSE) RETURNING id, actif",
		entree.Code, entree.Libelle,
	).Scan(&l.ID, &l.Actif)
	var erreurPg *pq.Error
	if errors.As(err, &erreurPg) && erreurPg.Code == "23505" {
		envoyerErreur(w, http.StatusConflict, "cette langue existe déjà")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, l)
}

// gererModificationLangue traite PUT /api/admin/langues/{id}, réservé aux administrateurs :
// il change le nom et l'état actif d'une langue (le code n'est pas modifiable). Le nom et actif
// sont obligatoires ; la langue par défaut ne peut pas être désactivée (400) ; 404 si la langue
// n'existe pas.
func (s *Serveur) gererModificationLangue(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var entree LangueEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}
	entree.Libelle = strings.TrimSpace(entree.Libelle)
	if entree.Libelle == "" || entree.Actif == nil {
		envoyerErreur(w, http.StatusBadRequest, "nom et statut actif obligatoires")
		return
	}

	var l LangueAdmin
	err = s.db.QueryRow("SELECT id, code FROM langues WHERE id = $1", id).Scan(&l.ID, &l.Code)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "langue introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if l.Code == langueParDefaut && !*entree.Actif {
		envoyerErreur(w, http.StatusBadRequest, "la langue par défaut ne peut pas être désactivée")
		return
	}

	_, err = s.db.Exec("UPDATE langues SET libelle = $1, actif = $2 WHERE id = $3", entree.Libelle, *entree.Actif, id)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	l.Libelle = entree.Libelle
	l.Actif = *entree.Actif
	envoyerJSON(w, http.StatusOK, l)
}

// gererSuppressionLangue traite DELETE /api/admin/langues/{id}, réservé aux administrateurs.
//
// Suppression complète d'une langue : les utilisateurs qui l'avaient choisie repassent sur la langue
// par défaut et la ligne est supprimée (dans une même transaction), puis le fichier de traduction
// est effacé du dossier des traductions. La langue par défaut ne peut pas être supprimée (400).
// La réponse indique le nombre d'utilisateurs basculés et si le fichier a bien été effacé.
func (s *Serveur) gererSuppressionLangue(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	tx, err := s.db.Begin()
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer tx.Rollback()

	var code string
	err = tx.QueryRow("SELECT code FROM langues WHERE id = $1 FOR UPDATE", id).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "langue introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if code == langueParDefaut {
		envoyerErreur(w, http.StatusBadRequest, "la langue par défaut ne peut pas être supprimée")
		return
	}

	resultat, err := tx.Exec(`
		UPDATE utilisateurs SET langue_preferee_id = (SELECT id FROM langues WHERE code = $1)
		WHERE langue_preferee_id = $2`,
		langueParDefaut, id,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	bascules, _ := resultat.RowsAffected()

	if _, err := tx.Exec("DELETE FROM langues WHERE id = $1", id); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if err := tx.Commit(); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	fichierSupprime := true
	if err := os.Remove(filepath.Join(dossierTraductions(), code+".json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		fichierSupprime = false
	}

	envoyerJSON(w, http.StatusOK, map[string]any{
		"langue":                code,
		"utilisateurs_bascules": bascules,
		"fichier_supprime":      fichierSupprime,
	})
}

// LanguePrefereeEntree est le corps JSON de PUT /api/moi/langue.
type LanguePrefereeEntree struct {
	Code string `json:"code"`
}

// gererChangementLanguePreferee traite PUT /api/moi/langue : tout utilisateur connecté choisit
// sa langue, même avant le changement obligatoire de son mot de passe. Seule une langue active
// est acceptée (400 sinon).
func (s *Serveur) gererChangementLanguePreferee(w http.ResponseWriter, r *http.Request) {
	utilisateurID, err := s.utilisateurConnecte(r)
	if err != nil {
		envoyerErreur(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var entree LanguePrefereeEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return
	}

	resultat, err := s.db.Exec(`
		UPDATE utilisateurs SET langue_preferee_id = l.id
		FROM langues l
		WHERE utilisateurs.id = $1 AND l.code = $2 AND l.actif`,
		utilisateurID, entree.Code,
	)
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusBadRequest, "langue inconnue ou désactivée")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]string{"langue": entree.Code})
}

// tailleMaximaleTraduction limite la taille d'un fichier de traduction importé (1 Mio).
const tailleMaximaleTraduction = 1 << 20

// dossierTraductions renvoie le dossier des fichiers de traduction lus par le front : la variable
// d'environnement DOSSIER_TRADUCTIONS si elle est définie, sinon ../front/assets/locales,
// relatif au dossier depuis lequel l'API est lancée.
func dossierTraductions() string {
	if dossier := os.Getenv("DOSSIER_TRADUCTIONS"); dossier != "" {
		return dossier
	}
	return filepath.Join("..", "front", "assets", "locales")
}

// listerCles ajoute à cles toutes les clés d'un fichier de traduction, aplaties avec des points
// (par exemple accueil.titre). Il renvoie false si une valeur n'est ni un objet ni un texte
// (tableau, nombre…), ce qui rend le fichier invalide.
func listerCles(prefixe string, valeur any, cles map[string]bool) bool {
	switch contenu := valeur.(type) {
	case map[string]any:
		for cle, enfant := range contenu {
			if !listerCles(prefixe+cle+".", enfant, cles) {
				return false
			}
		}
		return true
	case string:
		cles[strings.TrimSuffix(prefixe, ".")] = true
		return true
	default:
		return false
	}
}

// lireClesFichier lit un fichier de traduction JSON et renvoie l'ensemble de ses clés aplaties.
func lireClesFichier(chemin string) (map[string]bool, error) {
	contenu, err := os.ReadFile(chemin)
	if err != nil {
		return nil, err
	}
	var traductions map[string]any
	if err := json.Unmarshal(contenu, &traductions); err != nil {
		return nil, err
	}
	cles := make(map[string]bool)
	listerCles("", traductions, cles)
	return cles, nil
}

// gererImportTraduction traite PUT /api/admin/langues/{id}/traduction, réservé aux administrateurs :
// le corps de la requête est le fichier JSON de traduction de la langue.
//
// Le fichier français de référence ne peut pas être remplacé ainsi. Toutes les clés de fr.json
// doivent être présentes et chaque valeur doit être un texte ; sinon la réponse est 400 avec
// quelques clés manquantes en exemple. Le fichier est écrit dans un fichier temporaire puis renommé,
// pour que le front ne lise jamais un fichier à moitié écrit. Importer un fichier n'active pas
// la langue.
func (s *Serveur) gererImportTraduction(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	var code string
	err = s.db.QueryRow("SELECT code FROM langues WHERE id = $1", id).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		envoyerErreur(w, http.StatusNotFound, "langue introuvable")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if code == langueParDefaut {
		envoyerErreur(w, http.StatusBadRequest, "le fichier de référence français ne peut pas être remplacé depuis l'interface")
		return
	}

	var traductions map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, tailleMaximaleTraduction)).Decode(&traductions); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "fichier invalide : ce n'est pas un fichier JSON de traduction")
		return
	}
	clesImportees := make(map[string]bool)
	if !listerCles("", traductions, clesImportees) {
		envoyerErreur(w, http.StatusBadRequest, "fichier invalide : chaque traduction doit être un texte")
		return
	}

	clesReference, err := lireClesFichier(filepath.Join(dossierTraductions(), langueParDefaut+".json"))
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "fichier de référence introuvable")
		return
	}
	manquantes := make([]string, 0)
	for cle := range clesReference {
		if !clesImportees[cle] {
			manquantes = append(manquantes, cle)
		}
	}
	if len(manquantes) > 0 {
		slices.Sort(manquantes)
		exemples := manquantes[:min(len(manquantes), 5)]
		envoyerErreur(w, http.StatusBadRequest, fmt.Sprintf("%d texte(s) non traduit(s), par exemple : %s",
			len(manquantes), strings.Join(exemples, ", ")))
		return
	}

	contenu, err := json.MarshalIndent(traductions, "", "    ")
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	chemin := filepath.Join(dossierTraductions(), code+".json")
	temporaire := chemin + ".tmp"
	if err := os.WriteFile(temporaire, append(contenu, '\n'), 0644); err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "impossible d'enregistrer le fichier de traduction")
		return
	}
	if err := os.Rename(temporaire, chemin); err != nil {
		os.Remove(temporaire)
		envoyerErreur(w, http.StatusInternalServerError, "impossible d'enregistrer le fichier de traduction")
		return
	}

	envoyerJSON(w, http.StatusOK, map[string]any{"langue": code, "textes": len(clesImportees)})
}
