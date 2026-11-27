package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// Photos envoyées par formulaire (projets d'upcycling, annonces) : lecture, vérification et envoi.
// Les photos sont stockées dans la base. Le format est vérifié d'après le contenu du fichier
// (JPG, PNG ou WebP), jamais d'après ce que le navigateur annonce.

const taillePhotoMax = 5 << 20 // 5 Mo par photo (le navigateur les réduit avant l'envoi)

var typesPhotoAcceptes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

type photoEnvoyee struct {
	typ     string
	contenu []byte
}

// Type réel d'une photo, d'après son contenu ; "" si refusée.
func typePhoto(contenu []byte) string {
	if typ := http.DetectContentType(contenu); typesPhotoAcceptes[typ] {
		return typ
	}
	return ""
}

// Lit un formulaire multipart et ses fichiers « photos » (au plus « maximum ») ; répond l'erreur sinon.
// Les autres champs restent lisibles ensuite avec r.FormValue.
func lirePhotosEnvoyees(w http.ResponseWriter, r *http.Request, maximum int) ([]photoEnvoyee, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, int64(maximum)*taillePhotoMax+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		envoyerErreur(w, http.StatusBadRequest, "formulaire invalide ou photos trop lourdes (5 Mo au plus par photo)")
		return nil, false
	}
	defer r.MultipartForm.RemoveAll()

	fichiers := r.MultipartForm.File["photos"]
	if len(fichiers) > maximum {
		envoyerErreur(w, http.StatusBadRequest, fmt.Sprintf("%d photos au plus", maximum))
		return nil, false
	}
	photos := make([]photoEnvoyee, 0, len(fichiers))
	for _, f := range fichiers {
		fichier, err := f.Open()
		if err != nil {
			envoyerErreur(w, http.StatusBadRequest, "photo illisible")
			return nil, false
		}
		contenu, err := io.ReadAll(io.LimitReader(fichier, taillePhotoMax+1))
		fichier.Close()
		if err != nil {
			envoyerErreur(w, http.StatusBadRequest, "photo illisible")
			return nil, false
		}
		if len(contenu) > taillePhotoMax {
			envoyerErreur(w, http.StatusBadRequest, "photo trop lourde (5 Mo au plus)")
			return nil, false
		}
		typ := typePhoto(contenu)
		if typ == "" {
			envoyerErreur(w, http.StatusBadRequest, "format de photo refusé (JPG, PNG ou WebP)")
			return nil, false
		}
		photos = append(photos, photoEnvoyee{typ, contenu})
	}
	return photos, true
}

// Envoie une photo ; « publique » : peut être gardée en cache par tous (sinon seulement par le navigateur).
func servirPhoto(w http.ResponseWriter, typ string, contenu []byte, publique bool) {
	cache := "private, max-age=3600"
	if publique {
		cache = "public, max-age=3600"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Length", strconv.Itoa(len(contenu)))
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	w.Write(contenu)
}
