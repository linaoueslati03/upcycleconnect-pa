/**
 * @file Reporting de l'administration, page admin/reporting.php (réservée aux administrateurs).
 * Utilise periodeRaccourci de periode.js (chargé avant) et Chart.js. Trois onglets :
 * acteurs (répartitions et évolution sur la période), prestations (inscriptions par mois,
 * taux de réinscription, prestations les plus suivies) et prédictions (prochaine action
 * prédite pour chaque acteur par l'arbre de décision du module Sciences, avec l'explication
 * du chemin suivi dans l'arbre). L'onglet et l'acteur à expliquer peuvent être donnés dans
 * l'adresse (?onglet=predictions&acteur=…).
 *
 * Routes API appelées :
 * - GET /api/admin/reporting/acteurs?debut=…&fin=… ;
 * - GET /api/admin/reporting/prestations?debut=…&fin=…&type=… ;
 * - GET /api/admin/predictions?page=…&classe=…&role=… ;
 * - GET /api/admin/predictions/{id} : prédiction détaillée d'un acteur.
 */

/**
 * Palette des graphiques.
 *
 * @type {Object<string, string>}
 */
const COULEURS = {
    vert: "#2E7D32",
    vertClair: "#81C784",
    bleu: "#080341",
    bleuClair: "#8E8BB8",
    rouge: "#c62828",
};
/**
 * Clés des totaux affichés en tête de l'onglet acteurs.
 *
 * @type {Array<string>}
 */
const TOTAUX = ["acteurs", "particuliers", "professionnels", "nouveaux_periode", "actifs_periode"];
/**
 * Types de prestation proposés dans le filtre de l'onglet prestations.
 *
 * @type {Array<string>}
 */
const TYPES_PRESTATION = ["formation", "atelier", "evenement"];
/**
 * Couleur de chaque type de prestation.
 *
 * @type {Object<string, string>}
 */
const COULEUR_TYPE = { formation: COULEURS.vert, atelier: COULEURS.bleuClair, evenement: COULEURS.bleu };
/**
 * Classes que l'arbre de décision peut prédire (prochaine action d'un acteur).
 *
 * @type {Array<string>}
 */
const CLASSES_PREDICTION = ["formation", "atelier", "evenement", "depot", "achat_annonce", "premium"];
/**
 * Couleur de chaque classe prédite (reprend celles des types de prestation).
 *
 * @type {Object<string, string>}
 */
const COULEUR_CLASSE = { ...COULEUR_TYPE, depot: "#8D6E63", achat_annonce: "#F9A825", premium: COULEURS.rouge };
/**
 * Rôles concernés par les prédictions.
 *
 * @type {Array<string>}
 */
const ROLES_ACTEUR = ["particulier", "professionnel"];
/**
 * Variables de l'arbre qui ne prennent que des valeurs entières (en plus des variables nb_…) :
 * leur seuil est affiché comme un nombre entier (« 2 au plus », « au moins 3 »).
 *
 * @type {Array<string>}
 */
const VARIABLES_ENTIERES = ["anciennete_jours", "upcycling_score", "jours_depuis_derniere_demande"];
/**
 * Graphiques Chart.js déjà dessinés, par nom, pour pouvoir les détruire avant de les redessiner.
 *
 * @type {Map<string, Object>}
 */
const graphiques = new Map();

/**
 * Dessine (ou redessine) un graphique dans le canevas id="graphique-{nom}". L'ancien graphique
 * est détruit d'abord, sans quoi Chart.js refuse de réutiliser le canevas.
 *
 * @param {string} nom - Nom du graphique.
 * @param {Object} config - Configuration Chart.js ; les options communes y sont ajoutées.
 */
function dessiner(nom, config) {
    const ancien = graphiques.get(nom);
    if (ancien) {
        ancien.destroy();
    }
    const canvas = document.getElementById(`graphique-${nom}`);
    if (!canvas) {
        return;
    }
    config.options = { locale: langueCourante(), responsive: true, maintainAspectRatio: false, ...config.options };
    graphiques.set(nom, new Chart(canvas, config));
}

/**
 * Détruit tous les graphiques (au changement d'onglet, leurs canevas disparaissent).
 */
function viderGraphiques() {
    graphiques.forEach((graphique) => graphique.destroy());
    graphiques.clear();
}

/**
 * Construit la configuration d'un diagramme en barres simple, sans légende, axe des nombres
 * entiers partant de zéro.
 *
 * @param {Array<string>} libelles - Libellés des barres.
 * @param {Array<number>} valeurs - Valeurs des barres.
 * @param {(string|Array<string>)} couleurs - Une couleur commune ou une couleur par barre.
 * @returns {Object} Configuration Chart.js.
 */
