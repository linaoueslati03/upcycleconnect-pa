/**
 * @file Application Vue de la page « Mon compte » (espace/mon-compte.php), pour les particuliers,
 * les professionnels et les salariés : profil et langue préférée, mot de passe (changement imposé
 * après une réinitialisation par un administrateur), notifications push (OneSignal), documents PDF archivés,
 * et pour le professionnel : informations d'entreprise et abonnement premium.
 * Routes API appelées : GET et PUT /api/moi, GET /api/langues, PUT /api/moi/mot-de-passe,
 * GET /api/moi/documents, GET /api/documents/{id}/pdf, POST /api/moi/notifications/test,
 * PUT /api/pro/entreprise, GET /api/pro/abonnement, POST /api/pro/abonnement/resilier,
 * POST /api/commandes (abonnement, via demarrerAchat).
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page. Chaque bloc modifiable a sa valeur enregistrée (`profil`, `entreprise`)
     * et un brouillon édité dans la fenêtre modale, pour pouvoir annuler sans rien perdre.
     * `etatPush` vaut « verification » tant que l'état réel des notifications n'est pas connu.
     * @returns {Object}
     */
    data() {
        return {
            profil: { nom: "", prenom: "", email: "", langue_preferee_id: null },
            brouillonProfil: { nom: "", prenom: "", email: "", langue_preferee_id: null },
            profilOuvert: false,
            motDePasseOuvert: false,
            langues: [],
            motsDePasse: { ancien_mot_de_passe: "", nouveau_mot_de_passe: "" },
            erreurProfil: "",
            messageProfil: "",
            erreurMotDePasse: "",
            messageMotDePasse: "",
            motDePasseObligatoire: doitChangerMotDePasse(),
            entreprise: { siret: "", adresse: "" },
            brouillonEntreprise: { siret: "", adresse: "" },
            entrepriseOuverte: false,
            erreurEntreprise: "",
            messageEntreprise: "",
            abonnement: null,
            achatEnCours: false,
            resiliationOuverte: false,
            messageAbonnement: "",
            erreurAbonnement: "",
            documents: [],
            etatPush: "verification",
            pushEnCours: false,
            messagePush: "",
            erreurPush: false,
            erreurDocuments: "",
        };
    },

    /**
     * Charge les documents, l'état des notifications push, le compte et les langues ;
     * charge l'abonnement d'un professionnel, et ouvre d'office le changement de mot de passe s'il est imposé.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        this.chargerDocuments();
        this.chargerEtatPush();
        const [reponseCompte, reponseLangues] = await Promise.all([appelerApi("/moi"), appelerApi("/langues")]);
        if (!reponseCompte.ok || !reponseLangues.ok) {
            this.erreurProfil = t("compte.erreur_chargement");
            return;
        }
        const compte = await reponseCompte.json();
        this.motDePasseObligatoire = compte.doit_changer_mot_de_passe;
        this.profil = {
            nom: compte.nom,
            prenom: compte.prenom,
            email: compte.email,
            langue_preferee_id: compte.langue_preferee_id,
        };
        this.entreprise = {
            siret: compte.siret || "",
            adresse: compte.adresse_entreprise || "",
        };
        if (roleConnecte() === "professionnel") {
            this.chargerAbonnement();
        }
        this.langues = await reponseLangues.json();
        if (this.motDePasseObligatoire) {
            this.ouvrirMotDePasse();
        }
    },

    computed: {
        /**
         * Nom de la langue préférée enregistrée, affiché dans le profil.
         * @returns {string|undefined}
         */
        libelleLangue() {
            return this.langues.find((l) => l.id === this.profil.langue_preferee_id)?.libelle;
        },
    },

    methods: {
        formaterDate,

        /**
         * Lit l'état des notifications push : l'état affiché est celui du navigateur et de OneSignal
         * (objet notificationsPush de assets/js/onesignal.js), pas une simple préférence enregistrée,
         * puis suit ses changements. « indisponibles » si le script OneSignal n'est pas chargé.
         * @async
         * @returns {Promise<void>}
         */
        async chargerEtatPush() {
            // Le script OneSignal est chargé en différé : on attend la fin du chargement de la page avant de le lire
            if (document.readyState === "loading") {
                await new Promise((resoudre) => document.addEventListener("DOMContentLoaded", resoudre, { once: true }));
            }
            if (typeof notificationsPush === "undefined") {
                this.etatPush = "indisponibles";
                return;
            }
            this.etatPush = await notificationsPush.etat();
            notificationsPush.surChangement((etat) => {
                this.etatPush = etat;
            });
        },

        /**
         * Demande l'activation des notifications push (autorisation du navigateur puis abonnement OneSignal).
         * @async
         * @returns {Promise<void>}
         */
        async activerPush() {
            this.pushEnCours = true;
            this.messagePush = "";
            try {
                this.etatPush = await notificationsPush.activer();
                this.erreurPush = this.etatPush !== "activees";
                this.messagePush = t(this.erreurPush ? "compte.notifications.non_activees" : "compte.notifications.activees_message");
            } catch (erreur) {
                this.erreurPush = true;
                this.messagePush = t("compte.notifications.non_activees");
            }
            this.pushEnCours = false;
        },

        /**
         * Désactive les notifications push pour ce navigateur.
         * @async
         * @returns {Promise<void>}
         */
        async desactiverPush() {
            this.pushEnCours = true;
            this.messagePush = "";
            try {
                this.etatPush = await notificationsPush.desactiver();
                this.erreurPush = false;
                this.messagePush = t("compte.notifications.desactivees_message");
            } catch (erreur) {
                this.erreurPush = true;
                this.messagePush = t("commun.erreur");
            }
            this.pushEnCours = false;
        },

        /**
         * Demande à l'API d'envoyer une notification de test, et indique si elle a bien été envoyée en push.
         * @async
         * @returns {Promise<void>}
         */
        async testerPush() {
            this.pushEnCours = true;
            this.messagePush = "";
            try {
                const reponse = await appelerApi("/moi/notifications/test", { method: "POST" });
                const resultat = reponse.ok ? await reponse.json() : null;
                this.erreurPush = !resultat || resultat.push !== "envoyee";
                this.messagePush = t(this.erreurPush ? "compte.notifications.test_echec" : "compte.notifications.test_envoye");
            } catch (erreur) {
                this.erreurPush = true;
                this.messagePush = t("compte.notifications.test_echec");
            }
            this.pushEnCours = false;
        },

        /**
         * Charge la liste des PDF archivés au nom de l'utilisateur (contrats, attestations, documents administratifs).
         * @async
         * @returns {Promise<void>}
         */
        async chargerDocuments() {
            try {
                const reponse = await appelerApi("/moi/documents");
                if (!reponse.ok) {
                    this.erreurDocuments = t("commun.erreur_chargement");
                    return;
                }
                this.documents = await reponse.json();
            } catch (erreur) {
                this.erreurDocuments = t("commun.erreur_chargement");
            }
        },

        /**
         * Ouvre un document PDF dans un nouvel onglet (recupererPdf, api.js, car l'API exige le jeton).
         * @async
         * @param {Object} d - Document de la liste.
         * @returns {Promise<void>}
         */
        async ouvrirDocument(d) {
            try {
                await recupererPdf(`/documents/${d.id}/pdf`);
            } catch (erreur) {
                this.erreurDocuments = erreur.message;
            }
        },

        /**
         * Télécharge un document PDF sous le nom « document-<id>.pdf ».
         * @async
         * @param {Object} d - Document de la liste.
         * @returns {Promise<void>}
         */
        async telechargerDocument(d) {
            try {
                await recupererPdf(`/documents/${d.id}/pdf`, { nomFichier: `document-${d.id}.pdf`, telecharger: true });
            } catch (erreur) {
                this.erreurDocuments = erreur.message;
            }
        },

        /**
         * Ouvre la fenêtre de modification du profil, sur une copie des valeurs enregistrées.
         * @returns {void}
         */
        ouvrirProfil() {
            this.brouillonProfil = { ...this.profil };
            this.erreurProfil = "";
            this.messageProfil = "";
            this.profilOuvert = true;
        },

        /**
         * Ouvre la fenêtre de changement de mot de passe avec des champs vides.
         * @returns {void}
         */
        ouvrirMotDePasse() {
            this.motsDePasse = { ancien_mot_de_passe: "", nouveau_mot_de_passe: "" };
            this.erreurMotDePasse = "";
            this.messageMotDePasse = "";
            this.motDePasseOuvert = true;
        },

        /**
         * Enregistre le profil ; si la langue préférée a changé, la page est rechargée dans cette langue.
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerProfil() {
            this.erreurProfil = "";
            this.messageProfil = "";
            const reponse = await appelerApi("/moi", { method: "PUT", body: JSON.stringify(this.brouillonProfil) });
            if (!reponse.ok) {
                this.erreurProfil = await messageErreur(reponse);
                return;
            }
            this.profil = { ...this.brouillonProfil };
            this.profilOuvert = false;
            this.messageProfil = t("compte.profil_enregistre");

            const langue = this.langues.find((l) => l.id === this.profil.langue_preferee_id);
            if (langue && langue.code !== langueCourante()) {
                changerLangue(langue.code);
            }
        },

        /**
         * Change le mot de passe (l'ancien est vérifié par l'API). En cas de succès, l'obligation de changer
         * de mot de passe est levée, y compris dans le navigateur, ce qui débloque les autres pages (exigerConnexion, api.js).
         * @async
         * @returns {Promise<void>}
         */
        async changerMotDePasse() {
            this.erreurMotDePasse = "";
            this.messageMotDePasse = "";
            const reponse = await appelerApi("/moi/mot-de-passe", {
                method: "PUT",
                body: JSON.stringify(this.motsDePasse),
            });
            if (!reponse.ok) {
                this.erreurMotDePasse = await messageErreur(reponse);
                return;
            }
            this.motsDePasse = { ancien_mot_de_passe: "", nouveau_mot_de_passe: "" };
            this.motDePasseOuvert = false;
            this.messageMotDePasse = t("compte.mot_de_passe_modifie");
            this.motDePasseObligatoire = false;
            localStorage.removeItem("changer_mot_de_passe");
        },

        /**
         * Formatage du prix de l'abonnement (outils.js).
         */
        formaterPrix,

        /**
         * Ouvre la fenêtre des informations d'entreprise (SIRET, adresse) du professionnel.
         * @returns {void}
         */
        ouvrirEntreprise() {
            this.brouillonEntreprise = { siret: this.entreprise.siret, adresse: this.entreprise.adresse };
            this.erreurEntreprise = "";
            this.messageEntreprise = "";
            this.entrepriseOuverte = true;
        },

        /**
         * Enregistre le SIRET et l'adresse de l'entreprise, puis affiche les valeurs renvoyées par l'API.
         * @async
         * @returns {Promise<void>}
         */
        async enregistrerEntreprise() {
            this.erreurEntreprise = "";
            const reponse = await appelerApi("/pro/entreprise", { method: "PUT", body: JSON.stringify(this.brouillonEntreprise) });
            if (!reponse.ok) {
                this.erreurEntreprise = await messageErreur(reponse);
                return;
            }
            const donnees = await reponse.json();
            this.entreprise = { siret: donnees.siret, adresse: donnees.adresse_entreprise };
            this.entrepriseOuverte = false;
            this.messageEntreprise = t("compte.entreprise.enregistree");
        },

        /**
         * Charge l'abonnement du professionnel (offre, prix, échéance) ; un échec laisse le bloc vide.
         * @async
         * @returns {Promise<void>}
         */
        async chargerAbonnement() {
            const reponse = await appelerApi("/pro/abonnement");
            if (reponse.ok) {
                this.abonnement = await reponse.json();
            }
        },

        /**
         * Souscrit l'abonnement premium : crée une commande « abonnement » et redirige vers le paiement Stripe
         * (demarrerAchat, outils.js). L'identifiant de référence vaut 0, car l'abonnement ne porte sur aucun élément.
         * @async
         * @returns {Promise<void>}
         */
        async passerPremium() {
            this.erreurAbonnement = "";
            this.achatEnCours = true;
            const erreur = await demarrerAchat("abonnement", 0);
            if (erreur) {
                this.erreurAbonnement = erreur;
                this.achatEnCours = false;
            }
        },

        /**
         * Résilie l'abonnement premium, puis recharge son état.
         * @async
         * @returns {Promise<void>}
         */
        async resilier() {
            this.resiliationOuverte = false;
            this.erreurAbonnement = "";
            const reponse = await appelerApi("/pro/abonnement/resilier", { method: "POST" });
            if (!reponse.ok) {
                this.erreurAbonnement = await messageErreur(reponse);
                return;
            }
            this.messageAbonnement = t("compte.abonnement.resilie");
            this.chargerAbonnement();
        },
    },
});
