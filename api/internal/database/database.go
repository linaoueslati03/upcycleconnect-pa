// Package database ouvre la connexion à la base PostgreSQL d'UpcycleConnect.
//
// Les paramètres de connexion sont lus dans les variables d'environnement
// DB_HOST, DB_PORT, DB_USER, DB_PASSWORD et DB_NAME, avec des valeurs par défaut
// adaptées au poste de développement.
package database

import (
	"database/sql"
	"fmt"
	"os"

	// Le pilote PostgreSQL s'enregistre auprès de database/sql sous le nom
	// "postgres" ; il n'est jamais appelé directement.
	_ "github.com/lib/pq"
)

// Connecter ouvre la connexion à la base et vérifie qu'elle répond (Ping) avant
// de la renvoyer, pour que l'API échoue dès le démarrage si la base est
// injoignable. En cas d'échec du Ping, la connexion est refermée.
//
// Le chiffrement SSL est désactivé (sslmode=disable) : la connexion n'est pas
// chiffrée, ce qui suppose que la base ne soit joignable que sur un réseau de
// confiance.
func Connecter() (*sql.DB, error) {
	chaineConnexion := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		variable("DB_HOST", "localhost"),
		variable("DB_PORT", "5433"),
		variable("DB_USER", "postgres"),
		variable("DB_PASSWORD", "postgres"),
		variable("DB_NAME", "upcycleconnect"),
	)

	db, err := sql.Open("postgres", chaineConnexion)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// variable renvoie la valeur de la variable d'environnement cle, ou
// valeurParDefaut si elle est absente ou vide.
func variable(cle, valeurParDefaut string) string {
	if valeur := os.Getenv(cle); valeur != "" {
		return valeur
	}
	return valeurParDefaut
}
