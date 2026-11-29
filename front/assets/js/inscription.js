/**
 * @file Page d'inscription (inscription.php) : création d'un compte particulier ou professionnel,
 * puis connexion automatique et arrivée dans son espace (ou retour à la page publique d'origine).
 * Depuis la page d'accueil, /inscription?role=professionnel arrive avec le bon profil déjà choisi.
 * Routes API appelées : GET /api/langues, POST /api/comptes, POST /api/login.
 */

/**
 * Rôles qu'un visiteur peut choisir lui-même ; les autres comptes (salarié, administrateur) sont créés
 * par l'administration. Un ?role= inconnu donne « particulier ».
 * @type {Array<string>}
 */
const ROLES_INSCRIPTION = ["particulier", "professionnel"];

demarrerApp({
    /**
     * @returns {Object} Compte à créer (champs envoyés à POST /api/comptes), confirmation du mot de passe,
     * message d'erreur et indicateur d'envoi en cours (désactive le bouton).
     */
    data() {
        const roleDemande = new URLSearchParams(window.location.search).get("role");
        return {
            compte: {
                role: ROLES_INSCRIPTION.includes(roleDemande) ? roleDemande : "particulier",
                nom: "",
                prenom: "",
                email: "",
                mot_de_passe: "",
                langue_preferee_id: null,
            },
            confirmation: "",
            erreur: "",
            envoi: false,
        };
    },

    /**
     * Retrouve l'identifiant de la langue affichée (GET /api/langues) pour l'enregistrer comme langue préférée.
     * @async
     */
    async mounted() {
        // Le compte garde la langue dans laquelle la personne s'est inscrite
        try {
            const reponse = await appelerApi("/langues");
            if (reponse.ok) {
                const langue = (await reponse.json()).find((l) => l.code === langueCourante());
                this.compte.langue_preferee_id = langue ? langue.id : null;
            }
        } catch (erreur) {
        }
    },

    methods: {
        /**
         * Crée le compte puis connecte la personne avec les mêmes identifiants.
         * Les deux mots de passe saisis doivent être identiques (vérifié avant l'envoi, l'API applique ses propres
         * règles). Si la connexion automatique échoue, le compte existe déjà : on renvoie vers la page de connexion.
         * @async
         * @returns {Promise<void>}
         */
        async creerCompte() {
            this.erreur = "";
            if (this.compte.mot_de_passe !== this.confirmation) {
                this.erreur = t("inscription.mots_de_passe_differents");
                return;
            }
            this.envoi = true;
            oublierConnexion();

            try {
                const reponse = await appelerApi("/comptes", { method: "POST", body: JSON.stringify(this.compte) });
                if (!reponse.ok) {
                    this.erreur = (await reponse.json()).erreur;
                    return;
                }

                const connexion = await appelerApi("/login", {
                    method: "POST",
                    body: JSON.stringify({ email: this.compte.email, mot_de_passe: this.compte.mot_de_passe }),
                });
                const resultat = await connexion.json();
                if (!connexion.ok) {
                    window.location.href = PAGE_CONNEXION;
                    return;
                }
                const espace = ESPACES[resultat.role];
                if (!espace) {
                    this.erreur = t("inscription.compte_cree_espace_indisponible");
                    return;
                }

                enregistrerConnexion(resultat);
                // Arrivée depuis une page publique (ex. le forum) : on y revient, sinon on va dans son espace
                window.location.href = adresseDeRetour() || espace;
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },
    },
});
