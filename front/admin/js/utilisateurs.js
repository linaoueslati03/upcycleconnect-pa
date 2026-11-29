/**
 * @file Gestion des comptes, page admin/utilisateurs.php (réservée aux administrateurs) :
 * liste filtrée et paginée, création et modification d'un compte, suspension, rôle de responsable
 * d'un salarié, réinitialisation du mot de passe, suppression, et affichage de la prochaine action
 * prédite pour un particulier ou un professionnel.
 *
 * Routes API appelées :
 * - GET /api/utilisateurs?page=…&recherche=…&role_id=…&statut=… ;
 * - POST /api/utilisateurs, PUT /api/utilisateurs/{id}, DELETE /api/utilisateurs/{id} ;
 * - PUT /api/utilisateurs/{id}/statut, PUT /api/utilisateurs/{id}/responsable ;
 * - PUT /api/utilisateurs/{id}/mot-de-passe : renvoie un mot de passe temporaire ;
 * - GET /api/admin/predictions/{id} : prédiction de la prochaine action.
 */

/**
 * Identifiant du rôle particulier (ordre d'insertion de la table roles).
 *
 * @type {number}
 */
const ROLE_PARTICULIER = 1;
/**
 * Identifiant du rôle professionnel.
 *
 * @type {number}
 */
const ROLE_PROFESSIONNEL = 2;
/**
 * Valeurs du formulaire pour un nouveau compte (particulier par défaut).
 *
 * @type {Object}
 */
const FORMULAIRE_VIDE = { id: null, nom: "", prenom: "", email: "", role_id: 1, mot_de_passe: "", langue_preferee_id: null };

