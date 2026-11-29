/**
 * @file Application Vue de la page « Formations » (espace/formations.php), réservée aux salariés :
 * liste des formations filtrable par statut, création et modification (brouillon ou envoi en validation),
 * validation par un responsable et suppression.
 * L'adresse /espace/formations?modifier=12 ouvre directement le formulaire de modification.
 * Routes API appelées : GET /api/formations (toutes les formations pour un salarié),
 * GET /api/formations/{id}, POST /api/formations, PUT et DELETE /api/formations/{id},
 * POST /api/formations/{id}/valider (responsable seulement, sinon 403).
 */

/**
 * Crée les valeurs d'un formulaire de formation vide (brouillon gratuit).
 * @returns {Object} La formation vide.
 */
function formationVide() {
    return {
        titre: "",
        description: "",
        date_debut: "",
        date_fin: "",
        lieu: "",
        nb_places: null,
        tarif: 0,
        materiel_necessaire: "",
        statut: "brouillon",
    };
}

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `editionId` vaut l'identifiant de la formation modifiée, ou null pour une création.
     * @returns {Object}
     */
    data() {
        return {
            formations: [],
            filtres: FILTRES_STATUT,
            statutSelectionne: "tous",
            erreur: "",
            chargement: true,
            formulaireOuvert: false,
            editionId: null,
            formation: formationVide(),
            erreurFormulaire: "",
            succes: "",
            enregistrement: false,
        };
    },

    computed: {
        /**
         * Formations correspondant au statut choisi dans les filtres (toutes pour « tous »).
         * @returns {Array<Object>}
         */
        formationsFiltres() {
            if (this.statutSelectionne === "tous") {
                return this.formations;
            }

            return this.formations.filter(
                f => f.statut === this.statutSelectionne
            );
        },
    },

    /**
     * Charge les formations, et ouvre le formulaire de modification si l'adresse contient ?modifier=.
     * @returns {void}
     */
    mounted() {
        this.chargerFormations();
        const aModifier = new URLSearchParams(window.location.search).get("modifier");
        if (aModifier) {
            this.modifierFormation(aModifier);
        }
    },

    /**
     * Méthodes de la page ; formaterDate et formaterStatut viennent de outils.js.
     */
    methods: {
        formaterDate,
        formaterStatut,

        /**
         * Charge la liste des formations.
         * @async
         * @returns {Promise<void>}
         */
        async chargerFormations() {
            this.chargement = true;
            this.erreur = "";

            try {
                const reponse = await appelerApi("/formations");

                if (!reponse.ok) {
                    this.erreur = t("salaries.formations.erreur_chargement");
                    return;
                }

                this.formations = await reponse.json();
            } catch (e) {
                this.erreur = t("salaries.formations.erreur_chargement");
            } finally {
                this.chargement = false;
            }
        },

        /**
         * Ouvre le formulaire vide pour créer une formation.
         * @returns {void}
         */
        ouvrirCreation() {
            this.editionId = null;
            this.formation = formationVide();
            this.erreurFormulaire = "";
            this.succes = "";
            this.formulaireOuvert = true;
        },

        /**
         * Charge une formation et ouvre le formulaire prérempli ; les valeurs absentes sont remplacées
         * par des valeurs par défaut pour que les champs restent contrôlés.
         * @async
         * @param {number|string} id - Identifiant de la formation (chaîne quand il vient de l'adresse).
         * @returns {Promise<void>}
         */
        async modifierFormation(id) {
            this.erreur = "";
            this.succes = "";

            try {
                const reponse = await appelerApi(`/formations/${id}`);

                if (!reponse.ok) {
                    this.erreur = (await reponse.json()).erreur;
                    return;
                }

                const f = await reponse.json();

                this.editionId = id;
                this.formation = {
                    titre: f.titre ?? "",
                    description: f.description ?? "",
                    date_debut: versChampDate(f.date_debut),
                    date_fin: versChampDate(f.date_fin),
                    lieu: f.lieu ?? "",
                    nb_places: f.nb_places ?? null,
                    tarif: Number(f.tarif ?? 0),
                    materiel_necessaire: f.materiel_necessaire ?? "",
                    statut: f.statut ?? "brouillon",
                };
                this.erreurFormulaire = "";
                this.formulaireOuvert = true;
            } catch (e) {
                this.erreur = t("salaries.formations.erreur_chargement");
            }
        },

        /**
         * Vérifie que la date de fin n'est pas avant la date de début, convertit les dates en ISO 8601,
         * puis crée (POST) ou modifie (PUT) la formation. Un nombre de places vide est envoyé à null (sans limite).
         * @async
         * @returns {Promise<void>}
         */
        async enregistrer() {
            this.erreurFormulaire = "";
            this.succes = "";

            if (
                this.formation.date_fin &&
                this.formation.date_fin < this.formation.date_debut
            ) {
                this.erreurFormulaire = t("salaries.formations.date_fin_invalide");
                return;
            }

            this.enregistrement = true;

            const donnees = {
                ...this.formation,
                date_debut: new Date(this.formation.date_debut).toISOString(),
                date_fin: this.formation.date_fin
                    ? new Date(this.formation.date_fin).toISOString()
                    : null,
                nb_places: this.formation.nb_places || null,
                tarif: Number(this.formation.tarif || 0),
            };

            try {
                const reponse = await appelerApi(
                    this.editionId
                        ? `/formations/${this.editionId}`
                        : "/formations",
                    {
                        method: this.editionId ? "PUT" : "POST",
                        body: JSON.stringify(donnees),
                    }
                );

                if (!reponse.ok) {
                    this.erreurFormulaire = (await reponse.json()).erreur
                        || t("salaries.formations.erreur_enregistrement");
                    return;
                }

                this.formulaireOuvert = false;
                await this.chargerFormations();
            } catch (e) {
                this.erreurFormulaire = t("commun.erreur");
            } finally {
                this.enregistrement = false;
            }
        },

        /**
         * Publie une formation en attente de validation. Réservé à un salarié responsable :
         * l'API refuse les autres (403) et le message d'erreur est alors affiché.
         * @async
         * @param {number} id - Identifiant de la formation.
         * @returns {Promise<void>}
         */
        async valider(id) {
            this.erreur = "";

            try {
                const reponse = await appelerApi(`/formations/${id}/valider`, {
                    method: "POST",
                });

                if (!reponse.ok) {
                    this.erreur = (await reponse.json()).erreur;
                    return;
                }

                await this.chargerFormations();
            } catch (e) {
                this.erreur = t("salaries.formations.erreur_chargement");
            }
        },

        /**
         * Supprime une formation après confirmation.
         * @async
         * @param {number} id - Identifiant de la formation.
         * @returns {Promise<void>}
         */
        async supprimer(id) {
            if (!confirm(t("commun.confirmer_suppression"))) {
                return;
            }

            this.erreur = "";

            try {
                const reponse = await appelerApi(`/formations/${id}`, {
                    method: "DELETE",
                });

                if (!reponse.ok) {
                    this.erreur = (await reponse.json()).erreur;
                    return;
                }

                await this.chargerFormations();
            } catch (e) {
                this.erreur = t("salaries.formations.erreur_chargement");
            }
        },
    },
});