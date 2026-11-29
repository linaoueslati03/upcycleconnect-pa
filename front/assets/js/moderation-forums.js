/**
 * @file Modération des forums (sujets à valider, messages signalés), pour les administrateurs (admin/moderation.php)
 * et les salariés (espace/moderation.php). Gabarit commun : front/inclus/moderation-forums.php.
 * Routes API appelées : GET /api/moderation/signalements, PUT /api/moderation/signalements/{id},
 * GET /api/moderation/sujets, PUT /api/forums/messages/{id}/statut, PUT /api/forums/sujets/{id}/statut,
 * PUT /api/forums/sujets/{id}/epingle.
 */
demarrerApp({
    /**
     * @returns {Object} Signalements et sujets affichés, message d'erreur, filtre de statut choisi pour chaque
     * liste, et boutons de filtre (clé de traduction et valeur envoyée à l'API).
     */
    data() {
        return {
            signalements: [],
            sujets: [],
            erreur: "",
            statutSignalements: "a_traiter",
            statutSujets: "en_attente",
            filtresSignalements: [
                { nom: "admin.moderation.a_traiter", valeur: "a_traiter" },
                { nom: "admin.moderation.traites", valeur: "traite" },
                { nom: "admin.moderation.rejetes", valeur: "rejete" },
                { nom: "commun.tous", valeur: "tous" },
            ],
            filtresSujets: [
                { nom: "admin.moderation.en_attente", valeur: "en_attente" },
                { nom: "admin.moderation.valides", valeur: "valide" },
                { nom: "admin.moderation.rejetes", valeur: "rejete" },
                { nom: "commun.tous", valeur: "tous" },
            ],
        };
    },

    /** Charge les deux listes au démarrage. */
    mounted() {
        this.chargerSignalements();
        this.chargerSujets();
    },

    methods: {
        /**
         * Date complète dans la langue affichée.
         * @param {string} date - Date au format ISO.
         * @returns {string}
         */
        formaterDate(date) {
            return new Date(date).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Charge les signalements de messages filtrés par statut (GET /api/moderation/signalements?statut=).
         * @async
         * @returns {Promise<void>}
         */
        async chargerSignalements() {
            const reponse = await appelerApi(`/moderation/signalements?statut=${this.statutSignalements}`);
            if (!reponse.ok) {
                this.erreur = t("admin.moderation.erreur_chargement");
                return;
            }
            this.signalements = await reponse.json();
        },

        /**
         * Charge les sujets filtrés par statut de modération (GET /api/moderation/sujets?statut=).
         * @async
         * @returns {Promise<void>}
         */
        async chargerSujets() {
            const reponse = await appelerApi(`/moderation/sujets?statut=${this.statutSujets}`);
            if (!reponse.ok) {
                this.erreur = t("admin.moderation.erreur_chargement");
                return;
            }
            this.sujets = await reponse.json();
        },

        /**
         * Envoie une décision de modération (PUT avec le nouveau statut) et affiche l'erreur de l'API en cas de refus.
         * @async
         * @param {string} chemin - Route de l'API à appeler.
         * @param {string} statut - Nouveau statut (ex. « valide », « rejete »).
         * @returns {Promise<boolean>} Vrai si la décision a été acceptée.
         */
        async decider(chemin, statut) {
            this.erreur = "";
            const reponse = await appelerApi(chemin, { method: "PUT", body: JSON.stringify({ statut }) });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return false;
            }
            return true;
        },

        /**
         * Change le statut d'un message signalé (PUT /api/forums/messages/{id}/statut), puis recharge les signalements.
         * @async
         * @param {number} messageID - Identifiant du message.
         * @param {string} statut - Nouveau statut du message.
         */
        async changerStatutMessage(messageID, statut) {
            if (await this.decider(`/forums/messages/${messageID}/statut`, statut)) {
                this.chargerSignalements();
            }
        },

        /**
         * Rejette un signalement jugé non fondé (le message reste en ligne), puis recharge les signalements.
         * @async
         * @param {number} signalementID - Identifiant du signalement.
         */
        async rejeterSignalement(signalementID) {
            if (await this.decider(`/moderation/signalements/${signalementID}`, "rejete")) {
                this.chargerSignalements();
            }
        },

        /**
         * Épingle ou désépingle un sujet (PUT /api/forums/sujets/{id}/epingle) : un sujet épinglé reste en tête
         * de sa catégorie (règles, annonces de l'équipe).
         * @async
         * @param {number} sujetID - Identifiant du sujet.
         * @param {boolean} epingle - Vrai pour épingler.
         */
        async epingler(sujetID, epingle) {
            this.erreur = "";
            const reponse = await appelerApi(`/forums/sujets/${sujetID}/epingle`, {
                method: "PUT",
                body: JSON.stringify({ epingle }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerSujets();
        },

        /**
         * Valide ou rejette un sujet en attente (PUT /api/forums/sujets/{id}/statut), puis recharge les sujets.
         * @async
         * @param {number} sujetID - Identifiant du sujet.
         * @param {string} statut - Nouveau statut du sujet.
         */
        async changerStatutSujet(sujetID, statut) {
            if (await this.decider(`/forums/sujets/${sujetID}/statut`, statut)) {
                this.chargerSujets();
            }
        },
    },
});
