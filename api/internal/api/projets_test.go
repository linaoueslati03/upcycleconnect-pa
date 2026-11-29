package api

import "testing"

// TestTypePhoto vérifie que [typePhoto] n'accepte que les vrais JPG, PNG et WebP, reconnus
// d'après leur contenu et non leur extension : GIF, PDF, SVG et texte (un faux .jpg, par
// exemple) renvoient une chaîne vide.
func TestTypePhoto(t *testing.T) {
	cas := map[string]struct {
		contenu []byte
		attendu string
	}{
		"jpeg":         {[]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), "image/jpeg"},
		"png":          {[]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), "image/png"},
		"webp":         {[]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), "image/webp"},
		"gif refusé":   {[]byte("GIF89a\x01\x00\x01\x00"), ""},
		"texte refusé": {[]byte("<script>alert(1)</script>"), ""},
		"pdf refusé":   {[]byte("%PDF-1.7\n"), ""},
		"svg refusé":   {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), ""},
	}
	for nom, c := range cas {
		if obtenu := typePhoto(c.contenu); obtenu != c.attendu {
			t.Errorf("%s : obtenu %q, attendu %q", nom, obtenu, c.attendu)
		}
	}
}

// TestMomentsEtape vérifie la liste des moments autorisés pour une étape de projet
// (avant, pendant, apres) et le refus de toute autre valeur, y compris « après » accentué.
func TestMomentsEtape(t *testing.T) {
	for _, m := range []string{"avant", "pendant", "apres"} {
		if !momentsEtape[m] {
			t.Errorf("le moment %q doit être accepté", m)
		}
	}
	for _, m := range []string{"", "après", "fin"} {
		if momentsEtape[m] {
			t.Errorf("le moment %q doit être refusé", m)
		}
	}
}
