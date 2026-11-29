/**
 * @file Tableau de bord financier, page admin/finances.php (réservée aux administrateurs).
 * Utilise dateLocale et periodeRaccourci de periode.js (chargé avant). Onglets : synthèse,
 * transactions, abonnements premium, campagnes publicitaires, charges et paramètres
 * (taux de commission et prix de l'abonnement premium).
 *
 * Routes API appelées :
 * - GET /api/admin/finances/resume?debut=…&fin=… : synthèse de la période ;
 * - GET /api/admin/finances/paiements : transactions filtrées et paginées ;
 * - GET /api/admin/finances/abonnements et GET /api/admin/finances/campagnes ;
 * - GET, POST /api/admin/finances/charges et DELETE /api/admin/finances/charges/{id} ;
 * - GET, PUT /api/admin/finances/parametres.
 */

/**
 * Sources de paiement proposées dans le filtre des transactions (colonne source de la table paiements).
 *
 * @type {Array<string>}
 */
const SOURCES_PAIEMENT = ["abonnement", "vente", "publicite", "formation", "atelier", "evenement"];
/**
 * Statuts de paiement proposés dans le filtre des transactions.
 *
 * @type {Array<string>}
 */
const STATUTS_PAIEMENT = ["reussi", "en_attente", "echoue", "rembourse"];
/**
 * Catégories proposées pour une charge (dépense) saisie à la main.
 *
 * @type {Array<string>}
 */
const CATEGORIES_CHARGE = ["salaires", "loyers", "infrastructure", "marketing", "autre"];

/**
 * Crée un formulaire de charge vide, daté d'aujourd'hui (date locale).
 *
 * @returns {Object} Nouvelle charge à saisir.
 */
function chargeVide() {
    return { libelle: "", categorie: "salaires", montant: null, date_charge: dateLocale(new Date()) };
}

