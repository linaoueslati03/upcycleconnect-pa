/**
 * @file Application Vue de la page « Statistiques » (espace/statistiques.php), réservée aux professionnels.
 * Statistiques et impact (offre Premium, contrôlée par l'API) : objets récupérés, poids réemployé,
 * CO2 évité estimé (poids × facteur sourcé du matériau), achats, stocks disponibles en temps réel par site,
 * alertes de collecte. Un compte Freemium reçoit un refus 403 et voit l'offre Premium à la place.
 * Les graphiques sont dessinés avec Chart.js (chargé par statistiques.php).
 * Routes API appelées : GET /api/categories, GET /api/conteneurs, GET /api/pro/statistiques,
 * GET /api/pro/abonnement, GET et POST /api/pro/alertes, DELETE /api/pro/alertes/{id},
 * POST /api/commandes (abonnement, via demarrerAchat).
 */

/**
 * Couleur de chaque matériau (par code de catégorie) dans le graphique en anneau ;
 * un matériau absent de la table est affiché en gris.
 * @type {Object<string, string>}
 */
const COULEURS_MATERIAU = {
    bois: "#8D6E63",
    metal: "#607D8B",
    textile: "#2E7D32",
    verre: "#81C784",
    plastique: "#F9A825",
};

/**
 * Crée un formulaire d'alerte vide (tous matériaux, tous sites, sans mot-clé).
 * @returns {Object}
 */
const alerteVide = () => ({ categorie_id: null, site: "", mot_cle: "" });

/**
 * Graphiques Chart.js déjà dessinés, par nom, pour pouvoir les détruire avant de les redessiner.
 * Gardés hors des données Vue : un objet Chart rendu réactif par Vue ne fonctionne pas correctement.
 * @type {Map<string, Chart>}
 */
const graphiquesStats = new Map();

/**
 * Dessine (ou redessine) un graphique dans le canvas « graphique-<nom> » ; l'ancien graphique
 * du même nom est détruit d'abord, sinon Chart.js refuse de réutiliser le canvas.
 * Les dates et nombres suivent la langue de l'utilisateur.
 * @param {string} nom - Nom du graphique (« mois » ou « materiaux »).
 * @param {Object} config - Configuration Chart.js (type, données, options).
 * @returns {void}
 */
