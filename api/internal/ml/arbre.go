// Package ml applique, dans l'API Go, l'arbre de décision entraîné hors ligne avec
// scikit-learn (scripts Python du dossier sciences/) pour prédire la prochaine
// demande probable d'un acteur : achat d'annonce, atelier, dépôt, événement,
// formation ou abonnement premium.
//
// L'arbre est exporté dans le fichier arbre.json, intégré au binaire à la
// compilation. Le modèle est chargé une seule fois au démarrage avec [Charger],
// puis [Modele.Predire] parcourt l'arbre pour un acteur et renvoie la classe
// retenue, les probabilités de toutes les classes et le chemin de décision suivi.
package ml

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// arbreJSON contient le modèle exporté par le script d'entraînement, intégré au
// binaire par la directive go:embed : l'API n'a besoin d'aucun fichier externe.
//
//go:embed arbre.json
var arbreJSON []byte

// Valeurs utilisées par la règle métier de [Modele.Predire] : un particulier ne
// peut pas souscrire l'abonnement premium, réservé aux professionnels.
const (
	classePremium   = "premium"
	roleParticulier = "particulier"
)

// Variables regroupe les 16 caractéristiques d'un acteur données au modèle,
// calculées par la base (vue vue_variables_acteurs). Les étiquettes JSON
// reprennent les noms de colonnes utilisés à l'entraînement, ce qui permet de
// retrouver chaque variable à partir du nom écrit dans arbre.json.
//
// Premium vaut 1 si l'acteur a un abonnement premium, 0 sinon.
// JoursDepuisDerniereDemande est le nombre de jours écoulés depuis la dernière
// demande de l'acteur, et DerniereDemande le type de cette demande (« aucune »
// s'il n'en a jamais fait).
type Variables struct {
	Role                       string  `json:"role"`
	Premium                    int     `json:"premium"`
	AncienneteJours            int     `json:"anciennete_jours"`
	UpcyclingScore             int     `json:"upcycling_score"`
	NbAnnonces                 int     `json:"nb_annonces"`
	NbAnnoncesVente            int     `json:"nb_annonces_vente"`
	NbFormations               int     `json:"nb_formations"`
	NbAteliers                 int     `json:"nb_ateliers"`
	NbEvenements               int     `json:"nb_evenements"`
	NbDepots                   int     `json:"nb_depots"`
	NbAchatsAnnonces           int     `json:"nb_achats_annonces"`
	MontantDepense             float64 `json:"montant_depense"`
	JoursDepuisDerniereDemande int     `json:"jours_depuis_derniere_demande"`
	DerniereDemande            string  `json:"derniere_demande"`
	CategoriePreferee          string  `json:"categorie_preferee"`
	SitePrincipal              string  `json:"site_principal"`
}

// numerique renvoie la valeur de la variable numérique dont le nom JSON est nom,
// convertie en float64 comme dans les données d'entraînement. Un nom inconnu
// renvoie une erreur, ce qui sert aussi à valider le modèle au chargement.
func (v Variables) numerique(nom string) (float64, error) {
	switch nom {
	case "premium":
		return float64(v.Premium), nil
	case "anciennete_jours":
		return float64(v.AncienneteJours), nil
	case "upcycling_score":
		return float64(v.UpcyclingScore), nil
	case "nb_annonces":
		return float64(v.NbAnnonces), nil
	case "nb_annonces_vente":
		return float64(v.NbAnnoncesVente), nil
	case "nb_formations":
		return float64(v.NbFormations), nil
	case "nb_ateliers":
		return float64(v.NbAteliers), nil
	case "nb_evenements":
		return float64(v.NbEvenements), nil
	case "nb_depots":
		return float64(v.NbDepots), nil
	case "nb_achats_annonces":
		return float64(v.NbAchatsAnnonces), nil
	case "montant_depense":
		return v.MontantDepense, nil
	case "jours_depuis_derniere_demande":
		return float64(v.JoursDepuisDerniereDemande), nil
	}
	return 0, fmt.Errorf("variable numérique inconnue : %s", nom)
}