demarrerApp({
    /**
     * État de la page : période (12 derniers mois par défaut), onglet actif, référentiels des filtres,
     * données de chaque onglet, pagination des transactions, formulaire de charge, paramètres
     * enregistrés et leur brouillon en cours de modification, messages.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            periode: periodeRaccourci("12_mois"),
            raccourcis: ["12_mois", "mois_courant", "annee_courante"],
            onglets: ["synthese", "transactions", "abonnements", "publicite", "charges", "parametres"],
            onglet: "synthese",
            sources: SOURCES_PAIEMENT,
            statutsPaiement: STATUTS_PAIEMENT,
            categoriesCharge: CATEGORIES_CHARGE,
            resume: null,
            paiements: [],
            filtresPaiements: { source: "", statut: "" },
            pagePaiements: 1,
            totalPaiements: 0,
            parPagePaiements: 20,
            abonnements: [],
            campagnes: [],
            charges: [],
            nouvelleCharge: chargeVide(),
            chargeOuverte: false,
            parametres: null,
            brouillonParametres: { taux_commission: null, prix_premium_mensuel: null },
            parametresOuverts: false,
            messageParametres: "",
            erreur: "",
        };
    },

    computed: {
        /**
         * Nombre de pages de transactions (au moins une).
         *
         * @returns {number}
         */
        nombrePagesPaiements() {
            return Math.max(1, Math.ceil(this.totalPaiements / this.parPagePaiements));
        },
    },

    /**
     * Charge la synthèse à l'affichage (l'onglet synthèse est affiché par défaut).
     */
    mounted() {
        this.chargerResume();
    },

    methods: {
        /**
         * Met en forme un montant en euros selon la langue de l'interface.
         *
         * @param {number} montant - Montant en euros.
         * @returns {string} Montant formaté.
         */
        formaterMontant(montant) {
            return montant.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Met en forme un taux exprimé en pourcentage (ex. 5 pour 5 %).
         *
         * @param {number} taux - Taux en pourcentage.
         * @returns {string} Taux formaté.
         */
        formaterTaux(taux) {
            return (taux / 100).toLocaleString(langueCourante(), { style: "percent", maximumFractionDigits: 2 });
        },

        /**
         * Met en forme une date courte. Le fuseau UTC évite qu'une date sans heure
         * s'affiche la veille selon le fuseau du navigateur.
         *
         * @param {string} date - Date au format ISO.
         * @returns {string} Date lisible.
         */
        formaterDate(date) {
            return new Date(date).toLocaleDateString(langueCourante(), {
                day: "numeric", month: "short", year: "numeric", timeZone: "UTC",
            });
        },

        /**
         * Met en forme un mois de l'évolution mensuelle (ex. « mars 2026 »).
         *
         * @param {string} mois - Mois au format AAAA-MM.
         * @returns {string} Mois lisible.
         */
        formaterMois(mois) {
            return new Date(`${mois}-01T00:00:00Z`).toLocaleDateString(langueCourante(), {
                month: "long", year: "numeric", timeZone: "UTC",
            });
        },

        /**
         * Met en forme une période d'abonnement ou de campagne ; sans date de fin, affiche « depuis … ».
         *
         * @param {string} debut - Date de début.
         * @param {?string} fin - Date de fin, ou null si la période est en cours.
         * @returns {string} Période lisible.
         */
        formaterPeriode(debut, fin) {
            if (!fin) {
                return t("admin.finances.depuis", { date: this.formaterDate(debut) });
            }
            return `${this.formaterDate(debut)} → ${this.formaterDate(fin)}`;
        },

        /**
         * Construit les paramètres d'adresse de la période choisie, complétés si besoin.
         *
         * @param {Object} [supplement={}] - Paramètres supplémentaires (page, filtres).
         * @returns {URLSearchParams}
         */
        parametresPeriode(supplement = {}) {
            return new URLSearchParams({ debut: this.periode.debut, fin: this.periode.fin, ...supplement });
        },

        /**
         * Extrait le message d'erreur d'une réponse de l'API, avec un message générique
         * si le corps est absent ou n'est pas du JSON.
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
         * Charge la synthèse financière de la période.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerResume() {
            const reponse = await appelerApi(`/admin/finances/resume?${this.parametresPeriode()}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.resume = await reponse.json();
        },

        /**
         * Applique une nouvelle période : recharge la synthèse et l'onglet actif depuis la première page.
         */
        appliquerPeriode() {
            this.erreur = "";
            this.pagePaiements = 1;
            this.chargerResume();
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
         * Change d'onglet et charge son contenu.
         *
         * @param {string} onglet - Nom de l'onglet.
         */
        changerOnglet(onglet) {
            this.onglet = onglet;
            this.erreur = "";
            this.chargerOnglet();
        },

        /**
         * Charge les données de l'onglet actif (la synthèse est chargée à part, par chargerResume).
         */
        chargerOnglet() {
            const chargements = {
                transactions: this.chargerPaiements,
                abonnements: this.chargerAbonnements,
                publicite: this.chargerCampagnes,
                charges: this.chargerCharges,
                parametres: this.chargerParametres,
            };
            if (chargements[this.onglet]) {
                chargements[this.onglet]();
            }
        },

        /**
         * Charge la page courante des transactions de la période, avec les filtres non vides.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerPaiements() {
            const supplement = { page: this.pagePaiements };
            for (const [nom, valeur] of Object.entries(this.filtresPaiements)) {
                if (valeur !== "") {
                    supplement[nom] = valeur;
                }
            }
            const reponse = await appelerApi(`/admin/finances/paiements?${this.parametresPeriode(supplement)}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            const resultat = await reponse.json();
            this.paiements = resultat.paiements;
            this.totalPaiements = resultat.total;
            this.parPagePaiements = resultat.par_page;
        },

        /**
         * Applique les filtres de transactions en revenant à la première page.
         */
        filtrerPaiements() {
            this.pagePaiements = 1;
            this.chargerPaiements();
        },

        /**
         * Affiche une autre page de transactions.
         *
         * @param {number} page - Numéro de page (à partir de 1).
         */
        changerPagePaiements(page) {
            this.pagePaiements = page;
            this.chargerPaiements();
        },

        /**
         * Charge les abonnements premium (non filtrés par la période).
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerAbonnements() {
            const reponse = await appelerApi("/admin/finances/abonnements");
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.abonnements = await reponse.json();
        },

        /**
         * Charge les campagnes publicitaires (non filtrées par la période).
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerCampagnes() {
            const reponse = await appelerApi("/admin/finances/campagnes");
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.campagnes = await reponse.json();
        },

        /**
         * Charge les charges de la période.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerCharges() {
            const reponse = await appelerApi(`/admin/finances/charges?${this.parametresPeriode()}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.charges = await reponse.json();
        },

        /**
         * Ouvre la fenêtre d'ajout d'une charge avec un formulaire vide.
         */
        ouvrirCharge() {
            this.nouvelleCharge = chargeVide();
            this.erreur = "";
            this.chargeOuverte = true;
        },

        /**
         * Enregistre une charge puis recharge la liste et la synthèse (le résultat net change).
         *
         * @async
         * @returns {Promise<void>}
         */
        async ajouterCharge() {
            this.erreur = "";
            const reponse = await appelerApi("/admin/finances/charges", {
                method: "POST",
                body: JSON.stringify(this.nouvelleCharge),
            });
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.chargeOuverte = false;
            this.chargerCharges();
            this.chargerResume();
        },

        /**
         * Supprime une charge après confirmation, puis recharge la liste et la synthèse.
         *
         * @async
         * @param {Object} charge - Charge à supprimer.
         * @returns {Promise<void>}
         */
        async supprimerCharge(charge) {
            if (!confirm(t("admin.finances.confirmer_suppression_charge", { libelle: charge.libelle }))) {
                return;
            }
            this.erreur = "";
            const reponse = await appelerApi(`/admin/finances/charges/${charge.id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.chargerCharges();
            this.chargerResume();
        },

        /**
         * Charge les paramètres financiers actuels.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerParametres() {
            const reponse = await appelerApi("/admin/finances/parametres");
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.parametres = await reponse.json();
        },

        /**
         * Ouvre la fenêtre de modification des paramètres, avec un brouillon copié des valeurs
         * actuelles (les valeurs affichées ne changent qu'après enregistrement).
         */
        ouvrirParametres() {
            this.brouillonParametres = {
                taux_commission: this.parametres.taux_commission,
                prix_premium_mensuel: this.parametres.prix_premium_mensuel,
            };
            this.erreur = "";
            this.messageParametres = "";
            this.parametresOuverts = true;
        },

        /**
         * Enregistre le taux de commission et le prix mensuel du premium ; l'API renvoie
         * les paramètres enregistrés, qui remplacent les valeurs affichées.
         *
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerParametres() {
            this.erreur = "";
            this.messageParametres = "";
            const reponse = await appelerApi("/admin/finances/parametres", {
                method: "PUT",
                body: JSON.stringify({
                    taux_commission: this.brouillonParametres.taux_commission,
                    prix_premium_mensuel: this.brouillonParametres.prix_premium_mensuel,
                }),
            });
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.parametres = await reponse.json();
            this.parametresOuverts = false;
            this.messageParametres = t("admin.finances.parametres_enregistres");
        },
    },
});
