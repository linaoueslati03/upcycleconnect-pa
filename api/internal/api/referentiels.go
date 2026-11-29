package api

import "net/http"

// Categorie représente une catégorie de matériau (bois, métal, textile…) de la
// table categories_materiaux. Le facteur d'impact Co2EviteParKg et sa source
// sont facultatifs (nil tant que l'administrateur ne les a pas saisis) et servent
// au calcul du CO2 évité.
type Categorie struct {
	ID      int    `json:"id"`
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Actif   bool   `json:"actif"`
	// Facteur d'impact : kg de CO2e évités par kg réemployé, avec sa source
	Co2EviteParKg *float64 `json:"co2_evite_par_kg"`
	SourceFacteur *string  `json:"source_facteur"`
}

// Conteneur représente un conteneur de dépôt d'objets, avec son site et son
// statut.
type Conteneur struct {
	ID     int    `json:"id"`
	Site   string `json:"site"`
	Statut string `json:"statut"`
}

// Langue représente une langue proposée dans le site (table langues).
type Langue struct {
	ID      int    `json:"id"`
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
}

// gererListeCategories traite GET /api/categories : elle renvoie toutes les
// catégories de matériaux, actives ou non, triées par libellé. La route est
// publique (aucune connexion exigée) car les formulaires d'annonce et de dépôt
// en ont besoin.
func (s *Serveur) gererListeCategories(w http.ResponseWriter, r *http.Request) {
	lignes, err := s.db.Query("SELECT id, code, libelle, actif, co2_evite_par_kg, source_facteur FROM categories_materiaux ORDER BY libelle")
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	categories := make([]Categorie, 0)
	for lignes.Next() {
		var c Categorie
		if err := lignes.Scan(&c.ID, &c.Code, &c.Libelle, &c.Actif, &c.Co2EviteParKg, &c.SourceFacteur); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		categories = append(categories, c)
	}

	envoyerJSON(w, http.StatusOK, categories)
}

// gererListeConteneurs traite GET /api/conteneurs : elle renvoie tous les
// conteneurs, triés par site, quel que soit leur statut. La route est publique.
func (s *Serveur) gererListeConteneurs(w http.ResponseWriter, r *http.Request) {
	lignes, err := s.db.Query("SELECT id, site, statut FROM conteneurs ORDER BY site")
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	conteneurs := make([]Conteneur, 0)
	for lignes.Next() {
		var c Conteneur
		if err := lignes.Scan(&c.ID, &c.Site, &c.Statut); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		conteneurs = append(conteneurs, c)
	}

	envoyerJSON(w, http.StatusOK, conteneurs)
}

// gererListeLangues traite GET /api/langues : elle renvoie les langues actives,
// triées par libellé, pour le sélecteur de langue. La route est publique.
func (s *Serveur) gererListeLangues(w http.ResponseWriter, r *http.Request) {
	lignes, err := s.db.Query("SELECT id, code, libelle FROM langues WHERE actif ORDER BY libelle")
	if err != nil {
		envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
		return
	}
	defer lignes.Close()

	langues := make([]Langue, 0)
	for lignes.Next() {
		var l Langue
		if err := lignes.Scan(&l.ID, &l.Code, &l.Libelle); err != nil {
			envoyerErreur(w, http.StatusInternalServerError, "erreur serveur")
			return
		}
		langues = append(langues, l)
	}

	envoyerJSON(w, http.StatusOK, langues)
}
