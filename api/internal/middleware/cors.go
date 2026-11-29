// Package middleware regroupe les intermédiaires HTTP qui enveloppent l'aiguilleur
// de l'API : l'autorisation des appels venant d'une autre origine (CORS) et la
// transformation des erreurs (route inconnue, panique) en réponses JSON.
package middleware

import "net/http"

// CORS ajoute à chaque réponse les en-têtes qui autorisent le front, servi sur
// une autre origine que l'API, à l'appeler avec les méthodes GET, POST, PUT et
// DELETE et les en-têtes Content-Type et Authorization.
//
// Les requêtes de pré-vérification OPTIONS envoyées par le navigateur reçoivent
// directement une réponse 204 sans passer par la route demandée.
//
// Toutes les origines sont acceptées (« * ») : c'est pratique en développement,
// mais à restreindre à l'adresse du front en production.
func CORS(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		suivant.ServeHTTP(w, r)
	})
}
