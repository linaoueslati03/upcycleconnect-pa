/**
 * @file Page de connexion (connexion.php) : envoie l'adresse e-mail et le mot de passe à POST /api/login,
 * garde la session puis envoie l'utilisateur vers l'espace de son rôle, vers « Mon compte » s'il doit changer
 * son mot de passe provisoire, ou vers la page publique d'où il venait (?retour=).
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
            /** @type {boolean} Affiche l'explication « mot de passe oublié » sous le formulaire. */
            aideMotDePasse: false,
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
            if (resultat.doit_changer_mot_de_passe) {
                window.location.href = pageMonCompte();
                return;
            }
            // Arrivée depuis une page publique (ex. le forum) : on y revient, sinon on va dans son espace
            window.location.href = adresseDeRetour() || espace;
        },
    },
});
