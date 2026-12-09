/**
 * @file Page de connexion (connexion.php) : envoie l'adresse e-mail et le mot de passe à POST /api/login,
 * garde la session puis envoie l'utilisateur vers l'espace de son rôle, ou vers la page publique d'où il venait (?retour=).
 * Routes API appelées : GET /api/langues, POST /api/login.
 */

demarrerApp({
    /**
     * @returns {Object} Champs du formulaire, message d'erreur affiché et langues proposées.
     */
    data() {
        return {
            email: "",
            motDePasse: "",
            erreur: "",
            langues: [],
            modeMotDePasseOublie: false,
            envoiReinitialisationEnCours: false,
            messageReinitialisation: "",
            erreurReinitialisation: "",
        };
    },

    /**
     * Charge les langues actives (GET /api/langues) pour le choix de la langue de la page.
     * @async
     */
    async mounted() {
        // Sans réponse de l'API, la liste des langues reste vide : la connexion signalera l'erreur
        try {
            const reponse = await appelerApi("/langues");
            if (reponse.ok) {
                this.langues = await reponse.json();
            }
        } catch (erreur) {
            this.langues = [];
        }
    },

    methods: {
        /** Fonction commune de api.js : enregistre la langue et recharge la page. */
        changerLangue,

        /** Affiche le formulaire de demande de réinitialisation. */
        ouvrirMotDePasseOublie() {
            this.modeMotDePasseOublie = true;
            this.messageReinitialisation = "";
            this.erreurReinitialisation = "";
            this.motDePasse = "";
        },

        /** Revient au formulaire de connexion. */
        revenirConnexion() {
            this.modeMotDePasseOublie = false;
            this.messageReinitialisation = "";
            this.erreurReinitialisation = "";
        },

        /**
         * Demande l'envoi d'un lien de réinitialisation à l'adresse saisie.
         * L'API doit toujours répondre de manière générique, que le compte existe ou non.
         */
        async demanderReinitialisation() {
            this.messageReinitialisation = "";
            this.erreurReinitialisation = "";

            if (!this.email.trim()) {
                this.erreurReinitialisation = "Saisis ton adresse e-mail.";
                return;
            }

            this.envoiReinitialisationEnCours = true;

            try {
                const reponse = await appelerApi("/mot-de-passe-oublie", {
                    method: "POST",
                    body: JSON.stringify({ email: this.email.trim() }),
                });

                let resultat = {};
                try {
                    resultat = await reponse.json();
                } catch (erreur) {
                    // Une réponse sans JSON sera traitée comme une erreur HTTP ci-dessous.
                }

                if (!reponse.ok) {
                    this.erreurReinitialisation = resultat.erreur || "Impossible d'envoyer la demande. Réessaie plus tard.";
                    return;
                }

                this.messageReinitialisation =
                    "Si un compte correspond à cette adresse, un lien de réinitialisation lui sera envoyé.";
            } catch (erreur) {
                this.erreurReinitialisation = t("commun.serveur_injoignable");
            } finally {
                this.envoiReinitialisationEnCours = false;
            }
        },

        /**
         * Connecte l'utilisateur. Toute ancienne session est d'abord effacée. Le message d'erreur de l'API
         * (identifiants faux, compte suspendu…) est affiché tel quel ; un rôle sans espace prévu dans ESPACES
         * est refusé côté page.
         * @async
         * @returns {Promise<void>}
         */
        async seConnecter() {
            this.erreur = "";
            oublierConnexion();

            let reponse;
            try {
                reponse = await appelerApi("/login", {
                    method: "POST",
                    body: JSON.stringify({ email: this.email, mot_de_passe: this.motDePasse }),
                });
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
                return;
            }
            const resultat = await reponse.json();

            if (!reponse.ok) {
                this.erreur = resultat.erreur;
                return;
            }

            const espace = ESPACES[resultat.role];
            if (!espace) {
                this.erreur = t("connexion.espace_indisponible");
                return;
            }

            enregistrerConnexion(resultat);
            // Arrivée depuis une page publique (ex. le forum) : on y revient, sinon on va dans son espace
            window.location.href = adresseDeRetour() || espace;
        },
    },
});
