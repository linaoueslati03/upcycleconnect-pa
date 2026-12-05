/**
 * @file Application Vue de la page « Mes annonces » (espace/mes-annonces.php), réservée aux particuliers et aux professionnels :
 * liste de ses annonces avec vignette et statut, formulaire (photos, matériau, projets potentiels, lieu),
 * dons réservés (coordonnées de la personne, annulation de la réservation, marquer comme cédé).
 * Une annonce pas encore validée n'a pas de photo publique : ses photos sont chargées avec le jeton (outils.js).
 * Routes API appelées : GET /api/categories, GET /api/annonces (lieux connus, et mine=true pour ses annonces),
 * GET /api/annonces/{id}, POST /api/annonces, PUT et DELETE /api/annonces/{id},
 * POST /api/annonces/{id}/photos, DELETE /api/annonces/{id}/photos/{photo},
 * DELETE /api/annonces/{id}/reservation, GET /api/annonces/photos/{id}.
 */

/**
 * Nombre maximal de photos par annonce.
 * @type {number}
 */
const PHOTOS_PAR_ANNONCE = 4;

/**
 * Nombre maximal de projets potentiels cochés par annonce.
 * @type {number}
 */
const PROJETS_PAR_ANNONCE = 3;

/**
 * Valeurs du formulaire pour une nouvelle annonce (un don en ligne par défaut).
 * @type {Object}
 */
const ANNONCE_VIDE = {
    id: null, titre: "", description: "", type: "don", prix: null,
    categorie_id: null, localisation: "", statut: "en_ligne", projets_potentiels: [],
};

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : liste des annonces, formulaire et photos en cours (existantes et nouvelles),
     * `urlsPhotos` (identifiant de photo → adresse « blob: ») et messages.
     * @returns {Object}
     */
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
        /**
         * Catégories proposées dans le formulaire : les catégories actives, plus la catégorie
         * actuelle de l'annonce modifiée même si elle a été désactivée depuis (sinon le champ serait vidé).
         * @returns {Array<Object>}
         */
        categoriesProposees() {
            return this.categories.filter((c) => c.actif || c.id === this.categorieInitiale);
        },
    },

    /**
     * Charge les catégories et les lieux déjà utilisés (renvoyés avec la première page d'annonces),
     * puis les annonces de l'utilisateur.
     * @async
     * @returns {Promise<void>}
     */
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

    /**
     * Méthodes de la page ; formaterPrix vient de outils.js.
     */
    methods: {
        formaterPrix,

        /**
         * Charge les annonces de l'utilisateur et leurs vignettes (photos privées, chargées avec le jeton).
         * @async
         * @returns {Promise<void>}
         */
        async chargerAnnonces() {
            const reponse = await appelerApi("/annonces?mine=true");
            if (!reponse.ok) {
                this.erreurListe = t("annonces.erreur_chargement_miennes");
                return;
            }
            this.annonces = await reponse.json();
            chargerPhotosPrivees("/annonces/photos", this.annonces.map((a) => a.photo), this.urlsPhotos);
        },

        /**
         * Ouvre le formulaire vide pour une nouvelle annonce.
         * @returns {void}
         */
        ouvrirNouveau() {
            this.formulaire = { ...ANNONCE_VIDE, projets_potentiels: [] };
            this.categorieInitiale = null;
            this.photosExistantes = [];
            this.viderNouvellesPhotos();
            this.erreur = "";
            this.message = "";
            this.formulaireOuvert = true;
        },

        /**
         * Ouvre le formulaire prérempli avec une annonce, puis charge ses photos depuis la fiche détaillée.
         * Les projets potentiels sont copiés pour ne pas modifier la liste tant que rien n'est enregistré.
         * @async
         * @param {Object} annonce - Annonce choisie dans la liste.
         * @returns {Promise<void>}
         */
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

        /**
         * Ferme le formulaire et libère les aperçus des photos non envoyées.
         * @returns {void}
         */
        fermerFormulaire() {
            this.viderNouvellesPhotos();
            this.formulaireOuvert = false;
        },

        /**
         * Vide la liste des nouvelles photos en libérant leurs adresses « blob: » (URL.revokeObjectURL).
         * @returns {void}
         */
        viderNouvellesPhotos() {
            this.nouvellesPhotos.forEach((p) => URL.revokeObjectURL(p.url));
            this.nouvellesPhotos = [];
        },

        /**
         * Prépare le corps JSON envoyé à l'API pour créer ou modifier une annonce.
         * Le prix n'est envoyé que pour une vente (null pour un don).
         * @param {Object} annonce - Annonce à envoyer.
         * @returns {string} Le JSON de l'annonce.
         */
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

        /**
         * Ajoute les photos choisies avec le sélecteur de fichiers, puis vide le champ
         * pour pouvoir choisir de nouveau le même fichier.
         * @param {Event} evenement - Événement « change » du champ fichier.
         * @returns {void}
         */
        choisirPhotos(evenement) {
            this.ajouterPhotos([...evenement.target.files]);
            evenement.target.value = "";
        },

        /**
         * Ajoute les photos déposées par glisser-déposer.
         * @param {DragEvent} evenement - Événement « drop » de la zone de dépôt.
         * @returns {void}
         */
        deposer(evenement) {
            this.survol = false;
            this.ajouterPhotos([...evenement.dataTransfer.files]);
        },

        /**
         * Ajoute des photos au formulaire : seuls les formats JPEG, PNG et WebP sont acceptés,
         * dans la limite des places restantes (PHOTOS_PAR_ANNONCE). Chaque photo est réduite
         * dans le navigateur (reduirePhoto, outils.js) avant d'être prévisualisée.
         * @async
         * @param {Array<File>} fichiers - Fichiers choisis ou déposés.
         * @returns {Promise<void>}
         */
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

        /**
         * Retire une photo pas encore envoyée et libère son aperçu.
         * @param {number} index - Position de la photo dans nouvellesPhotos.
         * @returns {void}
         */
        retirerNouvellePhoto(index) {
            const [photo] = this.nouvellesPhotos.splice(index, 1);
            URL.revokeObjectURL(photo.url);
        },

        /**
         * Supprime tout de suite, côté serveur, une photo déjà enregistrée de l'annonce.
         * @async
         * @param {number} id - Identifiant de la photo.
         * @returns {Promise<void>}
         */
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

        /**
         * Enregistre l'annonce (POST ou PUT), puis envoie ses nouvelles photos en multipart.
         * Si l'envoi des photos échoue, l'annonce est déjà enregistrée : le formulaire reste ouvert sur elle
         * pour réessayer. Le statut renvoyé après l'envoi des photos est pris en compte, car il peut
         * repasser « en_attente » (toute nouvelle photo renvoie l'annonce en validation) ; un message le signale alors.
         * @async
         * @returns {Promise<void>}
         */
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

        /**
         * Marque une annonce comme cédée en renvoyant l'annonce complète avec le statut « cedee ».
         * @async
         * @param {Object} annonce - Annonce de la liste.
         * @returns {Promise<void>}
         */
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

        /**
         * Annule, après confirmation, la réservation d'un don par une autre personne.
         * @async
         * @param {Object} annonce - Annonce réservée.
         * @returns {Promise<void>}
         */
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

        /**
         * Supprime une annonce après confirmation.
         * @async
         * @param {number} id - Identifiant de l'annonce.
         * @returns {Promise<void>}
         */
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
