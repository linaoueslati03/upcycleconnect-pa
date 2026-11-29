/**
 * @file Gestion des catégories de la page admin/categories.php (réservée aux administrateurs).
 * Deux référentiels sont gérés : les catégories de prestations et les catégories de matériaux
 * (ces dernières portent aussi un facteur de CO2 évité utilisé par les statistiques des professionnels).
 *
 * Routes API appelées :
 * - GET /api/admin/categories/prestations et GET /api/categories : lecture des deux listes ;
 * - POST /api/admin/categories/prestations et POST /api/admin/categories/materiaux : ajout ;
 * - PUT /api/admin/categories/{prestations|materiaux}/{id} : renommage, activation ou désactivation ;
 * - PUT /api/admin/categories/materiaux/{id}/impact : facteur de CO2 évité et sa source.
 */

/**
 * État de la fenêtre de modification d'une catégorie quand elle est fermée.
 *
 * @type {Object}
 */
const EDITION_VIDE = { ouvert: false, type: null, categorie: null, libelle: "" };

demarrerApp({
    /**
     * État de la page. Chaque groupe (prestations, materiaux) indique sa liste, le libellé en cours
     * de saisie et ses routes de lecture et d'écriture (la liste des matériaux est lue sur la route
     * publique /categories, l'écriture passe par /admin).
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            groupes: {
                prestations: { liste: [], nouvelle: "", lecture: "/admin/categories/prestations", ecriture: "/admin/categories/prestations" },
                materiaux: { liste: [], nouvelle: "", lecture: "/categories", ecriture: "/admin/categories/materiaux" },
            },
            edition: { ...EDITION_VIDE },
            ajoutOuvert: false,
            ajoutType: "prestations",
            impact: { ouvert: false, categorie: null, facteur: null, source: "", erreur: "" },
            erreur: "",
        };
    },

    /**
     * Charge les deux listes de catégories à l'affichage de la page.
     */
    mounted() {
        this.charger("prestations");
        this.charger("materiaux");
    },

    methods: {
        /**
         * Recharge la liste des catégories d'un groupe.
         *
         * @async
         * @param {string} type - "prestations" ou "materiaux".
         * @returns {Promise<void>}
         */
        async charger(type) {
            const groupe = this.groupes[type];
            const reponse = await appelerApi(groupe.lecture);
            if (!reponse.ok) {
                this.erreur = t("admin.categories.erreur_chargement");
                return;
            }
            groupe.liste = await reponse.json();
        },

        /**
         * Ouvre la fenêtre d'ajout pour un groupe, avec un libellé vide.
         *
         * @param {string} type - "prestations" ou "materiaux".
         */
        ouvrirAjout(type) {
            this.ajoutType = type;
            this.groupes[type].nouvelle = "";
            this.erreur = "";
            this.ajoutOuvert = true;
        },

        /**
         * Crée une catégorie avec le libellé saisi ; en cas de refus de l'API, affiche son message d'erreur.
         *
         * @async
         * @param {string} type - "prestations" ou "materiaux".
         * @returns {Promise<void>}
         */
        async ajouter(type) {
            this.erreur = "";
            const groupe = this.groupes[type];
            const reponse = await appelerApi(groupe.ecriture, {
                method: "POST",
                body: JSON.stringify({ libelle: groupe.nouvelle }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            groupe.nouvelle = "";
            this.ajoutOuvert = false;
            this.charger(type);
        },

        /**
         * Ouvre la fenêtre du facteur de CO2 évité par kg réemployé (utilisé par les statistiques
         * des professionnels), préremplie avec la valeur et la source actuelles.
         *
         * @param {Object} categorie - Catégorie de matériau concernée.
         */
        ouvrirImpact(categorie) {
            this.impact = {
                ouvert: true, categorie, facteur: categorie.co2_evite_par_kg, source: categorie.source_facteur || "", erreur: "",
            };
        },

        /**
         * Enregistre le facteur de CO2 évité et sa source, puis recharge les matériaux.
         *
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerImpact() {
            this.impact.erreur = "";
            const reponse = await appelerApi(`/admin/categories/materiaux/${this.impact.categorie.id}/impact`, {
                method: "PUT",
                body: JSON.stringify({ co2_evite_par_kg: this.impact.facteur, source_facteur: this.impact.source }),
            });
            if (!reponse.ok) {
                this.impact.erreur = (await reponse.json()).erreur;
                return;
            }
            this.impact.ouvert = false;
            this.charger("materiaux");
        },

        /**
         * Ouvre la fenêtre de modification du libellé d'une catégorie.
         *
         * @param {string} type - "prestations" ou "materiaux".
         * @param {Object} categorie - Catégorie à modifier.
         */
        commencerEdition(type, categorie) {
            this.erreur = "";
            this.edition = { ouvert: true, type, categorie, libelle: categorie.libelle };
        },

        /**
         * Ferme la fenêtre de modification sans enregistrer.
         */
        annulerEdition() {
            this.edition.ouvert = false;
        },

        /**
         * Enregistre le libellé et l'état actif d'une catégorie. Sert aussi bien au renommage
         * qu'à l'activation ou la désactivation (une catégorie n'est jamais supprimée).
         *
         * @async
         * @param {string} type - "prestations" ou "materiaux".
         * @param {Object} categorie - Catégorie modifiée.
         * @param {string} libelle - Nouveau libellé.
         * @param {boolean} actif - Nouvel état actif.
         * @returns {Promise<void>}
         */
        async enregistrer(type, categorie, libelle, actif) {
            this.erreur = "";
            const reponse = await appelerApi(`${this.groupes[type].ecriture}/${categorie.id}`, {
                method: "PUT",
                body: JSON.stringify({ libelle, actif }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.annulerEdition();
            this.charger(type);
        },
    },
});
