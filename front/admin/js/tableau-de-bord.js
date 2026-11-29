/**
 * @file Tableau de bord de l'administration, page admin/tableau-de-bord.php (réservée aux
 * administrateurs). Utilise periodeRaccourci de periode.js (chargé avant) et Chart.js.
 * Affiche, pour la période choisie, les indicateurs financiers et d'activité comparés à la
 * période précédente de même durée, les éléments en attente de traitement et trois graphiques
 * (finances par mois, activité par mois, revenus par source).
 *
 * Route API appelée : GET /api/admin/tableau-de-bord?debut=…&fin=….
 */

/**
 * Palette des graphiques (couleurs de la charte du site).
 *
 * @type {Object<string, string>}
 */
const COULEURS_TABLEAU = {
    vert: "#2E7D32",
    vertClair: "#81C784",
    nuit: "#222b3c",
    bleuClair: "#8E8BB8",
    beige: "#c9c1b1",
    orange: "#F9A825",
    marron: "#8D6E63",
    rouge: "#c62828",
};
/**
 * Couleur de chaque source de revenu dans le graphique en anneau.
 *
 * @type {Object<string, string>}
 */
const COULEUR_SOURCE = {
    abonnement: COULEURS_TABLEAU.vert,
    vente: COULEURS_TABLEAU.vertClair,
    publicite: COULEURS_TABLEAU.orange,
    formation: COULEURS_TABLEAU.nuit,
    atelier: COULEURS_TABLEAU.bleuClair,
    evenement: COULEURS_TABLEAU.marron,
};
/**
 * Indicateurs financiers comparés à la période précédente. Pour les charges, une hausse
 * est une mauvaise nouvelle : la couleur de l'évolution est inversée (hausseNegative).
 *
 * @type {Array<Object>}
 */
const KPI_FINANCES = [
    { cle: "revenus" },
    { cle: "charges", hausseNegative: true },
    { cle: "resultat" },
];
/**
 * Clés des indicateurs d'activité renvoyés par l'API.
 *
 * @type {Array<string>}
 */
const KPI_ACTIVITE = ["nouveaux_acteurs", "acteurs_actifs", "annonces", "depots", "inscriptions"];
/**
 * Éléments en attente de traitement, avec la page de l'administration où les traiter.
 *
 * @type {Array<Object>}
 */
const A_TRAITER = [
    { cle: "offres_a_valider", lien: "validations" },
    { cle: "annonces_a_valider", lien: "annonces" },
    { cle: "sujets_a_moderer", lien: "moderation" },
    { cle: "signalements", lien: "moderation" },
    { cle: "conteneurs_maintenance", lien: "conteneurs" },
];
/**
 * Graphiques Chart.js déjà dessinés, par nom, pour pouvoir les détruire avant de les redessiner.
 *
 * @type {Map<string, Object>}
 */
const graphiquesTableau = new Map();

/**
 * Dessine (ou redessine) un graphique dans le canevas id="graphique-{nom}". L'ancien graphique
 * est détruit d'abord, sans quoi Chart.js refuse de réutiliser le canevas. Les options
 * communes (langue, taille adaptative) sont ajoutées à celles de la configuration.
 *
 * @param {string} nom - Nom du graphique ("finances", "activite" ou "sources").
 * @param {Object} config - Configuration Chart.js (type, data, options).
 */
function dessinerGraphique(nom, config) {
    graphiquesTableau.get(nom)?.destroy();
    const canvas = document.getElementById(`graphique-${nom}`);
    if (!canvas) {
        return;
    }
    config.options = { locale: langueCourante(), responsive: true, maintainAspectRatio: false, ...config.options };
    graphiquesTableau.set(nom, new Chart(canvas, config));
}