// texte renvoie la valeur de la variable catégorielle (texte) dont le nom JSON
// est nom, ou une erreur si ce nom ne correspond à aucune variable texte.
func (v Variables) texte(nom string) (string, error) {
	switch nom {
	case "role":
		return v.Role, nil
	case "derniere_demande":
		return v.DerniereDemande, nil
	case "categorie_preferee":
		return v.CategoriePreferee, nil
	case "site_principal":
		return v.SitePrincipal, nil
	}
	return "", fmt.Errorf("variable texte inconnue : %s", nom)
}

// Encodage décrit, tel qu'exporté par le script d'entraînement, comment les
// variables ont été transformées en colonnes numériques :
//   - Numeriques liste les variables reprises telles quelles ;
//   - Parts liste les compteurs (nb_formations, nb_ateliers…) dont la part dans
//     le total des demandes forme une colonne « part_… » ;
//   - Categorielles associe chaque variable texte à ses valeurs possibles :
//     chaque valeur devient une colonne indicatrice « variable=valeur » qui vaut
//     1 ou 0 (encodage dit « one-hot »).
type Encodage struct {
	Numeriques    []string            `json:"numeriques"`
	Parts         []string            `json:"parts"`
	Categorielles map[string][]string `json:"categorielles"`
}

// Noeud est un nœud de l'arbre de décision, repéré par sa position dans
// [Modele.Noeuds] (la racine est en position 0).
//
// Un nœud interne compare la colonne Variable du vecteur encodé au Seuil : on
// descend vers Gauche si la valeur est inférieure ou égale au seuil, vers Droite
// sinon. Une feuille ne porte que Probabilites (une par classe, dans l'ordre de
// [Modele.Classes]) et Effectif, le nombre d'exemples d'entraînement arrivés dans
// cette feuille.
type Noeud struct {
	Variable     int       `json:"variable"`
	Seuil        float64   `json:"seuil"`
	Gauche       int       `json:"gauche"`
	Droite       int       `json:"droite"`
	Probabilites []float64 `json:"probabilites"`
	Effectif     int       `json:"effectif"`
}

// estFeuille indique si le nœud est une feuille, c'est-à-dire s'il porte des
// probabilités.
func (n Noeud) estFeuille() bool {
	return n.Probabilites != nil
}

// genreColonne indique comment calculer une colonne du vecteur d'entrée.
type genreColonne int

// Genres de colonnes : valeur numérique reprise telle quelle, part d'un compteur
// dans le total des demandes, ou indicateur 0/1 d'une valeur catégorielle.
const (
	colonneNumerique genreColonne = iota
	colonnePart
	colonneIndicateur
)

// colonne est la recette de calcul d'une colonne du vecteur d'entrée, préparée
// une fois pour toutes au chargement du modèle. Le champ valeur n'est utilisé
// que pour un indicateur : c'est la valeur catégorielle qui donne 1.
type colonne struct {
	genre    genreColonne
	variable string
	valeur   string
}

// Modele est l'arbre de décision chargé depuis arbre.json, avec ses
// métadonnées d'entraînement (exactitude et F1 macro mesurés sur le jeu de test,
// profondeur de l'arbre) affichées dans le reporting.
//
// Colonnes donne, dans l'ordre attendu par l'arbre, le nom de chaque colonne du
// vecteur d'entrée. Le champ non exporté plan contient la recette de calcul de
// chaque colonne, déduite de Colonnes par la méthode preparer ; il n'est pas lu
// depuis le JSON.
type Modele struct {
	Version        string   `json:"version"`
	ExactitudeTest float64  `json:"exactitude_test"`
	F1MacroTest    float64  `json:"f1_macro_test"`
	Profondeur     int      `json:"profondeur"`
	Classes        []string `json:"classes"`
	Encodage       Encodage `json:"encodage"`
	Colonnes       []string `json:"colonnes"`
	Noeuds         []Noeud  `json:"noeuds"`
	plan           []colonne
}

