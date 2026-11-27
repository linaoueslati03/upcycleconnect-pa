// Mes projets d'upcycling : liste, projet ouvert avec la frise de ses étapes, ajout d'une étape avec photos.
// Les photos sont réduites dans le navigateur (1 600 px au plus, en JPEG) avant l'envoi : l'envoi est rapide
// et les informations cachées de la photo (position GPS, appareil) ne sont pas transmises.
// Un projet privé ne peut pas afficher ses photos avec une simple adresse (<img> n'envoie pas le jeton) :
// elles sont téléchargées avec le jeton, puis affichées depuis la mémoire du navigateur.

const MATERIAUX_PROJETS = ["bois", "metal", "textile", "verre", "plastique"];
const MOMENTS_ETAPE = ["avant", "pendant", "apres"];
const PHOTOS_PAR_ETAPE = 3;
const COTE_MAX_PHOTO = 1600;

async function reduirePhoto(fichier) {
    const image = await createImageBitmap(fichier);
    const echelle = Math.min(1, COTE_MAX_PHOTO / Math.max(image.width, image.height));
    const toile = document.createElement("canvas");
    toile.width = Math.round(image.width * echelle);
    toile.height = Math.round(image.height * echelle);
    const contexte = toile.getContext("2d");
    contexte.fillStyle = "#fff"; // fond blanc pour les PNG transparents
    contexte.fillRect(0, 0, toile.width, toile.height);
    contexte.drawImage(image, 0, 0, toile.width, toile.height);
    image.close();
    return new Promise((resolu, rejete) => {
        toile.toBlob((blob) => (blob ? resolu(blob) : rejete(new Error())), "image/jpeg", 0.85);
    });
}

const etapeVide = () => ({ moment: "pendant", titre: "", description: "", photos: [] });

