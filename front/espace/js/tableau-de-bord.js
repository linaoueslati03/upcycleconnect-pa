/**
 * @file Application Vue de la page d'accueil de l'espace (espace/tableau-de-bord.php),
 * pour les particuliers et les professionnels. Le particulier voit son résumé d'activité,
 * le professionnel le nombre de ses campagnes publicitaires actives ; tous deux voient les
 * projets mis « à la une ».
 * Routes API appelées : GET /api/moi, GET /api/a-la-une, GET /api/pro/campagnes (professionnel),
 * GET /api/moi/dashboard (particulier).
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `resume` reste null tant que le résumé du particulier n'est pas chargé.
     * @returns {Object}
     */
    data() {
        return {
            prenom: "",
            resume: null,
            abonnement: "",
            campagnesActives: 0,
            projetsALaUne: [],
            erreur: "",
        };
    },

    /**
     * Lance le chargement des données au montage de l'application.
     * @returns {void}
     */
    mounted() {
        this.charger();
    },

    /**
     * Méthodes de la page ; formaterDate vient de outils.js.
     */
    methods: {
        formaterDate,

        /**
         * Libellé traduit du statut du dernier dépôt, ou « aucun dépôt » s'il n'y en a pas.
         * @param {?string} statut - Statut du dépôt renvoyé par le résumé.
         * @returns {string}
         */
        libelleDepot(statut) {
            return statut ? t("depot." + statut) : t("accueil.aucun_depot");
        },

        /**
         * Charge les projets de professionnels mis en avant par une campagne publicitaire active.
         * Un échec est silencieux : le bloc reste simplement vide.
         * @async
         * @returns {Promise<void>}
         */
        async chargerALaUne() {
            const reponse = await appelerApi("/a-la-une");
            if (reponse.ok) {
                this.projetsALaUne = (await reponse.json()).projets;
            }
        },

        /**
         * Charge le compte connecté, puis les données propres au rôle : campagnes actives pour un
         * professionnel, résumé d'activité pour un particulier (les autres rôles s'arrêtent au compte).
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            const reponseCompte = await appelerApi("/moi");
            if (!reponseCompte.ok) {
                this.erreur = t("accueil.erreur_chargement");
                return;
            }
            const compte = await reponseCompte.json();
            this.prenom = compte.prenom;
            this.abonnement = compte.abonnement;
            this.chargerALaUne();

            if (roleConnecte() === "professionnel") {
                const campagnes = await appelerApi("/pro/campagnes");
                if (campagnes.ok) {
                    this.campagnesActives = (await campagnes.json()).filter((c) => c.statut === "active").length;
                }
                return;
            }
            if (roleConnecte() !== "particulier") {
                return;
            }

            const reponseResume = await appelerApi("/moi/dashboard");
            if (!reponseResume.ok) {
                this.erreur = t("accueil.erreur_chargement");
                return;
            }
            this.resume = await reponseResume.json();
        },
    },
});
