/**
 * @file Vue d'ensemble des plannings de la page admin/plannings.php (réservée aux administrateurs) :
 * séances animées ou suivies par chaque personne, avec filtres par type de participation,
 * par date (à venir seulement) et recherche par nom.
 *
 * Route API appelée : GET /api/admin/plannings.
 */
demarrerApp({
    /**
     * État de la page : entrées du planning, filtres (participation, à venir, recherche) et erreur.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            entrees: [],
            erreur: "",
            participation: "",
            aVenirSeulement: true,
            recherche: "",
            filtres: [
                { nom: "commun.tous", valeur: "" },
                { nom: "admin.plannings.anime", valeur: "anime" },
                { nom: "admin.plannings.inscrit", valeur: "inscrit" },
            ],
        };
    },

    computed: {
        /**
         * Entrées correspondant aux filtres : type de participation (animé ou inscrit),
         * date de début future si « à venir » est coché, nom contenant le mot cherché (sans casse).
         *
         * @returns {Array<Object>}
         */
        entreesFiltrees() {
            const maintenant = new Date();
            const motCle = this.recherche.toLowerCase();
            return this.entrees.filter((e) =>
                (!this.participation || e.participation === this.participation) &&
                (!this.aVenirSeulement || new Date(e.date_debut) >= maintenant) &&
                e.personne.toLowerCase().includes(motCle)
            );
        },
    },

    /**
     * Charge les plannings à l'affichage de la page.
     *
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        const reponse = await appelerApi("/admin/plannings");
        if (!reponse.ok) {
            this.erreur = t("admin.plannings.erreur_chargement");
            return;
        }
        this.entrees = await reponse.json();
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
    },
});
