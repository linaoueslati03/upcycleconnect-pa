package middleware

import (
	"encoding/json"
	"log"
	"net/http"
)

// reponseSurveillee enveloppe la réponse HTTP pour intercepter les erreurs 404
// et 405 produites par l'aiguilleur de la bibliothèque standard, qui les écrit
// en texte brut, et les remplacer par une erreur JSON.
type reponseSurveillee struct {
	http.ResponseWriter
	// remplacee indique que l'erreur JSON a déjà été écrite : le corps texte
	// prévu par l'aiguilleur doit alors être ignoré.
	remplacee bool
}

// WriteHeader remplace une réponse 404 ou 405 qui n'est pas déjà en JSON par une
// erreur JSON (« route introuvable » ou « méthode non autorisée pour cette
// route »). Les autres codes, et les 404 envoyés en JSON par les fonctions de
// l'API elles-mêmes, sont transmis sans changement.
func (rep *reponseSurveillee) WriteHeader(code int) {
	dejaJSON := rep.Header().Get("Content-Type") == "application/json"
	if !dejaJSON && (code == http.StatusNotFound || code == http.StatusMethodNotAllowed) {
		rep.remplacee = true
		message := "route introuvable"
		if code == http.StatusMethodNotAllowed {
			message = "méthode non autorisée pour cette route"
		}
		ecrireErreur(rep.ResponseWriter, code, message)
		return
	}
	rep.ResponseWriter.WriteHeader(code)
}

// Write écrit le corps de la réponse, sauf si une erreur JSON a remplacé la
// réponse d'origine : le texte est alors jeté, tout en signalant qu'il a été
// entièrement écrit pour ne pas provoquer d'erreur chez l'appelant.
func (rep *reponseSurveillee) Write(contenu []byte) (int, error) {
	if rep.remplacee {
		return len(contenu), nil
	}
	return rep.ResponseWriter.Write(contenu)
}

// ecrireErreur envoie une réponse JSON de la forme {"erreur": message} avec le
// code HTTP donné.
func ecrireErreur(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"erreur": message})
}

// Erreurs garantit que toute erreur renvoyée au client est en JSON : les routes
// inconnues (404) et les méthodes non prévues (405) passent par
// [reponseSurveillee], et une panique dans une fonction de l'API est rattrapée,
// écrite dans le journal du serveur et transformée en erreur 500 « erreur
// serveur », sans arrêter le serveur ni divulguer le détail au client.
func Erreurs(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if erreur := recover(); erreur != nil {
				log.Println("erreur interne :", erreur)
				ecrireErreur(w, http.StatusInternalServerError, "erreur serveur")
			}
		}()
		suivant.ServeHTTP(&reponseSurveillee{ResponseWriter: w}, r)
	})
}
