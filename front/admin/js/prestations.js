/**
 * @file Catalogue des prestations de la page admin/prestations.php (réservée aux administrateurs) :
 * liste, création, modification, suppression et fiche PDF d'une prestation.
 *
 * Routes API appelées :
 * - GET /api/prestations (un administrateur reçoit aussi les brouillons) ;
 * - GET /api/admin/categories/prestations : catégories proposées dans le formulaire ;
 * - POST /api/prestations, PUT /api/prestations/{id}, DELETE /api/prestations/{id} ;
 * - GET /api/prestations/{id}/pdf : lien direct vers la fiche PDF.
 */

/**
 * Valeurs du formulaire pour une nouvelle prestation.
 *
 * @type {Object}
 */
const FORMULAIRE_VIDE = { id: null, titre: "", categorie_id: null, tarif: 0, statut: "brouillon" };

demarrerApp({
    /**
     * État de la page : prestations, catégories, catégorie de la prestation en cours de modification
     * (pour la proposer même si elle est désactivée), formulaire et messages d'erreur
     * (du formulaire et de la liste).
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            prestations: [],
            categories: [],
            categorieInitiale: null,
            formulaire: { ...FORMULAIRE_VIDE },
            formulaireOuvert: false,
            erreur: "",
            erreurListe: "",
        };
    },

    computed: {
        /**
         * Catégories proposées dans le formulaire : les actives, plus la catégorie actuelle
         * de la prestation modifiée même si elle a été désactivée depuis.
         *
         * @returns {Array<Object>}
         */
        categoriesProposees() {
            return this.categories.filter((c) => c.actif || c.id === this.categorieInitiale);
        },
    },

    /**
     * Charge les prestations et les catégories à l'affichage de la page.
     */
    mounted() {
        this.chargerPrestations();
        this.chargerCategories();
    },

    methods: {
        /**
         * Recharge la liste des prestations.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerPrestations() {
            const reponse = await appelerApi("/prestations");
            if (!reponse.ok) {
                this.erreurListe = t("admin.prestations.erreur_chargement");
                return;
            }
            this.prestations = await reponse.json();
        },

        /**
         * Charge les catégories de prestations (une erreur laisse simplement la liste vide).
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerCategories() {
            const reponse = await appelerApi("/admin/categories/prestations");
            if (reponse.ok) {
                this.categories = await reponse.json();
            }
        },

        /**
         * Met en forme un tarif en euros selon la langue de l'interface.
         *
         * @param {number} tarif - Tarif en euros.
         * @returns {string} Tarif formaté.
         */
        formaterTarif(tarif) {
            return tarif.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Adresse de la fiche PDF d'une prestation, utilisée dans un lien simple (sans jeton).
         *
         * @param {number} id - Identifiant de la prestation.
         * @returns {string} URL complète de la route PDF.
         */
        lienPDF(id) {
            return `${API_BASE_URL}/prestations/${id}/pdf`;
        },

        /**
         * Remet le formulaire à vide et efface l'erreur.
         */
        reinitialiserFormulaire() {
            this.formulaire = { ...FORMULAIRE_VIDE };
            this.categorieInitiale = null;
            this.erreur = "";
        },

        /**
         * Ouvre le formulaire pour créer une prestation.
         */
        ouvrirNouveau() {
            this.reinitialiserFormulaire();
            this.formulaireOuvert = true;
        },

        /**
         * Ouvre le formulaire prérempli avec une prestation existante.
         *
         * @param {Object} prestation - Prestation à modifier.
         */
        modifier(prestation) {
            this.formulaire = {
                id: prestation.id,
                titre: prestation.titre,
                categorie_id: prestation.categorie_id,
                tarif: prestation.tarif,
                statut: prestation.statut,
            };
            this.categorieInitiale = prestation.categorie_id;
            this.erreur = "";
            this.formulaireOuvert = true;
        },

        /**
         * Crée (POST) ou met à jour (PUT) la prestation selon la présence d'un id, puis recharge la liste.
         * Les erreurs de validation renvoyées par l'API sont affichées dans le formulaire.
         *
         * @async
         * @returns {Promise<void>}
         */
        async enregistrer() {
            const { id, ...donnees } = this.formulaire;
            const chemin = id ? `/prestations/${id}` : "/prestations";
            const methode = id ? "PUT" : "POST";

            const reponse = await appelerApi(chemin, { method: methode, body: JSON.stringify(donnees) });
            if (!reponse.ok) {
                const resultat = await reponse.json();
                this.erreur = resultat.erreur;
                return;
            }

            this.formulaireOuvert = false;
            this.chargerPrestations();
        },

        /**
         * Supprime une prestation après confirmation, puis recharge la liste.
         *
         * @async
         * @param {number} id - Identifiant de la prestation.
         * @returns {Promise<void>}
         */
        async supprimer(id) {
            if (!confirm(t("admin.prestations.confirmer_suppression"))) {
                return;
            }

            const reponse = await appelerApi(`/prestations/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                const resultat = await reponse.json();
                this.erreurListe = resultat.erreur;
                return;
            }

            this.chargerPrestations();
        },
    },
});