demarrerApp({
    data() {
        return {
            projets: [],
            projet: null,
            materiaux: MATERIAUX_PROJETS,
            moments: MOMENTS_ETAPE,
            photosMax: PHOTOS_PAR_ETAPE,
            urlsPhotos: {},
            estPro: roleConnecte() === "professionnel",

            formulaire: {},
            formulaireOuvert: false,
            nouvelleEtape: etapeVide(),
            etapeOuverte: false,
            survol: false,
            preparation: false,

            chargement: true,
            envoi: false,
            erreur: "",
            message: "",
        };
    },

    async mounted() {
        await this.chargerProjets();
        this.chargement = false;
        const demande = Number(new URLSearchParams(window.location.search).get("projet"));
        const premier = this.projets.find((p) => p.id === demande) || this.projets[0];
        if (premier) {
            this.ouvrirProjet(premier.id);
        }
    },

    methods: {
        formaterDate,

        async chargerProjets() {
            const reponse = await appelerApi("/moi/projets");
            if (!reponse.ok) {
                this.erreur = t("projets.erreur_chargement");
                return;
            }
            this.projets = await reponse.json();
            this.chargerPhotos(this.projets.map((p) => p.photo_apres));
        },

        // Télécharge les photos (avec le jeton) qui ne sont pas encore en mémoire
        chargerPhotos(ids) {
            for (const id of ids) {
                if (!id || this.urlsPhotos[id]) {
                    continue;
                }
                this.urlsPhotos[id] = "";
                appelerApi(`/projets/photos/${id}`)
                    .then((reponse) => (reponse.ok ? reponse.blob() : null))
                    .then((blob) => {
                        if (blob) {
                            this.urlsPhotos[id] = URL.createObjectURL(blob);
                        }
                    })
                    .catch(() => {});
            }
        },

        async ouvrirProjet(id) {
            this.erreur = "";
            this.message = "";
            const reponse = await appelerApi(`/projets/${id}`);
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.projet = await reponse.json();
            this.chargerPhotos(this.projet.etapes.flatMap((e) => e.photos));
            history.replaceState(null, "", `?projet=${id}`);
        },

        ouvrirFormulaireProjet(projet) {
            this.formulaire = projet
                ? { id: projet.id, titre: projet.titre, description: projet.description, materiau: projet.materiau || "", partage_public: projet.partage_public }
                : { id: null, titre: "", description: "", materiau: "", partage_public: false };
            this.erreur = "";
            this.formulaireOuvert = true;
        },

        async envoyerProjet(id, donnees) {
            const reponse = await appelerApi(id ? `/projets/${id}` : "/projets", {
                method: id ? "PUT" : "POST",
                body: JSON.stringify(donnees),
            });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return null;
            }
            return reponse.json();
        },

        async enregistrerProjet() {
            this.erreur = "";
            this.envoi = true;
            const { id, ...donnees } = this.formulaire;
            const projet = await this.envoyerProjet(id, donnees);
            this.envoi = false;
            if (!projet) {
                return;
            }
            this.formulaireOuvert = false;
            await this.chargerProjets();
            this.ouvrirProjet(projet.id);
        },

        async basculerPartage() {
            this.erreur = "";
            const p = this.projet;
            const projet = await this.envoyerProjet(p.id, {
                titre: p.titre, description: p.description, materiau: p.materiau || "", partage_public: !p.partage_public,
            });
            if (!projet) {
                return;
            }
            await this.chargerProjets();
            await this.ouvrirProjet(p.id);
            this.message = projet.partage_public ? t("projets.message_partage") : t("projets.message_prive");
        },

        async supprimerProjet() {
            if (!confirm(t("projets.confirmer_suppression"))) {
                return;
            }
            const reponse = await appelerApi(`/projets/${this.projet.id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.projet = null;
            history.replaceState(null, "", window.location.pathname);
            await this.chargerProjets();
            if (this.projets.length) {
                this.ouvrirProjet(this.projets[0].id);
            }
        },

        // ----- Étapes -----

        ouvrirEtape() {
            this.nouvelleEtape = etapeVide();
            this.erreur = "";
            this.etapeOuverte = true;
        },

        fermerEtape() {
            this.nouvelleEtape.photos.forEach((p) => URL.revokeObjectURL(p.url));
            this.nouvelleEtape = etapeVide();
            this.etapeOuverte = false;
        },

        choisirPhotos(evenement) {
            this.ajouterPhotos([...evenement.target.files]);
            evenement.target.value = "";
        },

        deposer(evenement) {
            this.survol = false;
            this.ajouterPhotos([...evenement.dataTransfer.files]);
        },

        async ajouterPhotos(fichiers) {
            this.erreur = "";
            const images = fichiers.filter((f) => ["image/jpeg", "image/png", "image/webp"].includes(f.type));
            if (images.length < fichiers.length) {
                this.erreur = t("projets.format_refuse");
            }
            const place = PHOTOS_PAR_ETAPE - this.nouvelleEtape.photos.length;
            if (images.length > place) {
                this.erreur = t("projets.trop_de_photos", { max: PHOTOS_PAR_ETAPE });
            }
            this.preparation = true;
            for (const fichier of images.slice(0, place)) {
                try {
                    const blob = await reduirePhoto(fichier);
                    this.nouvelleEtape.photos.push({ blob, url: URL.createObjectURL(blob) });
                } catch (erreur) {
                    this.erreur = t("projets.photo_illisible");
                }
            }
            this.preparation = false;
        },

        retirerPhoto(index) {
            const [photo] = this.nouvelleEtape.photos.splice(index, 1);
            URL.revokeObjectURL(photo.url);
        },

        async ajouterEtape() {
            this.erreur = "";
            this.envoi = true;
            const formulaire = new FormData();
            formulaire.append("titre", this.nouvelleEtape.titre);
            formulaire.append("description", this.nouvelleEtape.description);
            formulaire.append("moment", this.nouvelleEtape.moment);
            this.nouvelleEtape.photos.forEach((p, i) => formulaire.append("photos", p.blob, `photo-${i + 1}.jpg`));
            try {
                // Envoi de fichiers : pas d'en-tête JSON, le navigateur prépare lui-même le formulaire
                const reponse = await fetch(`${API_BASE_URL}/projets/${this.projet.id}/etapes`, {
                    method: "POST",
                    headers: { Authorization: localStorage.getItem("token") },
                    body: formulaire,
                });
                if (!reponse.ok) {
                    this.erreur = await messageErreur(reponse);
                    return;
                }
                this.fermerEtape();
                await this.ouvrirProjet(this.projet.id);
                this.chargerProjets();
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        async supprimerEtape(etape) {
            if (!confirm(t("projets.confirmer_suppression_etape"))) {
                return;
            }
            const reponse = await appelerApi(`/projets/${this.projet.id}/etapes/${etape.id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            await this.ouvrirProjet(this.projet.id);
            this.chargerProjets();
        },
    },
});
