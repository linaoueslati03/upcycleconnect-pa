package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/lib/pq"
)

// Noms des deux tables de catégories gérées par l'administrateur. Ils sont
// concaténés dans les requêtes SQL : seules ces constantes, jamais une valeur
// envoyée par le client, doivent être passées comme nom de table.
const (
	tableCategoriesPrestations = "categories_prestations"
	tableCategoriesMateriaux   = "categories_materiaux"
)

// accents remplace les lettres accentuées par leur équivalent sans accent pour
// fabriquer le code d'une catégorie.
var accents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ÿ", "y", "œ", "oe", "æ", "ae",
)

// caracteresNonAutorises repère toute suite de caractères autres que des
// minuscules non accentuées et des chiffres.
var caracteresNonAutorises = regexp.MustCompile(`[^a-z0-9]+`)

// CategoriePrestation représente une catégorie de prestation (table
// categories_prestations).
type CategoriePrestation struct {
	ID      int    `json:"id"`
	Libelle string `json:"libelle"`
	Actif   bool   `json:"actif"`
}

// CategorieEntree est le corps attendu à la création et à la modification d'une
// catégorie. Actif est un pointeur pour distinguer un champ absent (nil) de la
// valeur false ; il est obligatoire en modification.
type CategorieEntree struct {
	Libelle string `json:"libelle"`
	Actif   *bool  `json:"actif"`
}

// codeDepuisLibelle fabrique le code technique d'une catégorie de matériau à
// partir de son libellé : minuscules sans accents, chaque suite d'autres
// caractères remplacée par « _ », sans « _ » au début ni à la fin (par exemple
// « Métal & alu » donne « metal_alu »).
func codeDepuisLibelle(libelle string) string {
	code := accents.Replace(strings.ToLower(libelle))
	return strings.Trim(caracteresNonAutorises.ReplaceAllString(code, "_"), "_")
}

// verifierCategorie vérifie qu'une catégorie choisie dans un formulaire
// (annonce, dépôt, prestation…) existe et est active. Elle renvoie son libellé,
// un message d'erreur destiné à l'utilisateur (vide si la catégorie est
// acceptée) et une éventuelle erreur technique.
//
// idActuel est la catégorie que l'élément modifié possède déjà (0 pour une
// création) : la garder reste permis même si elle a été désactivée depuis.
func (s *Serveur) verifierCategorie(table string, id, idActuel int) (string, string, error) {
	var libelle string
	var actif bool
	err := s.db.QueryRow("SELECT libelle, actif FROM "+table+" WHERE id = $1", id).Scan(&libelle, &actif)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "catégorie inconnue", nil
	}
	if err != nil {
		return "", "", err
	}
	if !actif && id != idActuel {
		return "", "cette catégorie est désactivée", nil
	}
	return libelle, "", nil
}

// lireCategorie décode et valide le corps d'une requête de catégorie : libellé
// non vide (espaces retirés) et, si actifObligatoire, champ actif présent. En
// cas d'erreur, elle répond 400 elle-même et renvoie false.
func lireCategorie(w http.ResponseWriter, r *http.Request, actifObligatoire bool) (CategorieEntree, bool) {
	var entree CategorieEntree
	if err := json.NewDecoder(r.Body).Decode(&entree); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "corps de requête JSON invalide")
		return entree, false
	}
	entree.Libelle = strings.TrimSpace(entree.Libelle)
	if entree.Libelle == "" {
		envoyerErreur(w, http.StatusBadRequest, "nom de la catégorie obligatoire")
		return entree, false
	}
	if actifObligatoire && entree.Actif == nil {
		envoyerErreur(w, http.StatusBadRequest, "statut actif obligatoire")
		return entree, false
	}
	return entree, true
}

// estDoublon indique si err est une violation de contrainte d'unicité de
// PostgreSQL (code 23505), par exemple une catégorie qui porte déjà ce nom.
func estDoublon(err error) bool {
	var erreurPg *pq.Error
	return errors.As(err, &erreurPg) && erreurPg.Code == "23505"
}

