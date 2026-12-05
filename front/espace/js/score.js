/**
 * @file Application Vue de la page « Mon score » (espace/score.php), réservée aux particuliers :
 * affiche l'Upcycling Score, l'historique des points gagnés et le barème.
 * Routes API appelées : GET /api/moi/score (points, kg de déchets et CO2 évités), GET /api/moi/score/historique, GET /api/score/bareme.
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page.
     * @returns {{score: number, historique: Array<Object>, bareme: Array<Object>, erreur: string}}
     */
    data() {
        return {
            score: 0,
            // Impact écologique : kg de déchets évités et kg de CO2 évité (dépôts récupérés).
            poidsKg: 0,
            co2Kg: 0,
            historique: [],
            bareme: [],
            erreur: "",
        };
    },

    /**
     * Charge en parallèle le score, l'historique et le barème ; si une seule des trois requêtes
     * échoue, un message d'erreur remplace l'affichage.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        const [reponseScore, reponseHistorique, reponseBareme] = await Promise.all([
            appelerApi("/moi/score"),
            appelerApi("/moi/score/historique"),
            appelerApi("/score/bareme"),
        ]);
        if (!reponseScore.ok || !reponseHistorique.ok || !reponseBareme.ok) {
            this.erreur = t("score.erreur_chargement");
            return;
        }
        const donneesScore = await reponseScore.json();
        this.score = donneesScore.upcycling_score;
        this.poidsKg = donneesScore.poids_kg;
        this.co2Kg = donneesScore.co2_kg;
        this.historique = await reponseHistorique.json();
        this.bareme = await reponseBareme.json();
    },

    /**
     * Méthodes exposées au gabarit (fonction de formatage de outils.js).
     */
    methods: {
        formaterDate,

        /**
         * Poids arrondi à 0,1 près, écrit dans la langue de l'utilisateur (ex. « 12,5 »).
         * @param {number} kg - Poids en kilogrammes.
         * @returns {string}
         */
        formaterKg(kg) {
            return Number(kg).toLocaleString(langueCourante(), { maximumFractionDigits: 1 });
        },
    },
});
