package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// envoyerJSON écrit la réponse HTTP : en-tête Content-Type JSON, code de statut,
// puis les données encodées en JSON. L'erreur d'encodage est ignorée, car l'en-tête
// est déjà envoyé à ce moment-là.
func envoyerJSON(w http.ResponseWriter, code int, donnees any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(donnees)
}

// envoyerErreur renvoie une erreur au format commun de l'API : {"erreur": message},
// avec le code de statut donné. Le front affiche ce message à l'utilisateur.
func envoyerErreur(w http.ResponseWriter, code int, message string) {
	envoyerJSON(w, code, map[string]string{"erreur": message})
}

// idDepuisChemin lit le paramètre {id} de la route et le convertit en entier.
// Elle renvoie une erreur si le paramètre n'est pas un nombre ; l'appelant répond alors 400.
func idDepuisChemin(r *http.Request) (int, error) {
	return strconv.Atoi(r.PathValue("id"))
}
