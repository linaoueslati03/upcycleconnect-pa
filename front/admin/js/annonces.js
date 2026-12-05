/**
 * @file Modération des annonces de la page admin/annonces.php (réservée aux administrateurs).
 * Liste les annonces par statut (à valider, en ligne, refusées, toutes), affiche leurs photos
 * et permet de valider ou refuser une annonce en attente.
 *
 * Routes API appelées :
 * - GET /api/admin/annonces?statut=… : annonces filtrées par statut ;
 * - GET /api/annonces/photos/{id} : photo d'une annonce (avec le jeton) ;
 * - POST /api/annonces/{id}/valider et POST /api/annonces/{id}/refuser : décision de modération.
 */
demarrerApp({
    /**
     * État de la page : annonces affichées, adresses locales des photos (id de photo vers URL blob),
     * filtre de statut sélectionné, message d'erreur et liste des filtres (clés de traduction).
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            annonces: [],
            urlsPhotos: {},
            statutSelectionne: "en_attente",
            erreur: "",
            // Fenêtre de refus : annonce concernée et motif saisi (obligatoire).
            refus: { ouvert: false, annonce: null, motif: "" },
            filtres: [
                { nom: "admin.annonces.a_valider", valeur: "en_attente" },
                { nom: "annonce.en_ligne", valeur: "en_ligne" },
                { nom: "admin.annonces.refusees", valeur: "refusee" },
                { nom: "commun.tous", valeur: "tous" },
            ],
        };
    },

    /**
     * Charge les annonces à valider dès l'affichage de la page.
     */
    mounted() {
        this.chargerAnnonces();
    },

    methods: {
        /**
         * Met en forme un prix en euros selon la langue de l'interface.
         *
         * @param {number} prix - Prix de l'annonce en euros.
         * @returns {string} Prix formaté (ex. « 12,50 € »).
         */
        formaterPrix(prix) {
            return prix.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Récupère les annonces du statut sélectionné puis lance le téléchargement de leurs photos.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerAnnonces() {
            const reponse = await appelerApi(`/admin/annonces?statut=${this.statutSelectionne}`);
            if (!reponse.ok) {
                this.erreur = t("admin.annonces.erreur_chargement");
                return;
            }
            this.erreur = "";
            this.annonces = await reponse.json();
            this.chargerPhotos(this.annonces.flatMap((a) => a.photos));
        },

        /**
         * Télécharge les photos des annonces et les expose sous forme d'URL blob locales.
         * Les photos d'annonces pas encore validées ne sont servies qu'avec le jeton, qu'une balise
         * <img> ne peut pas envoyer : on passe donc par appelerApi. Une photo déjà demandée
         * (même en cours de téléchargement, valeur "") n'est pas redemandée.
         *
         * @param {Array<number>} ids - Identifiants des photos à afficher.
         */
        chargerPhotos(ids) {
            for (const id of ids) {
                if (this.urlsPhotos[id] !== undefined) {
                    continue;
                }
                this.urlsPhotos[id] = "";
                appelerApi(`/annonces/photos/${id}`)
                    .then((reponse) => (reponse.ok ? reponse.blob() : null))
                    .then((blob) => {
                        if (blob) {
                            this.urlsPhotos[id] = URL.createObjectURL(blob);
                        }
                    })
                    .catch(() => {});
            }
        },

        /**
         * Ouvre la fenêtre de refus pour saisir le motif.
         *
         * @param {Object} annonce - Annonce à refuser.
         */
        commencerRefus(annonce) {
            this.erreur = "";
            this.refus = { ouvert: true, annonce, motif: "" };
        },

        /**
         * Valide ou refuse une annonce, puis recharge la liste. Le motif n'est envoyé qu'en cas de refus.
         *
         * @async
         * @param {number} id - Identifiant de l'annonce.
         * @param {string} decision - "valider" ou "refuser" (dernier segment de la route).
         * @returns {Promise<void>}
         */
        async decider(id, decision) {
            const options = { method: "POST" };
            if (decision === "refuser") {
                options.body = JSON.stringify({ motif: this.refus.motif });
            }
            const reponse = await appelerApi(`/annonces/${id}/${decision}`, options);
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.refus.ouvert = false;
            this.chargerAnnonces();
        },
    },
});
