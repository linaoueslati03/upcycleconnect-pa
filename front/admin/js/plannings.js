/**
 * @file Vue d'ensemble des plannings de la page admin/plannings.php (réservée aux administrateurs) :
 * séances animées ou suivies par chaque personne, avec filtres par type de participation,
 * par date (à venir seulement) et recherche par nom. Un clic sur un titre ouvre la fiche de détail de l'offre.
 *
 * Routes API appelées : GET /api/admin/plannings, puis GET /api/formations|ateliers|evenements/{id} pour la fiche.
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
            // Offre affichée dans la fenêtre de détail <fiche-offre> (null : fenêtre fermée)
            ficheOuverte: null,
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
         * Ouvre la fiche de détail de l'offre d'une ligne. Le planning ne contient que le titre, la date et le
         * lieu : l'offre complète est chargée depuis l'API (chargerOffre, dans assets/js/fiche-offre.js).
         *
         * @async
         * @param {Object} entree - Ligne du planning cliquée.
         * @returns {Promise<void>}
         */
        async ouvrirFiche(entree) {
            const offre = await chargerOffre(entree.type, entree.offre_id);
            if (offre === null) {
                this.erreur = t("admin.plannings.erreur_chargement");
                return;
            }
            this.ficheOuverte = offre;
        },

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
