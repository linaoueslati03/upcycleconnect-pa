/**
 * @file Application Vue de la page « Événements » (espace/evenements.php), réservée aux salariés
 * (un événement a, en plus d'un lieu, un site de rattachement) : liste des événements filtrable par statut, création et modification (brouillon ou envoi en validation),
 * validation par un responsable et suppression.
 * L'adresse /espace/evenements?modifier=12 (lien du planning) ouvre directement le formulaire de modification.
 * Routes API appelées : GET /api/evenements (tous les statuts pour un salarié), GET /api/evenements/{id},
 * POST /api/evenements, PUT et DELETE /api/evenements/{id},
 * POST /api/evenements/{id}/valider (responsable seulement, sinon 403).
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `editionId` vaut l'identifiant de l'événement modifié, ou null pour une création ;
     * `confirmation` affiche le message de succès après un enregistrement.
     * @returns {Object}
     */
    data() {
        return {
            evenements: [],
            filtres: FILTRES_STATUT,
            statutSelectionne: "tous",
            erreur: "",
            formulaireOuvert: false,
            editionId: null,
            formulaire: { titre: "", description: "", date_debut: "", date_fin: "", lieu: "", site: "" },
            erreurFormulaire: "",
            confirmation: false,
        };
    },

    computed: {
        /**
         * Événements correspondant au statut choisi dans les filtres (tous pour « tous »).
         * @returns {Array<Object>}
         */
        evenementsFiltres() {
            if (this.statutSelectionne === "tous") {
                return this.evenements;
            }
            return this.evenements.filter(e => e.statut === this.statutSelectionne);
        },
    },

    /**
     * Charge les événements, et ouvre le formulaire de modification si l'adresse contient ?modifier=.
     * @returns {void}
     */
    mounted() {
        this.chargerEvenements();
        const aModifier = new URLSearchParams(window.location.search).get("modifier");
        if (aModifier) {
            this.modifierEvenement(aModifier);
        }
    },

    /**
     * Méthodes de la page ; formaterDate et formaterStatut viennent de outils.js.
     */
    methods: {
        formaterDate,
        formaterStatut,

        /**
         * Charge la liste des événements.
         * @async
         * @returns {Promise<void>}
         */
        async chargerEvenements() {
            const reponse = await appelerApi("/evenements");
            if (!reponse.ok) {
                this.erreur = t("salaries.evenements.erreur_chargement");
                return;
            }
            this.evenements = await reponse.json();
        },

        /**
         * Ouvre le formulaire vide pour créer un événement.
         * @returns {void}
         */
        ouvrirCreation() {
            this.editionId = null;
            this.formulaire = { titre: "", description: "", date_debut: "", date_fin: "", lieu: "", site: "" };
            this.erreurFormulaire = "";
            this.confirmation = false;
            this.formulaireOuvert = true;
        },

        /**
         * Charge l'événement et ouvre le formulaire prérempli (dates converties pour les champs datetime-local
         * avec versChampDate, outils.js).
         * @async
         * @param {number|string} id - Identifiant de l'événement (chaîne quand il vient de l'adresse).
         * @returns {Promise<void>}
         */
        async modifierEvenement(id) {
            this.erreur = "";
            this.confirmation = false;
            const reponse = await appelerApi(`/evenements/${id}`);
            if (!reponse.ok) {
                this.erreur = t("salaries.evenements.introuvable");
                return;
            }
            const evenement = await reponse.json();
            this.editionId = evenement.id ?? id;
            this.formulaire = {
                titre: evenement.titre || "",
                description: evenement.description || "",
                lieu: evenement.lieu || "",
                site: evenement.site || "",
                date_debut: versChampDate(evenement.date_debut),
                date_fin: versChampDate(evenement.date_fin),
            };
            this.erreurFormulaire = "";
            this.formulaireOuvert = true;
        },

        /**
         * Vérifie que le titre et la date de début sont remplis, puis crée (POST) ou modifie (PUT)
         * l'événement avec le statut demandé par le bouton cliqué.
         * @async
         * @param {string} statut - « brouillon » ou « en_attente » (envoi en validation).
         * @returns {Promise<void>}
         */
        async envoyerEvenement(statut) {
            this.erreurFormulaire = "";
            this.confirmation = false;

            if (!this.formulaire.titre || !this.formulaire.date_debut) {
                this.erreurFormulaire = t("salaries.titre_date_obligatoires");
                return;
            }

            const id = this.editionId;
            const reponse = await appelerApi(id ? `/evenements/${id}` : "/evenements", {
                method: id ? "PUT" : "POST",
                body: JSON.stringify({
                    titre: this.formulaire.titre,
                    description: this.formulaire.description,
                    date_debut: versDateAPI(this.formulaire.date_debut),
                    date_fin: versDateAPI(this.formulaire.date_fin),
                    lieu: this.formulaire.lieu,
                    site: this.formulaire.site,
                    statut: statut,
                }),
            });

            if (!reponse.ok) {
                this.erreurFormulaire = (await reponse.json()).erreur;
                return;
            }

            this.formulaireOuvert = false;
            this.confirmation = true;
            this.chargerEvenements();
        },

        /**
         * Publie un événement en attente de validation. Réservé à un salarié responsable :
         * l'API refuse les autres (403) et le message d'erreur est alors affiché.
         * @async
         * @param {number} id - Identifiant de l'événement.
         * @returns {Promise<void>}
         */
        async valider(id) {
            const reponse = await appelerApi(`/evenements/${id}/valider`, { method: "POST" });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerEvenements();
        },

        /**
         * Supprime un événement après confirmation.
         * @async
         * @param {number} id - Identifiant de l'événement.
         * @returns {Promise<void>}
         */
        async supprimer(id) {
            if (!confirm(t("commun.confirmer_suppression"))) {
                return;
            }
            const reponse = await appelerApi(`/evenements/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerEvenements();
        },
    },
});
