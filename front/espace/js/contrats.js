/**
 * @file Application Vue de la page « Contrats & Facturation » (espace/contrats.php), réservée aux professionnels :
 * abonnement, campagnes publicitaires (mise en avant d'un projet public ou d'une annonce en ligne,
 * 100 à 500 €/mois), factures et contrats archivés, historique des paiements, et catalogue des prestations
 * de la plateforme.
 * Routes API appelées : GET /api/pro/abonnement, GET /api/pro/campagnes, POST /api/pro/campagnes/{id}/arreter,
 * GET /api/moi/documents, GET /api/documents/{id}/pdf, GET /api/moi/paiements, GET /api/prestations,
 * GET /api/prestations/{id}/pdf (public), GET /api/moi/projets, GET /api/annonces?mine=true,
 * POST /api/commandes (campagne, via demarrerAchat).
 */

/**
 * Types de documents archivés affichés sur cette page (les autres types restent dans « Mon compte »).
 * @type {Array<string>}
 */
const TYPES_CONTRAT = ["facture", "contrat"];

/**
 * Crée un formulaire de campagne vide : mise en avant d'un projet, 200 € par défaut.
 * @returns {Object}
 */
const campagneVide = () => ({ cible_type: "projet", cible_id: null, montant: 200 });

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `campagneAArreter` contient la campagne dont l'arrêt attend confirmation.
     * @returns {Object}
     */
    data() {
        return {
            abonnement: null,
            campagnes: [],
            documents: [],
            paiements: [],
            prestations: [],
            projets: [],
            annonces: [],
            campagneOuverte: false,
            formulaireCampagne: campagneVide(),
            erreurCampagne: "",
            campagneAArreter: null,
            achatEnCours: false,
            erreur: "",
            message: "",
        };
    },

    computed: {
        /**
         * Éléments qu'on peut mettre en avant pour le type choisi : projets publics ou annonces en ligne,
         * sauf ceux qui ont déjà une campagne active.
         * @returns {Array<Object>}
         */
        elementsDisponibles() {
            const occupes = new Set(this.campagnes.filter((c) => c.statut === "active").map((c) => `${c.cible_type}-${c.cible_id}`));
            const elements = this.formulaireCampagne.cible_type === "projet"
                ? this.projets.filter((p) => p.partage_public)
                : this.annonces.filter((a) => a.statut === "en_ligne");
            return elements.filter((e) => !occupes.has(`${this.formulaireCampagne.cible_type}-${e.id}`));
        },
    },

    /**
     * Charge toutes les données de la page au montage.
     * @returns {void}
     */
    mounted() {
        this.charger();
    },

    /**
     * Méthodes de la page ; formaterPrix et formaterDate viennent de outils.js.
     */
    methods: {
        formaterPrix,
        formaterDate,

        /**
         * Lit une route API en GET sans lever d'erreur.
         * @async
         * @param {string} chemin - Route API.
         * @returns {Promise<?Object>} Le JSON renvoyé, ou null en cas d'échec.
         */
        async lire(chemin) {
            try {
                const reponse = await appelerApi(chemin);
                return reponse.ok ? await reponse.json() : null;
            } catch (erreur) {
                return null;
            }
        },

        /**
         * Charge en parallèle abonnement, campagnes, documents, paiements et prestations. Un message d'erreur
         * n'est affiché que si une donnée essentielle manque ; ce qui a pu être chargé est affiché quand même.
         * @async
         * @returns {Promise<void>}
         */
        async charger() {
            const [abonnement, campagnes, documents, paiements, prestations] = await Promise.all([
                this.lire("/pro/abonnement"), this.lire("/pro/campagnes"), this.lire("/moi/documents"),
                this.lire("/moi/paiements"), this.lire("/prestations"),
            ]);
            if (!campagnes || !documents || !paiements) {
                this.erreur = t("commun.erreur_chargement");
            }
            this.abonnement = abonnement;
            this.campagnes = campagnes || [];
            this.documents = (documents || []).filter((d) => TYPES_CONTRAT.includes(d.type_document));
            this.paiements = paiements || [];
            this.prestations = prestations || [];
        },

        /**
         * Adresse de la fiche PDF d'une prestation (route publique, utilisable dans un simple lien).
         * @param {number} id - Identifiant de la prestation.
         * @returns {string}
         */
        lienPDF(id) {
            return `${API_BASE_URL}/prestations/${id}/pdf`;
        },

        /**
         * Ouvre un document archivé dans un nouvel onglet (recupererPdf, api.js, car l'API exige le jeton).
         * @async
         * @param {Object} document - Document de la liste.
         * @returns {Promise<void>}
         */
        async ouvrirDocument(document) {
            try {
                await recupererPdf(`/documents/${document.id}/pdf`);
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },

        /**
         * Télécharge un document archivé sous le nom « document-<id>.pdf ».
         * @async
         * @param {Object} document - Document de la liste.
         * @returns {Promise<void>}
         */
        async telechargerDocument(document) {
            try {
                await recupererPdf(`/documents/${document.id}/pdf`, { nomFichier: `document-${document.id}.pdf`, telecharger: true });
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },

        /**
         * Ouvre le formulaire de campagne après avoir chargé les projets et annonces du professionnel ;
         * si aucun projet n'est disponible mais qu'une annonce est en ligne, le type « annonce » est présélectionné.
         * @async
         * @returns {Promise<void>}
         */
        async ouvrirCampagne() {
            this.formulaireCampagne = campagneVide();
            this.erreurCampagne = "";
            this.message = "";
            const [projets, annonces] = await Promise.all([this.lire("/moi/projets"), this.lire("/annonces?mine=true")]);
            this.projets = projets || [];
            this.annonces = annonces || [];
            if (this.elementsDisponibles.length === 0 && this.annonces.some((a) => a.statut === "en_ligne")) {
                this.formulaireCampagne.cible_type = "annonce";
            }
            this.campagneOuverte = true;
        },

        /**
         * Lance la campagne en créant une commande « publicite » (élément ciblé et montant mensuel),
         * puis redirige vers le paiement Stripe (demarrerAchat, outils.js). L'identifiant de référence vaut 0 :
         * l'élément visé est transmis par cible_type et cible_id.
         * @async
         * @returns {Promise<void>}
         */
        async lancerCampagne() {
            this.erreurCampagne = "";
            this.achatEnCours = true;
            const erreur = await demarrerAchat("publicite", 0, {
                cible_type: this.formulaireCampagne.cible_type,
                cible_id: this.formulaireCampagne.cible_id,
                montant: this.formulaireCampagne.montant,
            });
            if (erreur) {
                this.erreurCampagne = erreur;
                this.achatEnCours = false;
            }
        },

        /**
         * Arrête la campagne confirmée dans la fenêtre de confirmation, puis recharge la page.
         * @async
         * @returns {Promise<void>}
         */
        async arreterCampagne() {
            const campagne = this.campagneAArreter;
            this.campagneAArreter = null;
            const reponse = await appelerApi(`/pro/campagnes/${campagne.id}/arreter`, { method: "POST" });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.message = t("contrats.campagnes.arretee");
            this.charger();
        },
    },
});