function barresSimples(libelles, valeurs, couleurs) {
    return {
        type: "bar",
        data: { labels: libelles, datasets: [{ data: valeurs, backgroundColor: couleurs }] },
        options: {
            plugins: { legend: { display: false } },
            scales: { y: { beginAtZero: true, ticks: { precision: 0 } } },
        },
    };
}

demarrerApp({
    /**
     * État de la page : période (12 derniers mois par défaut), onglet actif, noms des graphiques
     * de chaque onglet, données reçues, filtres et page des prédictions, détail de la prédiction
     * expliquée et erreur.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            periode: periodeRaccourci("12_mois"),
            raccourcis: ["12_mois", "mois_courant", "annee_courante"],
            onglets: ["acteurs", "prestations", "predictions"],
            onglet: "acteurs",
            totaux: TOTAUX,
            graphiquesEtat: ["role", "statut", "abonnement", "score"],
            graphiquesPeriode: ["nouveaux", "sites"],
            acteurs: null,
            typesPrestation: TYPES_PRESTATION,
            typePrestation: "",
            graphiquesPrestations: ["mois", "reinscription", "top"],
            prestations: null,
            classesPrediction: CLASSES_PREDICTION,
            rolesActeur: ROLES_ACTEUR,
            filtrePrediction: { classe: "", role: "" },
            pagePredictions: 1,
            predictions: null,
            detail: null,
            erreur: "",
        };
    },

    computed: {
        /**
         * Nombre de pages de la liste des prédictions (au moins une).
         *
         * @returns {number}
         */
        nombrePagesPredictions() {
            if (!this.predictions) {
                return 1;
            }
            return Math.max(1, Math.ceil(this.predictions.total / this.predictions.par_page));
        },
    },

    /**
     * Règle le style par défaut des graphiques, choisit l'onglet indiqué dans l'adresse et le charge ;
     * si un acteur est indiqué sur l'onglet prédictions, affiche directement l'explication de sa prédiction.
     */
    mounted() {
        Chart.defaults.font.family = "Inter, sans-serif";
        Chart.defaults.color = "#4a5160";
        const parametres = new URLSearchParams(window.location.search);
        if (this.onglets.includes(parametres.get("onglet"))) {
            this.onglet = parametres.get("onglet");
        }
        this.chargerOnglet();
        const acteur = Number(parametres.get("acteur"));
        if (this.onglet === "predictions" && acteur > 0) {
            this.expliquer(acteur);
        }
    },

    methods: {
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
         * Met en forme un mois pour les axes des graphiques.
         *
         * @param {string} mois - Mois au format AAAA-MM.
         * @returns {string}
         */
        formaterMois(mois) {
            return new Date(`${mois}-01T00:00:00Z`).toLocaleDateString(langueCourante(), {
                month: "short", year: "numeric", timeZone: "UTC",
            });
        },

        /**
         * Met en forme un pourcentage (ex. 12.5 pour 12,5 %), ou un tiret si la valeur est absente.
         *
         * @param {?number} valeur - Valeur en pourcentage.
         * @returns {string}
         */
        formaterPourcentage(valeur) {
            if (valeur === null || valeur === undefined) {
                return "—";
            }
            return (valeur / 100).toLocaleString(langueCourante(), { style: "percent", maximumFractionDigits: 1 });
        },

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
         * Construit les paramètres d'adresse de la période choisie, complétés si besoin.
         *
         * @param {Object} [supplement={}] - Paramètres supplémentaires.
         * @returns {URLSearchParams}
         */
        parametresPeriode(supplement = {}) {
            return new URLSearchParams({ debut: this.periode.debut, fin: this.periode.fin, ...supplement });
        },

        /**
         * Extrait le message d'erreur d'une réponse de l'API, avec un message générique
         * si le corps n'est pas du JSON.
         *
         * @async
         * @param {Response} reponse - Réponse en erreur.
         * @returns {Promise<string>} Message à afficher.
         */
        async lireErreur(reponse) {
            try {
                return (await reponse.json()).erreur || t("commun.erreur");
            } catch (erreur) {
                return t("commun.erreur");
            }
        },

        /**
         * Charge les statistiques des acteurs de la période puis dessine leurs graphiques
         * une fois les canevas affichés.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerActeurs() {
            const reponse = await appelerApi(`/admin/reporting/acteurs?${this.parametresPeriode()}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.acteurs = await reponse.json();
            await this.$nextTick();
            this.dessinerActeurs();
        },

        /**
         * Dessine les graphiques de l'onglet acteurs : répartition par rôle, statut, abonnement,
         * distribution du score d'upcycling, nouveaux acteurs par mois et activité par site.
         */
        dessinerActeurs() {
            const a = this.acteurs;
            const libelles = (liste, prefixe) => liste.map((c) => t(`admin.reporting.${prefixe}.${c.libelle}`));
            const nombres = (liste) => liste.map((c) => c.nombre);

            dessiner("role", {
                type: "doughnut",
                data: {
                    labels: libelles(a.par_role, "role"),
                    datasets: [{ data: nombres(a.par_role), backgroundColor: [COULEURS.vert, COULEURS.bleu] }],
                },
                options: { plugins: { legend: { position: "bottom" } } },
            });

            dessiner("statut", barresSimples(
                libelles(a.par_statut, "statut"), nombres(a.par_statut), [COULEURS.vert, COULEURS.rouge],
            ));

            dessiner("abonnement", barresSimples(
                libelles(a.par_abonnement, "abonnement"), nombres(a.par_abonnement), [COULEURS.bleuClair, COULEURS.vert],
            ));

            const score = barresSimples(
                a.distribution_score.map((c) => c.libelle), nombres(a.distribution_score), COULEURS.vert,
            );
            score.options.scales.x = { title: { display: true, text: t("admin.reporting.points") } };
            dessiner("score", score);

            dessiner("nouveaux", {
                type: "line",
                data: {
                    labels: a.nouveaux_par_mois.map((m) => this.formaterMois(m.mois)),
                    datasets: [
                        {
                            label: t("admin.reporting.role.particulier"),
                            data: a.nouveaux_par_mois.map((m) => m.particuliers),
                            borderColor: COULEURS.vert,
                            backgroundColor: COULEURS.vert,
                            tension: 0.3,
                        },
                        {
                            label: t("admin.reporting.role.professionnel"),
                            data: a.nouveaux_par_mois.map((m) => m.professionnels),
                            borderColor: COULEURS.bleu,
                            backgroundColor: COULEURS.bleu,
                            tension: 0.3,
                        },
                    ],
                },
                options: {
                    plugins: { legend: { position: "bottom" } },
                    scales: { y: { beginAtZero: true, ticks: { precision: 0 } } },
                },
            });

            dessiner("sites", {
                type: "bar",
                data: {
                    labels: a.activite_par_site.map((s) => (s.site === "autre" ? t("admin.reporting.site_autre") : s.site)),
                    datasets: [
                        {
                            label: t("admin.reporting.demandes"),
                            data: a.activite_par_site.map((s) => s.demandes),
                            backgroundColor: COULEURS.vert,
                        },
                        {
                            label: t("admin.reporting.acteurs_distincts"),
                            data: a.activite_par_site.map((s) => s.acteurs),
                            backgroundColor: COULEURS.bleuClair,
                        },
                    ],
                },
                options: {
                    indexAxis: "y",
                    plugins: { legend: { position: "bottom" } },
                    scales: { x: { beginAtZero: true, ticks: { precision: 0 } } },
                },
            });
        },

        /**
         * Charge les statistiques des prestations de la période (éventuellement d'un seul type)
         * puis dessine leurs graphiques.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerPrestations() {
            this.erreur = "";
            const supplement = this.typePrestation ? { type: this.typePrestation } : {};
            const reponse = await appelerApi(`/admin/reporting/prestations?${this.parametresPeriode(supplement)}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.prestations = await reponse.json();
            await this.$nextTick();
            this.dessinerPrestations();
        },

        /**
         * Dessine les graphiques de l'onglet prestations : inscriptions par mois empilées par type,
         * taux de réinscription par type et dix prestations les plus suivies.
         */
        dessinerPrestations() {
            const p = this.prestations;
            const types = p.type ? [p.type] : TYPES_PRESTATION;
            const nomType = (type) => t(`admin.reporting.prestations.type.${type}`);

            dessiner("mois", {
                type: "bar",
                data: {
                    labels: p.par_mois.map((m) => this.formaterMois(m.mois)),
                    datasets: types.map((type) => ({
                        label: nomType(type),
                        data: p.par_mois.map((m) => m[type]),
                        backgroundColor: COULEUR_TYPE[type],
                    })),
                },
                options: {
                    plugins: { legend: { position: "bottom" } },
                    scales: { x: { stacked: true }, y: { stacked: true, beginAtZero: true, ticks: { precision: 0 } } },
                },
            });

            const reinscription = barresSimples(
                p.par_type.map((s) => nomType(s.type)),
                p.par_type.map((s) => s.taux_reinscription ?? 0),
                p.par_type.map((s) => COULEUR_TYPE[s.type]),
            );
            reinscription.options.scales.y = {
                beginAtZero: true,
                ticks: { callback: (valeur) => this.formaterPourcentage(valeur) },
            };
            reinscription.options.plugins.tooltip = {
                callbacks: { label: (contexte) => this.formaterPourcentage(contexte.parsed.y) },
            };
            dessiner("reinscription", reinscription);

            const top = p.prestations.slice(0, 10);
            dessiner("top", {
                type: "bar",
                data: {
                    labels: top.map((s) => s.titre),
                    datasets: [{
                        label: t("admin.reporting.prestations.colonne.inscriptions"),
                        data: top.map((s) => s.inscriptions),
                        backgroundColor: top.map((s) => COULEUR_TYPE[s.type]),
                    }],
                },
                options: {
                    indexAxis: "y",
                    plugins: {
                        legend: { display: false },
                        tooltip: { callbacks: { afterLabel: (contexte) => nomType(top[contexte.dataIndex].type) } },
                    },
                    scales: { x: { beginAtZero: true, ticks: { precision: 0 } } },
                },
            });
        },

        /**
         * Couleur d'une classe prédite.
         *
         * @param {string} classe - Classe prédite.
         * @returns {string} Couleur hexadécimale.
         */
        couleurClasse(classe) {
            return COULEUR_CLASSE[classe];
        },

        /**
         * Libellé traduit d'une classe prédite.
         *
         * @param {string} classe - Classe prédite.
         * @returns {string}
         */
        nomClasse(classe) {
            return t(`admin.reporting.predictions.classe.${classe}`);
        },

        /**
         * Met en forme une probabilité comprise entre 0 et 1 en pourcentage.
         *
         * @param {number} probabilite - Probabilité entre 0 et 1.
         * @returns {string}
         */
        formaterProbabilite(probabilite) {
            return this.formaterPourcentage(probabilite * 100);
        },

        /**
         * Met en forme la date de version du modèle de prédiction (date seule, sans l'heure).
         *
         * @param {string} version - Date au format ISO.
         * @returns {string}
         */
        formaterDateHeure(version) {
            return new Date(version).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Charge une page de prédictions filtrées par classe et par rôle, puis dessine
         * la répartition des classes prédites.
         *
         * @async
         * @param {number} [page=1] - Numéro de page.
         * @returns {Promise<void>}
         */
        async chargerPredictions(page = 1) {
            this.erreur = "";
            this.pagePredictions = page;
            const parametres = new URLSearchParams({ page });
            if (this.filtrePrediction.classe) {
                parametres.set("classe", this.filtrePrediction.classe);
            }
            if (this.filtrePrediction.role) {
                parametres.set("role", this.filtrePrediction.role);
            }
            const reponse = await appelerApi(`/admin/predictions?${parametres}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.predictions = await reponse.json();
            await this.$nextTick();
            dessiner("repartition", barresSimples(
                this.predictions.repartition.map((c) => this.nomClasse(c.libelle)),
                this.predictions.repartition.map((c) => c.nombre),
                this.predictions.repartition.map((c) => COULEUR_CLASSE[c.libelle]),
            ));
        },

        /**
         * Applique les filtres de prédiction en revenant à la première page.
         */
        filtrerPredictions() {
            this.chargerPredictions(1);
        },

        /**
         * Affiche le détail de la prédiction d'un acteur (variables, probabilités, chemin dans l'arbre)
         * et fait défiler la page jusqu'à ce détail.
         *
         * @async
         * @param {number} id - Identifiant de l'acteur.
         * @returns {Promise<void>}
         */
        async expliquer(id) {
            this.erreur = "";
            const reponse = await appelerApi(`/admin/predictions/${id}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.detail = await reponse.json();
            await this.$nextTick();
            document.getElementById("detail-prediction")?.scrollIntoView({ behavior: "smooth", block: "start" });
        },

        /**
         * Nombre total de demandes d'un acteur (formations, ateliers, événements, dépôts, achats d'annonces).
         *
         * @param {Object} variables - Variables de l'acteur utilisées par le modèle.
         * @returns {number}
         */
        nombreDemandes(variables) {
            return variables.nb_formations + variables.nb_ateliers + variables.nb_evenements
                + variables.nb_depots + variables.nb_achats_annonces;
        },

        /**
         * Libellé lisible de la valeur d'une variable qualitative (rôle, dernière demande) ;
         * les autres valeurs sont renvoyées telles quelles.
         *
         * @param {string} variable - Nom de la variable.
         * @param {string} valeur - Valeur brute.
         * @returns {string}
         */
        libelleValeur(variable, valeur) {
            if (variable === "role") {
                return t(`admin.reporting.predictions.role.${valeur}`);
            }
            if (variable === "derniere_demande") {
                return valeur === "aucune" ? t("admin.reporting.predictions.aucune_demande") : this.nomClasse(valeur);
            }
            return valeur;
        },

        /**
         * Traduit une étape du chemin dans l'arbre de décision en phrase lisible.
         * Une colonne « variable=valeur » est un indicateur (0 ou 1) issu d'une variable qualitative :
         * passer à gauche (inferieur_ou_egal) signifie « non ». Pour le rôle, « non particulier »
         * est reformulé en « professionnel ». Les seuils des variables entières sont arrondis
         * (seuil 2,5 : « 2 au plus » ou « au moins 3 ») ; les autres gardent un seuil strict.
         *
         * @param {Object} etape - Étape du chemin (colonne, seuil, valeur de l'acteur, inferieur_ou_egal).
         * @returns {string} Phrase traduite.
         */
        phraseEtape(etape) {
            const base = "admin.reporting.predictions.chemin";
            const [variable, valeur] = etape.colonne.split("=");
            const sens = etape.inferieur_ou_egal ? "max" : "plus";

            if (variable === "role") {
                const role = etape.inferieur_ou_egal ? ROLES_ACTEUR.find((r) => r !== valeur) : valeur;
                return t(`${base}.indicateur.oui`, {
                    variable: t(`${base}.variable.role`),
                    valeur: this.libelleValeur("role", role),
                });
            }
            if (valeur !== undefined) {
                return t(`${base}.indicateur.${etape.inferieur_ou_egal ? "non" : "oui"}`, {
                    variable: t(`${base}.variable.${variable}`),
                    valeur: this.libelleValeur(variable, valeur),
                });
            }
            if (variable === "premium") {
                return t(`${base}.premium.${etape.inferieur_ou_egal ? "non" : "oui"}`);
            }
            if (variable.startsWith("part_")) {
                return t(`${base}.part.${sens}`, {
                    variable: t(`${base}.variable.${variable}`),
                    seuil: this.formaterProbabilite(etape.seuil),
                    valeur: this.formaterProbabilite(etape.valeur),
                });
            }
            if (variable === "montant_depense") {
                return t(`${base}.montant.${sens}`, {
                    variable: t(`${base}.variable.${variable}`),
                    seuil: this.formaterMontant(etape.seuil),
                    valeur: this.formaterMontant(etape.valeur),
                });
            }
            const entier = Math.floor(etape.seuil);
            const nombre = etape.inferieur_ou_egal ? entier : entier + 1;
            const cle = variable.startsWith("nb_") || VARIABLES_ENTIERES.includes(variable) ? sens : `${sens}_strict`;
            return t(`${base}.nombre.${cle}`, {
                variable: t(`${base}.variable.${variable}`),
                seuil: this.formaterNombre(cle.endsWith("_strict") ? etape.seuil : nombre),
                valeur: this.formaterNombre(etape.valeur),
            });
        },

        /**
         * Recharge l'onglet actif pour la nouvelle période.
         */
        appliquerPeriode() {
            this.erreur = "";
            this.chargerOnglet();
        },

        /**
         * Applique une période prédéfinie (voir periodeRaccourci).
         *
         * @param {string} raccourci - "12_mois", "mois_courant" ou "annee_courante".
         */
        choisirRaccourci(raccourci) {
            this.periode = periodeRaccourci(raccourci);
            this.appliquerPeriode();
        },

        /**
         * Change d'onglet : détruit les graphiques de l'onglet quitté puis charge le nouveau.
         *
         * @param {string} onglet - "acteurs", "prestations" ou "predictions".
         */
        changerOnglet(onglet) {
            this.onglet = onglet;
            this.erreur = "";
            viderGraphiques();
            this.chargerOnglet();
        },

        /**
         * Charge les données de l'onglet actif.
         */
        chargerOnglet() {
            const chargements = {
                acteurs: this.chargerActeurs,
                prestations: this.chargerPrestations,
                predictions: this.chargerPredictions,
            };
            if (chargements[this.onglet]) {
                chargements[this.onglet]();
            }
        },
    },
});