// gererListeCategoriesPrestations traite GET /api/admin/categories/prestations
// (administrateur) : elle renvoie toutes les catégories de prestations, actives
// ou non, triées par libellé.
func (s *Serveur) gererListeCategoriesPrestations(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	lignes, err := s.db.Query("SELECT id, libelle, actif FROM " + tableCategoriesPrestations + " ORDER BY libelle")
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	categories := make([]CategoriePrestation, 0)
	for lignes.Next() {
		var c CategoriePrestation
		if err := lignes.Scan(&c.ID, &c.Libelle, &c.Actif); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		categories = append(categories, c)
	}

	envoyerJSON(w, http.StatusOK, categories)
}

// gererCreationCategoriePrestation traite POST /api/admin/categories/prestations
// (administrateur) : elle crée une catégorie de prestation et répond 201, ou 409
// si une catégorie porte déjà ce nom.
func (s *Serveur) gererCreationCategoriePrestation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	entree, ok := lireCategorie(w, r, false)
	if !ok {
		return
	}

	c := CategoriePrestation{Libelle: entree.Libelle}
	err := s.db.QueryRow(
		"INSERT INTO "+tableCategoriesPrestations+" (libelle) VALUES ($1) RETURNING id, actif", entree.Libelle,
	).Scan(&c.ID, &c.Actif)
	if estDoublon(err) {
		envoyerErreur(w, http.StatusConflict, "cette catégorie existe déjà")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, c)
}

// gererCreationCategorieMateriau traite POST /api/admin/categories/materiaux
// (administrateur) : elle crée une catégorie de matériau dont le code est déduit
// du libellé par [codeDepuisLibelle]. Elle répond 201, 400 si le libellé ne
// contient aucune lettre ni chiffre, ou 409 en cas de doublon.
func (s *Serveur) gererCreationCategorieMateriau(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	entree, ok := lireCategorie(w, r, false)
	if !ok {
		return
	}
	code := codeDepuisLibelle(entree.Libelle)
	if code == "" {
		envoyerErreur(w, http.StatusBadRequest, "nom de la catégorie invalide")
		return
	}

	c := Categorie{Code: code, Libelle: entree.Libelle}
	err := s.db.QueryRow(
		"INSERT INTO "+tableCategoriesMateriaux+" (code, libelle) VALUES ($1, $2) RETURNING id, actif", code, entree.Libelle,
	).Scan(&c.ID, &c.Actif)
	if estDoublon(err) {
		envoyerErreur(w, http.StatusConflict, "cette catégorie existe déjà")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}

	envoyerJSON(w, http.StatusCreated, c)
}

// modifierCategorie contient le traitement commun aux deux routes de
// modification de catégorie (administrateur) : elle remplace le libellé et
// l'état actif de la catégorie {id} de la table donnée. Le code d'une catégorie
// de matériau n'est pas modifié. Elle répond 404 si la catégorie n'existe pas et
// 409 si le nouveau libellé est déjà pris.
func (s *Serveur) modifierCategorie(w http.ResponseWriter, r *http.Request, table string) {
	if _, ok := s.exigerRole(w, r, roleAdministrateur); !ok {
		return
	}

	id, err := idDepuisChemin(r)
	if err != nil {
		envoyerErreur(w, http.StatusBadRequest, "identifiant invalide")
		return
	}

	entree, ok := lireCategorie(w, r, true)
	if !ok {
		return
	}

	resultat, err := s.db.Exec("UPDATE "+table+" SET libelle = $1, actif = $2 WHERE id = $3", entree.Libelle, *entree.Actif, id)
	if estDoublon(err) {
		envoyerErreur(w, http.StatusConflict, "une autre catégorie porte déjà ce nom")
		return
	}
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	if lignes, _ := resultat.RowsAffected(); lignes == 0 {
		envoyerErreur(w, http.StatusNotFound, "catégorie introuvable")
		return
	}

	envoyerJSON(w, http.StatusOK, CategoriePrestation{ID: id, Libelle: entree.Libelle, Actif: *entree.Actif})
}

// gererModificationCategoriePrestation traite
// PUT /api/admin/categories/prestations/{id} : voir [Serveur.modifierCategorie].
func (s *Serveur) gererModificationCategoriePrestation(w http.ResponseWriter, r *http.Request) {
	s.modifierCategorie(w, r, tableCategoriesPrestations)
}

// gererModificationCategorieMateriau traite
// PUT /api/admin/categories/materiaux/{id} : voir [Serveur.modifierCategorie].
func (s *Serveur) gererModificationCategorieMateriau(w http.ResponseWriter, r *http.Request) {
	s.modifierCategorie(w, r, tableCategoriesMateriaux)
}
