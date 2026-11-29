/**
 * @file Application Vue de la page « Ateliers » (espace/ateliers.php), réservée aux salariés :
 * liste des ateliers filtrable par statut, création et modification (brouillon ou envoi en validation),
 * validation par un responsable et suppression.
 * L'adresse /espace/ateliers?modifier=12 (lien du planning) ouvre directement le formulaire de modification.
 * Routes API appelées : GET /api/ateliers (tous les statuts pour un salarié), GET /api/ateliers/{id},
 * POST /api/ateliers, PUT et DELETE /api/ateliers/{id},
 * POST /api/ateliers/{id}/valider (responsable seulement, sinon 403).
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `editionId` vaut l'identifiant de l'atelier modifié, ou null pour une création ;
     * `confirmation` affiche le message de succès après un enregistrement.
     * @returns {Object}
     */
    data() {
        return {
            ateliers: [],
            filtres: FILTRES_STATUT,
            statutSelectionne: "tous",
            erreur: "",
            formulaireOuvert: false,
            editionId: null,
            formulaire: { titre: "", description: "", date_debut: "", date_fin: "", lieu: "" },
            erreurFormulaire: "",
            confirmation: false,
        };
    },

    computed: {
        /**
         * Ateliers correspondant au statut choisi dans les filtres (tous pour « tous »).
         * @returns {Array<Object>}
         */
        ateliersFiltres() {
            if (this.statutSelectionne === "tous") {
                return this.ateliers;
            }
            return this.ateliers.filter(a => a.statut === this.statutSelectionne);
        },
    },

    /**
     * Charge les ateliers, et ouvre le formulaire de modification si l'adresse contient ?modifier=.
     * @returns {void}
     */
    mounted() {
        this.chargerAteliers();
        const aModifier = new URLSearchParams(window.location.search).get("modifier");
        if (aModifier) {
            this.modifierAtelier(aModifier);
        }
    },

    /**
     * Méthodes de la page ; formaterDate et formaterStatut viennent de outils.js.
     */
    methods: {
        formaterDate,
        formaterStatut,

        /**
         * Charge la liste des ateliers.
         * @async
         * @returns {Promise<void>}
         */
        async chargerAteliers() {
            const reponse = await appelerApi("/ateliers");
            if (!reponse.ok) {
                this.erreur = t("salaries.ateliers.erreur_chargement");
                return;
            }
            this.ateliers = await reponse.json();
        },

        /**
         * Ouvre le formulaire vide pour créer un atelier.
         * @returns {void}
         */
        ouvrirCreation() {
            this.editionId = null;
            this.formulaire = { titre: "", description: "", date_debut: "", date_fin: "", lieu: "" };
            this.erreurFormulaire = "";
            this.confirmation = false;
            this.formulaireOuvert = true;
        },

        /**
         * Charge l'atelier et ouvre le formulaire prérempli (dates converties pour les champs datetime-local
         * avec versChampDate, outils.js).
         * @async
         * @param {number|string} id - Identifiant de l'atelier (chaîne quand il vient de l'adresse).
         * @returns {Promise<void>}
         */
        async modifierAtelier(id) {
            this.erreur = "";
            this.confirmation = false;
            const reponse = await appelerApi(`/ateliers/${id}`);
            if (!reponse.ok) {
                this.erreur = t("salaries.ateliers.introuvable");
                return;
            }
            const atelier = await reponse.json();
            this.editionId = atelier.id ?? id;
            this.formulaire = {
                titre: atelier.titre || "",
                description: atelier.description || "",
                lieu: atelier.lieu || "",
                date_debut: versChampDate(atelier.date_debut),
                date_fin: versChampDate(atelier.date_fin),
            };
            this.erreurFormulaire = "";
            this.formulaireOuvert = true;
        },

        /**
         * Vérifie que le titre et la date de début sont remplis, puis crée (POST) ou modifie (PUT)
         * l'atelier avec le statut demandé par le bouton cliqué.
         * @async
         * @param {string} statut - « brouillon » ou « en_attente » (envoi en validation).
         * @returns {Promise<void>}
         */
        async envoyerAtelier(statut) {
            this.erreurFormulaire = "";
            this.confirmation = false;

            if (!this.formulaire.titre || !this.formulaire.date_debut) {
                this.erreurFormulaire = t("salaries.titre_date_obligatoires");
                return;
            }

            const id = this.editionId;
            const reponse = await appelerApi(id ? `/ateliers/${id}` : "/ateliers", {
                method: id ? "PUT" : "POST",
                body: JSON.stringify({
                    titre: this.formulaire.titre,
                    description: this.formulaire.description,
                    date_debut: versDateAPI(this.formulaire.date_debut),
                    date_fin: versDateAPI(this.formulaire.date_fin),
                    lieu: this.formulaire.lieu,
                    statut: statut,
                }),
            });

            if (!reponse.ok) {
                this.erreurFormulaire = (await reponse.json()).erreur;
                return;
            }

            this.formulaireOuvert = false;
            this.confirmation = true;
            this.chargerAteliers();
        },

        /**
         * Publie un atelier en attente de validation. Réservé à un salarié responsable :
         * l'API refuse les autres (403) et le message d'erreur est alors affiché.
         * @async
         * @param {number} id - Identifiant de l'atelier.
         * @returns {Promise<void>}
         */
        async valider(id) {
            const reponse = await appelerApi(`/ateliers/${id}/valider`, { method: "POST" });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerAteliers();
        },

        /**
         * Supprime un atelier après confirmation.
         * @async
         * @param {number} id - Identifiant de l'atelier.
         * @returns {Promise<void>}
         */
        async supprimer(id) {
            if (!confirm(t("commun.confirmer_suppression"))) {
                return;
            }
            const reponse = await appelerApi(`/ateliers/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerAteliers();
        },
    },
});