function dessinerStat(nom, config) {
    graphiquesStats.get(nom)?.destroy();
    const canvas = document.getElementById(`graphique-${nom}`);
    if (!canvas) {
        return;
    }
    config.options = { locale: langueCourante(), responsive: true, maintainAspectRatio: false, ...config.options };
    graphiquesStats.set(nom, new Chart(canvas, config));
}

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `stats` reste null tant que les statistiques ne sont pas chargées,
     * `estFreemium` affiche l'offre Premium, `prixPremium` est remplacé par le prix renvoyé par l'API.
     * @returns {Object}
     */
    data() {
        return {
            stats: null,
            estFreemium: false,
            prixPremium: 20,
            achatEnCours: false,
            categories: [],
            sites: [],
            alertes: [],
            alerteOuverte: false,
            formulaireAlerte: alerteVide(),
            erreurAlerte: "",
            messageAlerte: "",
            erreur: "",
        };
    },

    computed: {
        /**
         * Regroupe les objets disponibles par site de conteneur, avec le total et le détail par matériau.
         * @returns {Array<{site: string, total: number, materiaux: Array<Object>}>}
         */
        stocksParSite() {
            const sites = new Map();
            for (const d of this.stats.disponibles) {
                if (!sites.has(d.site)) {
                    sites.set(d.site, { site: d.site, total: 0, materiaux: [] });
                }
                const site = sites.get(d.site);
                site.total += d.nombre;
                site.materiaux.push(d);
            }
            return [...sites.values()];
        },
    },

    /**
     * Règle la police et la couleur par défaut des graphiques, charge les catégories actives
     * et les sites de conteneurs (pour le formulaire d'alerte), puis les statistiques.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        Chart.defaults.font.family = "Inter, sans-serif";
        Chart.defaults.color = "#4a5160";
        const [categories, conteneurs] = await Promise.all([appelerApi("/categories"), appelerApi("/conteneurs")]);
        if (categories.ok) {
            this.categories = (await categories.json()).filter((c) => c.actif);
        }
        if (conteneurs.ok) {
            this.sites = [...new Set((await conteneurs.json()).map((c) => c.site))].sort();
        }
        this.charger();
    },

    /**
     * Méthodes de la page ; formaterPrix et formaterDate viennent de outils.js.
     */
    methods: {
        formaterPrix,
        formaterDate,

        /**
         * Formate un montant en euros ; contrairement à formaterPrix, un montant nul affiche « 0 € » et non « Gratuit ».
         * @param {number} montant - Montant en euros.
         * @returns {string}
         */
        formaterMontant(montant) {
            return Number(montant).toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Formate un nombre selon la langue de l'utilisateur.
         * @param {number} nombre - Nombre à formater.
         * @param {number} [decimales=0] - Nombre maximal de décimales.
         * @returns {string}
         */
        formaterNombre(nombre, decimales = 0) {
            return Number(nombre).toLocaleString(langueCourante(), { maximumFractionDigits: decimales });
        },

        /**
         * Formate un poids en kg, avec une décimale en dessous de 10 kg.
         * @param {number} kg - Poids.
         * @returns {string}
         */
        formaterKg(kg) {
            return `${this.formaterNombre(kg, kg < 10 ? 1 : 0)} kg`;
        },

        /**
         * Nom traduit d'un matériau (le libellé enregistré sert de repli sans traduction).
         * @param {{code: string, libelle: string}} m - Catégorie de matériau.
         * @returns {string}
         */
        nomMateriau(m) {
            return t("categorie." + m.code, m.libelle);
        },

        /**
         * Charge les statistiques. Un refus 403 signifie un compte Freemium : la page affiche alors l'offre
         * Premium avec son prix. Sinon, charge les alertes et dessine les graphiques une fois le DOM mis à jour.
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            const reponse = await appelerApi("/pro/statistiques");
            if (reponse.status === 403) {
                this.estFreemium = true;
                const abonnement = await appelerApi("/pro/abonnement");
                if (abonnement.ok) {
                    this.prixPremium = (await abonnement.json()).prix_mensuel;
                }
                return;
            }
            if (!reponse.ok) {
                this.erreur = t("commun.erreur_chargement");
                return;
            }
            this.stats = await reponse.json();
            this.chargerAlertes();
            this.$nextTick(() => this.dessiner());
        },

        /**
         * Souscrit l'abonnement premium via le paiement Stripe (demarrerAchat, outils.js).
         * @async
         * @returns {Promise<void>}
         */
        async passerPremium() {
            this.achatEnCours = true;
            const erreur = await demarrerAchat("abonnement", 0);
            if (erreur) {
                this.erreur = erreur;
                this.achatEnCours = false;
            }
        },

        /**
         * Dessine les deux graphiques : par mois, barres du nombre d'objets et courbe du CO2 évité
         * sur deux axes verticaux distincts ; par matériau, anneau du CO2 évité (matériaux sans CO2 exclus).
         * Les mois « AAAA-MM » sont lus en UTC pour ne pas glisser au mois précédent selon le fuseau.
         * @returns {void}
         */
        dessiner() {
            const mois = this.stats.par_mois;
            const kg = (v) => this.formaterKg(v);
            dessinerStat("mois", {
                data: {
                    labels: mois.map((m) => new Date(`${m.mois}-01T00:00:00Z`).toLocaleDateString(langueCourante(), {
                        month: "short", year: "2-digit", timeZone: "UTC",
                    })),
                    datasets: [
                        {
                            type: "line", label: t("statistiques.graphique.co2"), data: mois.map((m) => m.co2_kg),
                            borderColor: "#222b3c", backgroundColor: "#222b3c", tension: 0.3, yAxisID: "co2", order: 0,
                        },
                        {
                            type: "bar", label: t("statistiques.graphique.objets"), data: mois.map((m) => m.nombre),
                            backgroundColor: "#2E7D32", borderRadius: 4, yAxisID: "objets", order: 1,
                        },
                    ],
                },
                options: {
                    interaction: { mode: "index", intersect: false },
                    plugins: {
                        legend: { position: "bottom" },
                        tooltip: { callbacks: { label: (c) => `${c.dataset.label} : ${c.dataset.yAxisID === "co2" ? kg(c.parsed.y) : c.parsed.y}` } },
                    },
                    scales: {
                        objets: { position: "left", beginAtZero: true, ticks: { precision: 0 } },
                        co2: { position: "right", beginAtZero: true, grid: { drawOnChartArea: false }, ticks: { callback: (v) => kg(v) } },
                    },
                },
            });

            const materiaux = this.stats.par_materiau.filter((m) => m.co2_kg > 0);
            dessinerStat("materiaux", {
                type: "doughnut",
                data: {
                    labels: materiaux.map((m) => this.nomMateriau(m)),
                    datasets: [{ data: materiaux.map((m) => m.co2_kg), backgroundColor: materiaux.map((m) => COULEURS_MATERIAU[m.code] || "#9e9e9e"), borderWidth: 2 }],
                },
                options: {
                    cutout: "60%",
                    plugins: { legend: { position: "bottom" }, tooltip: { callbacks: { label: (c) => `${c.label} : ≈ ${kg(c.parsed)}` } } },
                },
            });
        },

        /**
         * Charge les alertes de collecte du professionnel.
         * @async
         * @returns {Promise<void>}
         */
        async chargerAlertes() {
            const reponse = await appelerApi("/pro/alertes");
            if (reponse.ok) {
                this.alertes = await reponse.json();
            }
        },

        /**
         * Résumé lisible d'une alerte : matériau, site et mot-clé éventuel, séparés par « · ».
         * @param {Object} a - Alerte.
         * @returns {string}
         */
        descriptionAlerte(a) {
            const morceaux = [];
            const categorie = this.categories.find((c) => c.id === a.categorie_id);
            morceaux.push(categorie ? this.nomMateriau(categorie) : t("statistiques.alertes.tous_materiaux"));
            morceaux.push(a.site || t("statistiques.alertes.tous_sites"));
            if (a.mot_cle) {
                morceaux.push(t("statistiques.alertes.contenant", { mot: a.mot_cle }));
            }
            return morceaux.join(" · ");
        },

        /**
         * Ouvre le formulaire vide de création d'alerte.
         * @returns {void}
         */
        ouvrirAlerte() {
            this.formulaireAlerte = alerteVide();
            this.erreurAlerte = "";
            this.messageAlerte = "";
            this.alerteOuverte = true;
        },

        /**
         * Crée une alerte de collecte puis recharge la liste.
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerAlerte() {
            this.erreurAlerte = "";
            const reponse = await appelerApi("/pro/alertes", { method: "POST", body: JSON.stringify(this.formulaireAlerte) });
            if (!reponse.ok) {
                this.erreurAlerte = await messageErreur(reponse);
                return;
            }
            this.alerteOuverte = false;
            this.messageAlerte = t("statistiques.alertes.enregistree");
            this.chargerAlertes();
        },

        /**
         * Supprime une alerte et la retire de la liste sans recharger (un échec est silencieux).
         * @async
         * @param {Object} alerte - Alerte à supprimer.
         * @returns {Promise<void>}
         */
        async supprimerAlerte(alerte) {
            const reponse = await appelerApi(`/pro/alertes/${alerte.id}`, { method: "DELETE" });
            if (reponse.ok) {
                this.alertes = this.alertes.filter((a) => a.id !== alerte.id);
            }
        },
    },
});
