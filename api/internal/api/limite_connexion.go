package api

// Limite des tentatives de connexion, contre la recherche d'un mot de passe par essais
// répétés : après 5 échecs pour un même e-mail, la connexion à ce compte est bloquée
// pendant 15 minutes. Les compteurs sont gardés en mémoire (ils repartent à zéro si l'API
// redémarre), ce qui suffit pour une seule instance de l'API.

import (
	"sync"
	"time"
)

const (
	maxEchecsConnexion    = 5
	dureeBlocageConnexion = 15 * time.Minute
)

// echecsConnexion compte, pour chaque e-mail, les échecs récents et l'heure du premier.
type echecsConnexion struct {
	nombre  int
	premier time.Time
}

var (
	verrouEchecs sync.Mutex
	echecs       = map[string]*echecsConnexion{}
)

// connexionBloquee indique si l'e-mail a dépassé le nombre d'échecs autorisés
// dans les 15 dernières minutes.
func connexionBloquee(email string) bool {
	verrouEchecs.Lock()
	defer verrouEchecs.Unlock()
	e, existe := echecs[email]
	if !existe {
		return false
	}
	if time.Since(e.premier) > dureeBlocageConnexion {
		delete(echecs, email) // les échecs sont anciens : on repart de zéro
		return false
	}
	return e.nombre >= maxEchecsConnexion
}

// noterEchecConnexion ajoute un échec pour cet e-mail.
func noterEchecConnexion(email string) {
	verrouEchecs.Lock()
	defer verrouEchecs.Unlock()
	e, existe := echecs[email]
	if !existe || time.Since(e.premier) > dureeBlocageConnexion {
		echecs[email] = &echecsConnexion{nombre: 1, premier: time.Now()}
		return
	}
	e.nombre++
}

// oublierEchecsConnexion remet le compteur à zéro après une connexion réussie.
func oublierEchecsConnexion(email string) {
	verrouEchecs.Lock()
	defer verrouEchecs.Unlock()
	delete(echecs, email)
}