demarrerApp({
    /**
     * État de la page : utilisateurs, filtres, pagination, mot de passe temporaire à afficher
     * une seule fois, formulaire, prédiction du compte ouvert et messages d'erreur.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            utilisateurs: [],
            filtres: { recherche: "", role_id: "", statut: "" },
            page: 1,
            total: 0,
            parPage: 20,
            motDePasseTemporaire: null,
            formulaire: { ...FORMULAIRE_VIDE },
            formulaireOuvert: false,
            prediction: null,
            erreur: "",
            erreurListe: "",
        };
    },

    computed: {
        /**
         * Nombre de pages d'utilisateurs (au moins une).
         *
         * @returns {number}
         */
        nombrePages() {
            return Math.max(1, Math.ceil(this.total / this.parPage));
        },
    },

    /**
     * Relance la recherche (différée) à chaque modification du texte recherché.
     */
    watch: {
        "filtres.recherche"() {
            this.rechercherEnDirect();
        },
    },

    /**
     * Crée la version différée de la recherche, pour ne pas appeler l'API à chaque touche.
     */
    created() {
        this.rechercherEnDirect = differer(() => this.rechercher());
    },

    /**
     * Charge la première page d'utilisateurs à l'affichage.
     */
    mounted() {
        this.chargerUtilisateurs();
    },

    methods: {
        /**
         * Charge la page courante avec les filtres non vides. Seule la dernière requête lancée
         * est prise en compte (numeroRequete, non réactif) : une réponse arrivée en retard est ignorée.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerUtilisateurs() {
            const numero = (this.numeroRequete = (this.numeroRequete || 0) + 1);
            const parametres = new URLSearchParams({ page: this.page });
            for (const [nom, valeur] of Object.entries(this.filtres)) {
                if (valeur !== "") {
                    parametres.set(nom, valeur);
                }
            }
            const reponse = await appelerApi(`/utilisateurs?${parametres}`);
            if (numero !== this.numeroRequete) {
                return;
            }
            if (!reponse.ok) {
                this.erreurListe = t("admin.utilisateurs.erreur_chargement");
                return;
            }
            const resultat = await reponse.json();
            this.utilisateurs = resultat.utilisateurs;
            this.total = resultat.total;
            this.parPage = resultat.par_page;
        },

        /**
         * Applique les filtres en revenant à la première page.
         */
        rechercher() {
            this.page = 1;
            this.chargerUtilisateurs();
        },

        /**
         * Affiche une autre page d'utilisateurs.
         *
         * @param {number} page - Numéro de page (à partir de 1).
         */
        changerPage(page) {
            this.page = page;
            this.chargerUtilisateurs();
        },

        /**
         * Après confirmation, fait générer un mot de passe temporaire par l'API et l'affiche
         * pour que l'administrateur le transmette à la personne.
         *
         * @async
         * @param {Object} utilisateur - Compte concerné.
         * @returns {Promise<void>}
         */
        async reinitialiserMotDePasse(utilisateur) {
            if (!confirm(t("admin.utilisateurs.confirmer_reinitialisation"))) {
                return;
            }
            this.erreurListe = "";
            const reponse = await appelerApi(`/utilisateurs/${utilisateur.id}/mot-de-passe`, { method: "PUT" });
            const resultat = await reponse.json();
            if (!reponse.ok) {
                this.erreurListe = resultat.erreur;
                return;
            }
            this.motDePasseTemporaire = {
                personne: `${utilisateur.prenom} ${utilisateur.nom}`,
                valeur: resultat.mot_de_passe_temporaire,
            };
        },

        /**
         * Remet le formulaire à vide et efface la prédiction et l'erreur.
         */
        reinitialiserFormulaire() {
            this.formulaire = { ...FORMULAIRE_VIDE };
            this.prediction = null;
            this.erreur = "";
        },

        /**
         * Charge la prochaine action prédite (classe la plus probable et sa probabilité) pour
         * un particulier ou un professionnel. La réponse est ignorée si un autre compte a été
         * ouvert entre-temps dans le formulaire.
         *
         * @async
         * @param {Object} utilisateur - Compte ouvert dans le formulaire.
         * @returns {Promise<void>}
         */
        async chargerPrediction(utilisateur) {
            this.prediction = null;
            if (![ROLE_PARTICULIER, ROLE_PROFESSIONNEL].includes(utilisateur.role_id)) {
                return;
            }
            const reponse = await appelerApi(`/admin/predictions/${utilisateur.id}`);
            if (!reponse.ok || this.formulaire.id !== utilisateur.id) {
                return;
            }
            const { prediction } = await reponse.json();
            this.prediction = {
                classe: prediction.classe,
                probabilite: prediction.probabilites.find((p) => p.classe === prediction.classe).probabilite,
            };
        },

        /**
         * Ouvre le formulaire pour créer un compte.
         */
        ouvrirNouveau() {
            this.reinitialiserFormulaire();
            this.formulaireOuvert = true;
        },

        /**
         * Ouvre le formulaire prérempli avec un compte existant (mot de passe non modifiable ici)
         * et charge sa prédiction.
         *
         * @param {Object} utilisateur - Compte à modifier.
         */
        modifier(utilisateur) {
            this.formulaire = {
                id: utilisateur.id,
                nom: utilisateur.nom,
                prenom: utilisateur.prenom,
                email: utilisateur.email,
                role_id: utilisateur.role_id,
                mot_de_passe: "",
                langue_preferee_id: utilisateur.langue_preferee_id,
            };
            this.erreur = "";
            this.formulaireOuvert = true;
            this.chargerPrediction(utilisateur);
        },

        /**
         * Crée (POST, avec mot de passe) ou modifie (PUT, sans mot de passe) le compte,
         * puis recharge la liste.
         *
         * @async
         * @returns {Promise<void>}
         */
        async enregistrer() {
            const donnees = {
                nom: this.formulaire.nom,
                prenom: this.formulaire.prenom,
                email: this.formulaire.email,
                role_id: this.formulaire.role_id,
                langue_preferee_id: this.formulaire.langue_preferee_id,
            };

            let chemin = "/utilisateurs";
            let methode = "POST";
            if (this.formulaire.id) {
                chemin = `/utilisateurs/${this.formulaire.id}`;
                methode = "PUT";
            } else {
                donnees.mot_de_passe = this.formulaire.mot_de_passe;
            }

            const reponse = await appelerApi(chemin, { method: methode, body: JSON.stringify(donnees) });
            if (!reponse.ok) {
                const resultat = await reponse.json();
                this.erreur = resultat.erreur;
                return;
            }

            this.formulaireOuvert = false;
            this.chargerUtilisateurs();
        },

        /**
         * Suspend un compte actif (après confirmation) ou réactive un compte suspendu.
         *
         * @async
         * @param {Object} utilisateur - Compte concerné.
         * @returns {Promise<void>}
         */
        async changerStatut(utilisateur) {
            const nouveauStatut = utilisateur.statut === "suspendu" ? "actif" : "suspendu";
            if (nouveauStatut === "suspendu" && !confirm(t("admin.utilisateurs.confirmer_suspension"))) {
                return;
            }

            const reponse = await appelerApi(`/utilisateurs/${utilisateur.id}/statut`, {
                method: "PUT",
                body: JSON.stringify({ statut: nouveauStatut }),
            });
            if (!reponse.ok) {
                this.erreurListe = (await reponse.json()).erreur;
                return;
            }
            this.chargerUtilisateurs();
        },

        /**
         * Donne ou retire le rôle de responsable à un salarié (colonne est_responsable de la table salaries).
         * La liste est rechargée dans tous les cas pour remettre la case à l'état réel.
         *
         * @async
         * @param {Object} utilisateur - Salarié concerné.
         * @param {boolean} estResponsable - Nouvel état.
         * @returns {Promise<void>}
         */
        async changerResponsable(utilisateur, estResponsable) {
            const reponse = await appelerApi(`/utilisateurs/${utilisateur.id}/responsable`, {
                method: "PUT",
                body: JSON.stringify({ est_responsable: estResponsable }),
            });
            if (!reponse.ok) {
                this.erreurListe = (await reponse.json()).erreur;
            }
            this.chargerUtilisateurs();
        },

        /**
         * Supprime un compte après confirmation, puis recharge la liste.
         *
         * @async
         * @param {number} id - Identifiant du compte.
         * @returns {Promise<void>}
         */
        async supprimer(id) {
            if (!confirm(t("admin.utilisateurs.confirmer_suppression"))) {
                return;
            }

            const reponse = await appelerApi(`/utilisateurs/${id}`, { method: "DELETE" });
            if (!reponse.ok) {
                const resultat = await reponse.json();
                this.erreurListe = resultat.erreur;
                return;
            }

            this.chargerUtilisateurs();
        },
    },
});
