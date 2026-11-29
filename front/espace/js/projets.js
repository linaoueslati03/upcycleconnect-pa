/**
 * @file Application Vue de la page « Mes projets » (espace/projets.php), pour les particuliers et les
 * professionnels : liste de ses projets d'upcycling, projet ouvert avec la frise de ses étapes,
 * ajout d'une étape avec photos, partage public du projet.
 * Les photos sont réduites dans le navigateur (1 600 px au plus, en JPEG) avant l'envoi : l'envoi est rapide
 * et les informations cachées de la photo (position GPS, appareil) ne sont pas transmises.
 * Un projet privé ne peut pas afficher ses photos avec une simple adresse (`<img>` n'envoie pas le jeton) :
 * elles sont téléchargées avec le jeton, puis affichées depuis la mémoire du navigateur.
 * L'adresse /espace/projets?projet=12 ouvre directement un projet.
 * Routes API appelées : GET /api/moi/projets, GET /api/projets/{id}, POST /api/projets,
 * PUT et DELETE /api/projets/{id}, POST /api/projets/{id}/etapes,
 * DELETE /api/projets/{id}/etapes/{etape}, GET /api/projets/photos/{id}.
 */

/**
 * Matériaux qu'on peut associer à un projet.
 * @type {Array<string>}
 */
const MATERIAUX_PROJETS = ["bois", "metal", "textile", "verre", "plastique"];

/**
 * Moments possibles d'une étape dans la frise (avant, pendant ou après la transformation).
 * @type {Array<string>}
 */
const MOMENTS_ETAPE = ["avant", "pendant", "apres"];

/**
 * Nombre maximal de photos par étape.
 * @type {number}
 */
const PHOTOS_PAR_ETAPE = 3;

/**
 * Crée un formulaire d'étape vide (moment « pendant » par défaut), avec un tableau de photos neuf.
 * @returns {Object}
 */
const etapeVide = () => ({ moment: "pendant", titre: "", description: "", photos: [] });

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : liste des projets, projet ouvert (`projet`, null si aucun), formulaires
     * du projet et de la nouvelle étape, `urlsPhotos` (identifiant de photo → adresse « blob: »).
     * `estPro` sert à proposer la mise en avant payante d'un projet public aux professionnels.
     * @returns {Object}
     */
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

    /**
     * Charge les projets puis ouvre celui demandé dans l'adresse (?projet=), sinon le premier.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        await this.chargerProjets();
        this.chargement = false;
        const demande = Number(new URLSearchParams(window.location.search).get("projet"));
        const premier = this.projets.find((p) => p.id === demande) || this.projets[0];
        if (premier) {
            this.ouvrirProjet(premier.id);
        }
    },

    /**
     * Méthodes de la page ; formaterDate vient de outils.js.
     */
    methods: {
        formaterDate,

        /**
         * Charge les projets de l'utilisateur et la photo « après » de chacun (vignette).
         * @async
         * @returns {Promise<void>}
         */
        async chargerProjets() {
            const reponse = await appelerApi("/moi/projets");
            if (!reponse.ok) {
                this.erreur = t("projets.erreur_chargement");
                return;
            }
            this.projets = await reponse.json();
            this.chargerPhotos(this.projets.map((p) => p.photo_apres));
        },

        /**
         * Télécharge avec le jeton les photos de projet qui ne sont pas encore en mémoire et range leur
         * adresse « blob: » dans urlsPhotos (chargerPhotosPrivees, outils.js).
         * @param {Array<?number>} ids - Identifiants des photos (les valeurs vides sont ignorées).
         * @returns {void}
         */
        chargerPhotos(ids) {
            chargerPhotosPrivees("/projets/photos", ids, this.urlsPhotos);
        },

        /**
         * Ouvre un projet avec ses étapes, charge leurs photos et écrit ?projet=id dans l'adresse.
         * @async
         * @param {number} id - Identifiant du projet.
         * @returns {Promise<void>}
         */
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

        /**
         * Ouvre le formulaire du projet : prérempli pour une modification, vide (et privé) pour une création.
         * @param {?Object} projet - Projet à modifier, ou rien pour un nouveau projet.
         * @returns {void}
         */
        ouvrirFormulaireProjet(projet) {
            this.formulaire = projet
                ? { id: projet.id, titre: projet.titre, description: projet.description, materiau: projet.materiau || "", partage_public: projet.partage_public }
                : { id: null, titre: "", description: "", materiau: "", partage_public: false };
            this.erreur = "";
            this.formulaireOuvert = true;
        },

        /**
         * Crée (POST) ou modifie (PUT) un projet.
         * @async
         * @param {?number} id - Identifiant du projet, null pour une création.
         * @param {Object} donnees - Titre, description, matériau et partage public.
         * @returns {Promise<?Object>} Le projet renvoyé par l'API, ou null en cas d'erreur (message affiché).
         */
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

        /**
         * Enregistre le formulaire du projet, puis recharge la liste et ouvre le projet enregistré.
         * @async
         * @returns {Promise<void>}
         */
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

        /**
         * Rend le projet ouvert public (visible dans la galerie) ou de nouveau privé ; l'API attendant
         * le projet complet, ses autres champs sont renvoyés tels quels.
         * @async
         * @returns {Promise<void>}
         */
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

        /**
         * Supprime le projet ouvert après confirmation, puis ouvre le premier projet restant.
         * @async
         * @returns {Promise<void>}
         */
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

        /**
         * Ouvre le formulaire d'ajout d'une étape.
         * @returns {void}
         */
        ouvrirEtape() {
            this.nouvelleEtape = etapeVide();
            this.erreur = "";
            this.etapeOuverte = true;
        },

        /**
         * Ferme le formulaire d'étape et libère les aperçus de ses photos.
         * @returns {void}
         */
        fermerEtape() {
            this.nouvelleEtape.photos.forEach((p) => URL.revokeObjectURL(p.url));
            this.nouvelleEtape = etapeVide();
            this.etapeOuverte = false;
        },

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
         * Ajoute des photos à la nouvelle étape : formats JPEG, PNG et WebP seulement, dans la limite
         * de PHOTOS_PAR_ETAPE. Chaque photo est réduite dans le navigateur (reduirePhoto, outils.js).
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

        /**
         * Retire une photo de la nouvelle étape et libère son aperçu.
         * @param {number} index - Position de la photo.
         * @returns {void}
         */
        retirerPhoto(index) {
            const [photo] = this.nouvelleEtape.photos.splice(index, 1);
            URL.revokeObjectURL(photo.url);
        },

        /**
         * Envoie la nouvelle étape et ses photos en un seul formulaire multipart, puis recharge le projet.
         * @async
         * @returns {Promise<void>}
         */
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

        /**
         * Supprime une étape après confirmation, puis recharge le projet et la liste
         * (la vignette du projet peut changer).
         * @async
         * @param {Object} etape - Étape de la frise.
         * @returns {Promise<void>}
         */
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
