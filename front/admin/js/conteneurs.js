/**
 * @file Gestion des conteneurs de dépôt de la page admin/conteneurs.php (réservée aux administrateurs).
 * Liste les conteneurs avec un filtre par statut, permet d'en ajouter, de changer leur statut
 * avec un motif et de consulter l'historique de ces changements.
 *
 * Routes API appelées :
 * - GET /api/admin/conteneurs et POST /api/admin/conteneurs ;
 * - PUT /api/admin/conteneurs/{id}/statut ;
 * - GET /api/admin/conteneurs/{id}/historique.
 */

/**
 * Statuts possibles d'un conteneur.
 *
 * @type {Array<string>}
 */
const STATUTS_CONTENEUR = ["vide", "occupe", "maintenance"];

demarrerApp({
    /**
     * État de la page : conteneurs, filtre de statut, fenêtres d'ajout et de changement de statut,
     * historique affiché (conteneur et lignes) et message d'erreur.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            conteneurs: [],
            statuts: STATUTS_CONTENEUR,
            filtreStatut: "",
            filtres: [
                { nom: "commun.tous", valeur: "" },
                { nom: "admin.conteneurs.statut.vide", valeur: "vide" },
                { nom: "admin.conteneurs.statut.occupe", valeur: "occupe" },
                { nom: "admin.conteneurs.statut.maintenance", valeur: "maintenance" },
            ],
            nouveauSite: "",
            ajoutOuvert: false,
            changementOuvert: false,
            changement: { conteneur: null, statut: "", motif: "" },
            historique: { conteneur: null, lignes: [] },
            erreur: "",
        };
    },

    computed: {
        /**
         * Conteneurs correspondant au filtre de statut (tous si aucun filtre).
         *
         * @returns {Array<Object>}
         */
        conteneursFiltres() {
            if (!this.filtreStatut) {
                return this.conteneurs;
            }
            return this.conteneurs.filter((c) => c.statut === this.filtreStatut);
        },
    },

    /**
     * Charge les conteneurs à l'affichage de la page.
     */
    mounted() {
        this.charger();
    },

    methods: {
        /**
         * Met en forme une date et une heure selon la langue de l'interface.
         *
         * @param {string} date - Date au format ISO renvoyée par l'API.
         * @returns {string} Date lisible.
         */
        formaterDateHeure(date) {
            return new Date(date).toLocaleString(langueCourante(), {
                day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        /**
         * Compte les conteneurs d'un statut, pour les compteurs des filtres.
         *
         * @param {string} statut - Statut recherché, ou "" pour tous.
         * @returns {number}
         */
        compter(statut) {
            if (!statut) {
                return this.conteneurs.length;
            }
            return this.conteneurs.filter((c) => c.statut === statut).length;
        },

        /**
         * Recharge la liste des conteneurs.
         *
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            const reponse = await appelerApi("/admin/conteneurs");
            if (!reponse.ok) {
                this.erreur = t("admin.conteneurs.erreur_chargement");
                return;
            }
            this.conteneurs = await reponse.json();
        },

        /**
         * Ouvre la fenêtre d'ajout d'un conteneur.
         */
        ouvrirAjout() {
            this.nouveauSite = "";
            this.erreur = "";
            this.ajoutOuvert = true;
        },

        /**
         * Crée un conteneur sur le site saisi, puis recharge la liste.
         *
         * @async
         * @returns {Promise<void>}
         */
        async ajouter() {
            this.erreur = "";
            const reponse = await appelerApi("/admin/conteneurs", {
                method: "POST",
                body: JSON.stringify({ site: this.nouveauSite }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.nouveauSite = "";
            this.ajoutOuvert = false;
            this.charger();
        },

        /**
         * Ouvre la fenêtre de changement de statut, en présélectionnant un statut différent de l'actuel.
         *
         * @param {Object} conteneur - Conteneur concerné.
         */
        ouvrirChangement(conteneur) {
            const autreStatut = STATUTS_CONTENEUR.find((s) => s !== conteneur.statut);
            this.changement = { conteneur, statut: autreStatut, motif: "" };
            this.erreur = "";
            this.changementOuvert = true;
        },

        /**
         * Ferme la fenêtre de changement de statut.
         */
        fermerChangement() {
            this.changementOuvert = false;
        },

        /**
         * Enregistre le nouveau statut et son motif. Si l'historique de ce conteneur est affiché,
         * il est rechargé pour montrer le changement.
         *
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerStatut() {
            this.erreur = "";
            const conteneur = this.changement.conteneur;
            const reponse = await appelerApi(`/admin/conteneurs/${conteneur.id}/statut`, {
                method: "PUT",
                body: JSON.stringify({ statut: this.changement.statut, motif: this.changement.motif }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.fermerChangement();
            await this.charger();
            if (this.historique.conteneur && this.historique.conteneur.id === conteneur.id) {
                this.afficherHistorique(conteneur);
            }
        },

        /**
         * Affiche l'historique des changements de statut d'un conteneur.
         *
         * @async
         * @param {Object} conteneur - Conteneur concerné.
         * @returns {Promise<void>}
         */
        async afficherHistorique(conteneur) {
            this.erreur = "";
            const reponse = await appelerApi(`/admin/conteneurs/${conteneur.id}/historique`);
            if (!reponse.ok) {
                this.erreur = t("admin.conteneurs.erreur_chargement");
                return;
            }
            this.historique = { conteneur, lignes: await reponse.json() };
        },
    },
});