// ProbabiliteClasse associe une classe à sa probabilité dans la feuille atteinte.
type ProbabiliteClasse struct {
	Classe      string  `json:"classe"`
	Probabilite float64 `json:"probabilite"`
}

// Etape décrit une comparaison faite lors du parcours de l'arbre, pour pouvoir
// expliquer la prédiction : la colonne testée, le seuil, la valeur de l'acteur et
// le sens choisi (InferieurOuEgal vrai quand on est parti à gauche).
type Etape struct {
	Colonne         string  `json:"colonne"`
	Seuil           float64 `json:"seuil"`
	Valeur          float64 `json:"valeur"`
	InferieurOuEgal bool    `json:"inferieur_ou_egal"`
}

// Prediction est le résultat de [Modele.Predire] pour un acteur : la classe
// retenue, les probabilités de toutes les classes triées de la plus forte à la
// plus faible, l'effectif de la feuille atteinte et le chemin de décision.
type Prediction struct {
	Classe       string              `json:"classe"`
	Probabilites []ProbabiliteClasse `json:"probabilites"`
	Effectif     int                 `json:"effectif"`
	Chemin       []Etape             `json:"chemin"`
}

// Charger lit et valide le modèle intégré au binaire (arbre.json).
func Charger() (*Modele, error) {
	return ChargerDepuis(arbreJSON)
}

// ChargerDepuis lit un modèle au format JSON et le valide avec
// la méthode preparer. Elle est séparée de [Charger] pour que les tests puissent
// fournir des modèles volontairement incorrects.
func ChargerDepuis(donnees []byte) (*Modele, error) {
	var m Modele
	if err := json.Unmarshal(donnees, &m); err != nil {
		return nil, fmt.Errorf("modèle illisible : %w", err)
	}
	if err := m.preparer(); err != nil {
		return nil, fmt.Errorf("modèle invalide : %w", err)
	}
	return &m, nil
}

// preparer vérifie la cohérence du modèle et construit le plan de calcul des
// colonnes, pour qu'une erreur d'export soit détectée au démarrage de l'API et
// non au moment d'une prédiction.
//
// Elle contrôle que le nombre de colonnes correspond à l'encodage, que chaque
// colonne renvoie à une variable connue de [Variables], que chaque feuille a une
// probabilité par classe et que chaque nœud interne désigne une colonne existante
// et des enfants placés après lui dans la liste. Cette dernière règle garantit que
// le parcours de l'arbre se termine toujours sur une feuille.
func (m *Modele) preparer() error {
	if len(m.Classes) == 0 || len(m.Noeuds) == 0 {
		return fmt.Errorf("classes ou nœuds absents")
	}

	var vide Variables
	attendues := len(m.Encodage.Numeriques) + len(m.Encodage.Parts)
	for _, valeurs := range m.Encodage.Categorielles {
		attendues += len(valeurs)
	}
	if attendues != len(m.Colonnes) {
		return fmt.Errorf("%d colonnes annoncées par l'encodage, %d dans la liste", attendues, len(m.Colonnes))
	}

	m.plan = make([]colonne, len(m.Colonnes))
	for i, nom := range m.Colonnes {
		switch {
		case strings.Contains(nom, "="):
			variable, valeur, _ := strings.Cut(nom, "=")
			if _, err := vide.texte(variable); err != nil {
				return err
			}
			m.plan[i] = colonne{genre: colonneIndicateur, variable: variable, valeur: valeur}
		case strings.HasPrefix(nom, "part_"):
			compteur := "nb_" + strings.TrimPrefix(nom, "part_")
			if !slices.Contains(m.Encodage.Parts, compteur) {
				return fmt.Errorf("colonne %s : compteur %s absent de l'encodage", nom, compteur)
			}
			m.plan[i] = colonne{genre: colonnePart, variable: compteur}
		default:
			if _, err := vide.numerique(nom); err != nil {
				return err
			}
			m.plan[i] = colonne{genre: colonneNumerique, variable: nom}
		}
	}
	for _, compteur := range m.Encodage.Parts {
		if _, err := vide.numerique(compteur); err != nil {
			return err
		}
	}

	for i, n := range m.Noeuds {
		if n.estFeuille() {
			if len(n.Probabilites) != len(m.Classes) {
				return fmt.Errorf("feuille %d : %d probabilités pour %d classes", i, len(n.Probabilites), len(m.Classes))
			}
			continue
		}
		if n.Variable < 0 || n.Variable >= len(m.Colonnes) {
			return fmt.Errorf("nœud %d : colonne %d inexistante", i, n.Variable)
		}
		if n.Gauche <= i || n.Gauche >= len(m.Noeuds) || n.Droite <= i || n.Droite >= len(m.Noeuds) {
			return fmt.Errorf("nœud %d : enfants %d et %d invalides", i, n.Gauche, n.Droite)
		}
	}
	return nil
}

