// Api démarre l'API REST d'UpcycleConnect sur le port 8081.
//
// Au démarrage, elle se connecte à PostgreSQL, charge le modèle de prédiction
// (arbre de décision du module Sciences) puis sert les routes déclarées dans
// [api.Serveur.Routes], entourées des middlewares CORS et de gestion des erreurs.
// Elle s'arrête si la base ou le modèle sont inutilisables.
//
// La connexion à la base est configurée par les variables d'environnement
// DB_HOST, DB_PORT, DB_USER, DB_PASSWORD et DB_NAME.
package main

import (
	"log"
	"net/http"

	"github.com/linaoueslati03/upcycleconnect-pa/api/internal/api"
	"github.com/linaoueslati03/upcycleconnect-pa/api/internal/database"
	"github.com/linaoueslati03/upcycleconnect-pa/api/internal/middleware"
	"github.com/linaoueslati03/upcycleconnect-pa/api/internal/ml"
)

func main() {
	db, err := database.Connecter()
	if err != nil {
		log.Fatalf("connexion base de données impossible : %v", err)
	}
	defer db.Close()
	log.Println("connexion à la base de données réussie")

	modele, err := ml.Charger()
	if err != nil {
		log.Fatalf("modèle de prédiction inutilisable : %v", err)
	}
	log.Printf("modèle de prédiction chargé (version %s)", modele.Version)

	serveur := api.NouveauServeur(db, modele)

	// Fin du Premium et des campagnes dont le mois payé est écoulé, vérifiée toutes les heures.
	serveur.DemarrerExpirations()

	// Chaque requête traverse CORS, puis la gestion des erreurs, avant d'atteindre sa route.
	log.Println("API démarrée sur http://localhost:8081")
	if err := http.ListenAndServe(":8081", middleware.CORS(middleware.Erreurs(serveur.Routes()))); err != nil {
		log.Fatal(err)
	}
}