demarrerApp({
    /**
     * État de la page : période (30 derniers jours par défaut), raccourcis proposés et actif,
     * données du tableau de bord, erreur et numéro de la dernière requête.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            periode: periodeRaccourci("30_jours"),
            raccourcis: ["30_jours", "mois_courant", "annee_courante", "12_mois"],
            raccourciActif: "30_jours",
            tableau: null,
            erreur: "",
            numeroRequete: 0,
        };
    },

    computed: {
        /**
         * Cartes des indicateurs financiers avec leur évolution, plus le revenu mensuel récurrent
         * (abonnements et campagnes actifs), qui n'a pas d'évolution.
         *
         * @returns {Array<Object>}
         */
        kpiFinances() {
            const { actuel, precedent } = this.tableau;
            return [
                ...KPI_FINANCES.map(({ cle, hausseNegative }) => ({
                    cle,
                    valeur: actuel[cle],
                    evolution: this.evolution(actuel[cle], precedent[cle], hausseNegative),
                })),
                {
                    cle: "recurrent",
                    valeur: this.tableau.revenu_mensuel_recurrent,
                    detail: this.$t("admin.finances.recurrent_detail", {
                        abonnes: this.tableau.abonnes_actifs, campagnes: this.tableau.campagnes_actives,
                    }),
                },
            ];
        },

        /**
         * Cartes des indicateurs d'activité avec leur évolution.
         *
         * @returns {Array<Object>}
         */
        kpiActivite() {
            const { actuel, precedent } = this.tableau;
            return KPI_ACTIVITE.map((cle) => ({
                cle,
                valeur: actuel[cle],
                evolution: this.evolution(actuel[cle], precedent[cle], false),
            }));
        },

        /**
         * Éléments à traiter avec leur nombre.
         *
         * @returns {Array<Object>}
         */
        elementsATraiter() {
            return A_TRAITER.map((element) => ({ ...element, nombre: this.tableau.a_traiter[element.cle] }));
        },

        /**
         * Nombre total d'éléments en attente de traitement.
         *
         * @returns {number}
         */
        totalATraiter() {
            return this.elementsATraiter.reduce((total, element) => total + element.nombre, 0);
        },
    },

    /**
     * Met en évidence le raccourci qui correspond aux dates saisies (aucun si la période est personnalisée).
     */
    watch: {
        periode: {
            deep: true,
            handler() {
                const choisi = this.raccourcis.find((r) => {
                    const p = periodeRaccourci(r);
                    return p.debut === this.periode.debut && p.fin === this.periode.fin;
                });
                this.raccourciActif = choisi || "";
            },
        },
    },

    /**
     * Règle la police et la couleur par défaut des graphiques puis charge le tableau de bord.
     */
    mounted() {
        Chart.defaults.font.family = "Inter, sans-serif";
        Chart.defaults.color = "#4a5160";
        this.charger();
    },

    methods: {
        /**
         * Met en forme un montant en euros selon la langue de l'interface.
         *
         * @param {number} montant - Montant en euros.
         * @returns {string}
         */
        formaterMontant(montant) {
            return montant.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Met en forme un nombre selon la langue de l'interface.
         *
         * @param {number} nombre - Nombre à afficher.
         * @returns {string}
         */
        formaterNombre(nombre) {
            return nombre.toLocaleString(langueCourante());
        },

        /**
         * Met en forme une date AAAA-MM-JJ, interprétée en UTC pour éviter un décalage d'un jour.
         *
         * @param {string} date - Date au format AAAA-MM-JJ.
         * @returns {string}
         */
        formaterDate(date) {
            return new Date(`${date}T00:00:00Z`).toLocaleDateString(langueCourante(), {
                day: "numeric", month: "short", year: "numeric", timeZone: "UTC",
            });
        },

        /**
         * Met en forme un mois en abrégé pour les axes des graphiques (ex. « mars 26 »).
         *
         * @param {string} mois - Mois au format AAAA-MM.
         * @returns {string}
         */
        formaterMois(mois) {
            return new Date(`${mois}-01T00:00:00Z`).toLocaleDateString(langueCourante(), {
                month: "short", year: "2-digit", timeZone: "UTC",
            });
        },

        /**
         * Met en forme le mois d'une date en toutes lettres (ex. « mars 2026 »).
         *
         * @param {string} date - Date au format AAAA-MM-JJ.
         * @returns {string}
         */
        formaterMoisDate(date) {
            return new Date(`${date}T00:00:00Z`).toLocaleDateString(langueCourante(), {
                month: "long", year: "numeric", timeZone: "UTC",
            });
        },

        /**
         * Calcule l'évolution d'un indicateur par rapport à la période précédente de même durée,
         * arrondie au pour cent. La classe "positive" ou "negative" tient compte de hausseNegative.
         *
         * @param {number} actuel - Valeur de la période choisie.
         * @param {number} precedent - Valeur de la période précédente.
         * @param {boolean} hausseNegative - Vrai si une hausse est une mauvaise nouvelle (charges).
         * @returns {?Object} Flèche, texte, description accessible et classe CSS ; null si la valeur
         *   précédente est nulle (pas de pourcentage calculable).
         */
        evolution(actuel, precedent, hausseNegative) {
            if (!precedent) {
                return null;
            }
            const variation = ((actuel - precedent) / Math.abs(precedent)) * 100;
            const arrondi = Math.round(variation);
            if (arrondi === 0) {
                const texte = this.$t("admin.tableau_de_bord.stable");
                return { fleche: "=", texte, description: texte, classe: "stable" };
            }
            const hausse = arrondi > 0;
            const texte = `${hausse ? "+" : ""}${arrondi.toLocaleString(langueCourante())} %`;
            return {
                fleche: hausse ? "▲" : "▼",
                texte,
                description: this.$t("admin.tableau_de_bord.vs_precedent", { variation: texte }),
                classe: hausse !== Boolean(hausseNegative) ? "positive" : "negative",
            };
        },

        /**
         * Applique une période prédéfinie et recharge le tableau de bord.
         *
         * @param {string} raccourci - Nom du raccourci (voir periodeRaccourci).
         */
        choisirRaccourci(raccourci) {
            this.periode = periodeRaccourci(raccourci);
            this.charger();
        },

        /**
         * Charge le tableau de bord de la période puis dessine les graphiques une fois le DOM
         * mis à jour. Seule la dernière requête lancée est prise en compte.
         *
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            this.erreur = "";
            const numero = ++this.numeroRequete;
            const parametres = new URLSearchParams(this.periode);
            try {
                const reponse = await appelerApi(`/admin/tableau-de-bord?${parametres}`);
                const donnees = await reponse.json();
                if (numero !== this.numeroRequete) {
                    return;
                }
                if (!reponse.ok) {
                    this.erreur = donnees.erreur || this.$t("commun.erreur_chargement");
                    return;
                }
                this.tableau = donnees;
                this.$nextTick(() => this.dessiner());
            } catch (erreur) {
                if (numero === this.numeroRequete) {
                    this.erreur = this.$t("commun.erreur_chargement");
                }
            }
        },

        /**
         * Dessine les trois graphiques : finances par mois (barres de revenus et charges, courbe
         * du résultat), activité par mois (courbes) et revenus par source (anneau, sources à zéro exclues).
         */
        dessiner() {
            const t = this.tableau;
            const euros = (valeur) => this.formaterMontant(valeur);

            dessinerGraphique("finances", {
                data: {
                    labels: t.finances_par_mois.map((m) => this.formaterMois(m.mois)),
                    datasets: [
                        {
                            type: "line", label: this.$t("admin.tableau_de_bord.kpi.resultat"),
                            data: t.finances_par_mois.map((m) => m.resultat),
                            borderColor: COULEURS_TABLEAU.nuit, backgroundColor: COULEURS_TABLEAU.nuit,
                            tension: 0.3, pointRadius: 3, order: 0,
                        },
                        {
                            type: "bar", label: this.$t("admin.tableau_de_bord.kpi.revenus"),
                            data: t.finances_par_mois.map((m) => m.revenus),
                            backgroundColor: COULEURS_TABLEAU.vert, borderRadius: 4, order: 1,
                        },
                        {
                            type: "bar", label: this.$t("admin.tableau_de_bord.kpi.charges"),
                            data: t.finances_par_mois.map((m) => m.charges),
                            backgroundColor: COULEURS_TABLEAU.beige, borderRadius: 4, order: 1,
                        },
                    ],
                },
                options: {
                    interaction: { mode: "index", intersect: false },
                    plugins: {
                        legend: { position: "bottom" },
                        tooltip: { callbacks: { label: (c) => `${c.dataset.label} : ${euros(c.parsed.y)}` } },
                    },
                    scales: {
                        y: {
                            ticks: {
                                callback: (valeur) => valeur.toLocaleString(langueCourante(), {
                                    style: "currency", currency: "EUR", maximumFractionDigits: 0,
                                }),
                            },
                        },
                    },
                },
            });

            const series = [
                ["nouveaux_acteurs", COULEURS_TABLEAU.vert],
                ["annonces", COULEURS_TABLEAU.orange],
                ["depots", COULEURS_TABLEAU.marron],
                ["inscriptions", COULEURS_TABLEAU.nuit],
            ];
            dessinerGraphique("activite", {
                type: "line",
                data: {
                    labels: t.activite_par_mois.map((m) => this.formaterMois(m.mois)),
                    datasets: series.map(([cle, couleur]) => ({
                        label: this.$t(`admin.tableau_de_bord.kpi.${cle}`),
                        data: t.activite_par_mois.map((m) => m[cle]),
                        borderColor: couleur, backgroundColor: couleur, tension: 0.3, pointRadius: 2,
                    })),
                },
                options: {
                    interaction: { mode: "index", intersect: false },
                    plugins: { legend: { position: "bottom" } },
                    scales: { y: { beginAtZero: true, ticks: { precision: 0 } } },
                },
            });

            const sources = t.revenus_par_source.filter((s) => s.revenu > 0);
            dessinerGraphique("sources", {
                type: "doughnut",
                data: {
                    labels: sources.map((s) => this.$t(`admin.finances.source.${s.source}`)),
                    datasets: [{
                        data: sources.map((s) => s.revenu),
                        backgroundColor: sources.map((s) => COULEUR_SOURCE[s.source]),
                        borderWidth: 2,
                    }],
                },
                options: {
                    cutout: "62%",
                    plugins: {
                        legend: { position: "bottom" },
                        tooltip: {
                            callbacks: {
                                label: (c) => `${c.label} : ${euros(c.parsed)} (${Math.round((c.parsed / t.actuel.revenus) * 100)} %)`,
                            },
                        },
                    },
                },
            });
        },
    },
});