// Encoder transforme les variables d'un acteur en vecteur de nombres, dans
// l'ordre de [Modele.Colonnes], exactement comme l'a fait le script d'entraînement.
//
// Une colonne « part_… » vaut le compteur divisé par le total des compteurs de
// [Encodage.Parts] (0 si l'acteur n'a aucune demande) ; une colonne
// « variable=valeur » vaut 1 si la variable a cette valeur, 0 sinon. Les erreurs
// de recherche de variable sont ignorées car la méthode preparer a déjà vérifié
// tous les noms.
func (m *Modele) Encoder(v Variables) []float64 {
	total := 0.0
	for _, compteur := range m.Encodage.Parts {
		valeur, _ := v.numerique(compteur)
		total += valeur
	}

	vecteur := make([]float64, len(m.plan))
	for i, c := range m.plan {
		switch c.genre {
		case colonneNumerique:
			vecteur[i], _ = v.numerique(c.variable)
		case colonnePart:
			if total > 0 {
				valeur, _ := v.numerique(c.variable)
				vecteur[i] = valeur / total
			}
		case colonneIndicateur:
			if texte, _ := v.texte(c.variable); texte == c.valeur {
				vecteur[i] = 1
			}
		}
	}
	return vecteur
}

// Predire parcourt l'arbre depuis la racine jusqu'à une feuille en notant chaque
// comparaison, puis renvoie la classe la plus probable de cette feuille.
//
// Règle métier : la classe premium n'est jamais retenue pour un particulier, qui
// ne peut pas souscrire cet abonnement ; c'est alors la classe suivante la plus
// probable qui est choisie. Sa probabilité reste néanmoins affichée dans la liste.
func (m *Modele) Predire(v Variables) Prediction {
	vecteur := m.Encoder(v)
	chemin := make([]Etape, 0, m.Profondeur)
	noeud := m.Noeuds[0]
	for !noeud.estFeuille() {
		valeur := vecteur[noeud.Variable]
		aGauche := valeur <= noeud.Seuil
		chemin = append(chemin, Etape{
			Colonne:         m.Colonnes[noeud.Variable],
			Seuil:           noeud.Seuil,
			Valeur:          valeur,
			InferieurOuEgal: aGauche,
		})
		if aGauche {
			noeud = m.Noeuds[noeud.Gauche]
		} else {
			noeud = m.Noeuds[noeud.Droite]
		}
	}

	// Choix de la classe sur les probabilités dans l'ordre d'origine des classes,
	// avant le tri destiné à l'affichage.
	probabilites := make([]ProbabiliteClasse, len(m.Classes))
	meilleure := -1
	for i, classe := range m.Classes {
		probabilites[i] = ProbabiliteClasse{Classe: classe, Probabilite: noeud.Probabilites[i]}
		interdite := classe == classePremium && v.Role == roleParticulier
		if !interdite && (meilleure < 0 || noeud.Probabilites[i] > noeud.Probabilites[meilleure]) {
			meilleure = i
		}
	}
	sort.SliceStable(probabilites, func(a, b int) bool {
		return probabilites[a].Probabilite > probabilites[b].Probabilite
	})

	return Prediction{
		Classe:       m.Classes[meilleure],
		Probabilites: probabilites,
		Effectif:     noeud.Effectif,
		Chemin:       chemin,
	}
}
