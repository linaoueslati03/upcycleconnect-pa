/**
 * @file Validation des offres de la page admin/validations.php (réservée aux administrateurs) :
 * formations, ateliers et événements proposés en attente, à valider ou refuser avec un motif.
 *
 * Routes API appelées :
 * - GET /api/admin/validations : offres en attente ;
 * - PUT /api/validations/{type}/{id} : décision ("valider" ou "refuser") et motif du refus.
 */
demarrerApp({
    /**
     * État de la page : offres en attente, filtre par type, fenêtre de refus (offre et motif),
     * messages d'erreur et de succès.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            offres: [],
            filtreType: "",
            filtres: [
                { nom: "commun.tous", valeur: "" },
                { nom: "admin.validations.formations", valeur: "formation" },
                { nom: "admin.validations.ateliers", valeur: "atelier" },
                { nom: "admin.validations.evenements", valeur: "evenement" },
            ],
            refus: { ouvert: false, offre: null, motif: "" },
            erreur: "",
            succes: "",
        };
    },

    computed: {
        /**
         * Offres correspondant au filtre de type (toutes si aucun filtre).
         *
         * @returns {Array<Object>}
         */
        offresFiltrees() {
            if (!this.filtreType) {
                return this.offres;
            }
            return this.offres.filter((o) => o.type === this.filtreType);
        },
    },

    /**
     * Charge les offres en attente à l'affichage de la page.
     */
    mounted() {
        this.charger();
    },

    methods: {
        /**
         * Met en forme une date (sans l'heure) selon la langue de l'interface.
         *
         * @param {string} date - Date au format ISO.
         * @returns {string} Date lisible.
         */
        formaterDate(date) {
            return new Date(date).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Met en forme une date et une heure selon la langue de l'interface.
         *
         * @param {string} date - Date au format ISO.
         * @returns {string} Date lisible.
         */
        formaterDateHeure(date) {
            return new Date(date).toLocaleString(langueCourante(), {
                day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        /**
         * Compte les offres d'un type, pour les compteurs des filtres.
         *
         * @param {string} type - "formation", "atelier", "evenement", ou "" pour toutes.
         * @returns {number}
         */
        compter(type) {
            if (!type) {
                return this.offres.length;
            }
            return this.offres.filter((o) => o.type === type).length;
        },

        /**
         * Recharge la liste des offres en attente.
         *
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            const reponse = await appelerApi("/admin/validations");
            if (!reponse.ok) {
                this.erreur = t("admin.validations.erreur_chargement");
                return;
            }
            this.offres = await reponse.json();
        },

        /**
         * Ouvre la fenêtre de refus pour saisir le motif.
         *
         * @param {Object} offre - Offre à refuser.
         */
        commencerRefus(offre) {
            this.erreur = "";
            this.refus = { ouvert: true, offre, motif: "" };
        },

        /**
         * Ferme la fenêtre de refus.
         */
        annulerRefus() {
            this.refus.ouvert = false;
        },

        /**
         * Envoie la décision sur une offre ; le motif n'est transmis qu'en cas de refus.
         * Affiche un message de succès puis recharge la liste.
         *
         * @async
         * @param {Object} offre - Offre concernée (type et id utilisés dans la route).
         * @param {string} decision - "valider" ou "refuser".
         * @returns {Promise<void>}
         */
        async decider(offre, decision) {
            this.erreur = "";
            this.succes = "";
            const reponse = await appelerApi(`/validations/${offre.type}/${offre.id}`, {
                method: "PUT",
                body: JSON.stringify({ decision, motif: decision === "refuser" ? this.refus.motif : "" }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            const message = decision === "valider" ? "admin.validations.validee" : "admin.validations.refusee";
            this.succes = t(message, { titre: offre.titre });
            this.annulerRefus();
            this.charger();
        },
    },
});
