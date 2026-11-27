// Mes annonces : liste avec vignette et statut, formulaire (photos, matériau, projets potentiels, lieu),
// dons réservés (coordonnées de la personne, annuler la réservation, marquer cédé).
// Une annonce pas encore validée n'a pas de photo publique : elles sont chargées avec le jeton (outils.js).

const PROJETS_POTENTIELS = ["meuble", "luminaire", "decoration", "rangement", "jardin", "mode", "jouets", "bricolage"];
const PHOTOS_PAR_ANNONCE = 4;
const PROJETS_PAR_ANNONCE = 3;

const ANNONCE_VIDE = {
    id: null, titre: "", description: "", type: "don", prix: null,
    categorie_id: null, localisation: "", statut: "en_ligne", projets_potentiels: [],
};

demarrerApp({
    data() {
        return {
            annonces: [],
            categories: [],
            lieux: [],
            categorieInitiale: null,
            statutsAnnonce: STATUTS_ANNONCE,
            projets: PROJETS_POTENTIELS,
            projetsMax: PROJETS_PAR_ANNONCE,
            photosMax: PHOTOS_PAR_ANNONCE,
            urlsPhotos: {},

            formulaire: { ...ANNONCE_VIDE },
            formulaireOuvert: false,
            photosExistantes: [],
            nouvellesPhotos: [],
            survol: false,
            preparation: false,

            chargement: true,
            envoi: false,
            erreur: "",
            erreurListe: "",
            message: "",
        };
    },

    computed: {
        categoriesProposees() {
            return this.categories.filter((c) => c.actif || c.id === this.categorieInitiale);
        },
    },

    async mounted() {
        const [categories, catalogue] = await Promise.all([appelerApi("/categories"), appelerApi("/annonces?page=1")]);
        if (categories.ok) {
            this.categories = await categories.json();
        }
        if (catalogue.ok) {
            this.lieux = (await catalogue.json()).lieux;
        }
        await this.chargerAnnonces();
        this.chargement = false;
    },

    methods: {
        formaterPrix,

        async chargerAnnonces() {
            const reponse = await appelerApi("/annonces?mine=true");
            if (!reponse.ok) {
                this.erreurListe = t("annonces.erreur_chargement_miennes");
                return;
            }
            this.annonces = await reponse.json();
            chargerPhotosPrivees("/annonces/photos", this.annonces.map((a) => a.photo), this.urlsPhotos);
        },

        ouvrirNouveau() {
            this.formulaire = { ...ANNONCE_VIDE, projets_potentiels: [] };
            this.categorieInitiale = null;
            this.photosExistantes = [];
            this.viderNouvellesPhotos();
            this.erreur = "";
            this.message = "";
            this.formulaireOuvert = true;
        },

        async modifier(annonce) {
            this.formulaire = { ...annonce, projets_potentiels: [...annonce.projets_potentiels] };
            this.categorieInitiale = annonce.categorie_id;
            this.viderNouvellesPhotos();
            this.erreur = "";
            this.message = "";
            this.photosExistantes = [];
            this.formulaireOuvert = true;
            const reponse = await appelerApi(`/annonces/${annonce.id}`);
            if (reponse.ok) {
                this.photosExistantes = (await reponse.json()).photos;
                chargerPhotosPrivees("/annonces/photos", this.photosExistantes, this.urlsPhotos);
            }
        },

        fermerFormulaire() {
            this.viderNouvellesPhotos();
            this.formulaireOuvert = false;
        },

        viderNouvellesPhotos() {
            this.nouvellesPhotos.forEach((p) => URL.revokeObjectURL(p.url));
            this.nouvellesPhotos = [];
        },

        corpsAnnonce(annonce) {
            return JSON.stringify({
                titre: annonce.titre,
                description: annonce.description,
                type: annonce.type,
                prix: annonce.type === "vente" ? annonce.prix : null,
                categorie_id: annonce.categorie_id,
                localisation: annonce.localisation,
                statut: annonce.statut,
                projets_potentiels: annonce.projets_potentiels,
            });
        },

        // ----- Photos -----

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
            const place = PHOTOS_PAR_ANNONCE - this.photosExistantes.length - this.nouvellesPhotos.length;
            if (images.length > place) {
                this.erreur = t("annonces.trop_de_photos", { max: PHOTOS_PAR_ANNONCE });
            }
            this.preparation = true;
            for (const fichier of images.slice(0, Math.max(0, place))) {
                try {
                    const blob = await reduirePhoto(fichier);
                    this.nouvellesPhotos.push({ blob, url: URL.createObjectURL(blob) });
                } catch (erreur) {
                    this.erreur = t("projets.photo_illisible");
                }
            }
            this.preparation = false;
        },

        retirerNouvellePhoto(index) {
            const [photo] = this.nouvellesPhotos.splice(index, 1);
            URL.revokeObjectURL(photo.url);
        },

        async retirerPhotoExistante(id) {
            const reponse = await appelerApi(`/annonces/${this.formulaire.id}/photos/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.photosExistantes = this.photosExistantes.filter((p) => p !== id);
            this.chargerAnnonces();
        },

        // ----- Enregistrement : l'annonce, puis ses nouvelles photos -----

        async enregistrer() {
            this.erreur = "";
            this.envoi = true;
            try {
                const id = this.formulaire.id;
                const reponse = await appelerApi(id ? `/annonces/${id}` : "/annonces", {
                    method: id ? "PUT" : "POST",
                    body: this.corpsAnnonce(this.formulaire),
                });
                if (!reponse.ok) {
                    this.erreur = await messageErreur(reponse);
                    return;
                }
                let annonce = await reponse.json();
                if (this.nouvellesPhotos.length) {
                    const formulaire = new FormData();
                    this.nouvellesPhotos.forEach((p, i) => formulaire.append("photos", p.blob, `photo-${i + 1}.jpg`));
                    const envoi = await envoyerFormulaire(`/annonces/${annonce.id}/photos`, formulaire);
                    if (!envoi.ok) {
                        // L'annonce est enregistrée : on garde la fenêtre ouverte sur elle pour réessayer les photos
                        this.formulaire = { ...this.formulaire, id: annonce.id, statut: annonce.statut };
                        this.erreur = await messageErreur(envoi);
                        this.chargerAnnonces();
                        return;
                    }
                    annonce = { ...annonce, statut: (await envoi.json()).statut };
                }
                this.fermerFormulaire();
                if (annonce.statut === "en_attente") {
                    this.message = t("annonces.envoyee_validation");
                }
                this.chargerAnnonces();
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        async marquerCedee(annonce) {
            const reponse = await appelerApi(`/annonces/${annonce.id}`, {
                method: "PUT",
                body: this.corpsAnnonce({ ...annonce, statut: "cedee" }),
            });
            if (!reponse.ok) {
                this.erreurListe = await messageErreur(reponse);
                return;
            }
            this.chargerAnnonces();
        },

        async annulerReservation(annonce) {
            if (!confirm(t("annonces.confirmer_annulation_reservation"))) {
                return;
            }
            const reponse = await appelerApi(`/annonces/${annonce.id}/reservation`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreurListe = await messageErreur(reponse);
                return;
            }
            this.message = t("annonces.reservation_annulee");
            this.chargerAnnonces();
        },

        async supprimer(id) {
            if (!confirm(t("annonces.confirmer_suppression"))) {
                return;
            }
            const reponse = await appelerApi(`/annonces/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreurListe = await messageErreur(reponse);
                return;
            }
            this.chargerAnnonces();
        },
    },
});
