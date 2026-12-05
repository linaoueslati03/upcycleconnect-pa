// Package middleware regroupe les intermédiaires HTTP qui enveloppent l'aiguilleur
// de l'API : l'autorisation des appels venant d'une autre origine (CORS) et la
// transformation des erreurs (route inconnue, panique) en réponses JSON.
package middleware

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// CORS ajoute à chaque réponse les en-têtes qui autorisent le front, servi sur
// une autre origine que l'API, à l'appeler avec les méthodes GET, POST, PUT et
// DELETE et les en-têtes Content-Type et Authorization.
//
// Seul le front d'UpcycleConnect est autorisé, pas n'importe quel site :
//   - une page servie par la même machine que l'API (même nom d'hôte, autre port) :
//     localhost:8082 en développement, l'adresse du serveur une fois déployé ;
//   - l'adresse donnée dans la variable d'environnement FRONTEND_URL.
//
// Pour une autre origine, l'en-tête n'est pas envoyé et le navigateur bloque la réponse.
// Les requêtes de pré-vérification OPTIONS reçoivent directement une réponse 204.
func CORS(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origine := r.Header.Get("Origin")
		if origineAutorisee(origine, r.Host) {
			w.Header().Set("Access-Control-Allow-Origin", origine)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		// La réponse dépend de l'origine : les caches ne doivent pas la resservir à une autre.
		w.Header().Add("Vary", "Origin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		suivant.ServeHTTP(w, r)
	})
}

// origineAutorisee indique si la page d'origine (ex. « http://localhost:8082 ») peut appeler
// l'API jointe à l'adresse hoteAPI (ex. « localhost:8081 »).
func origineAutorisee(origine, hoteAPI string) bool {
	if origine == "" {
		return false
	}
	if frontend := strings.TrimSuffix(os.Getenv("FRONTEND_URL"), "/"); frontend != "" && origine == frontend {
		return true
	}
	adresse, err := url.Parse(origine)
	if err != nil {
		return false
	}
	nomAPI, _, err := net.SplitHostPort(hoteAPI)
	if err != nil {
		nomAPI = hoteAPI // adresse sans port
	}
	return adresse.Hostname() == nomAPI
}
