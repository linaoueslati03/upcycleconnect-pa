/**
 * @file Gestion des langues de l'interface, page admin/langues.php (réservée aux administrateurs) :
 * ajout d'une langue, import de son fichier de traduction (JSON), activation ou désactivation
 * et suppression. Vérifie aussi que le fichier de traduction de chaque langue est bien publié.
 *
 * Routes API appelées :
 * - GET /api/admin/langues et POST /api/admin/langues ;
 * - PUT /api/admin/langues/{id} : libellé et état actif ;
 * - PUT /api/admin/langues/{id}/traduction : import du fichier JSON de traductions ;
 * - DELETE /api/admin/langues/{id} : suppression (les utilisateurs de cette langue sont basculés).
 * Requête HEAD directe sur LOCALES_URL/{code}.json pour savoir si le fichier existe.
 */
demarrerApp({
    /**
     * État de la page : langues, présence de leur fichier de traduction (code vers booléen),
     * langue par défaut (non supprimable), formulaire d'ajout, fenêtre de suppression et messages.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            langues: [],
            fichiers: {},
            langueParDefaut: LANGUE_PAR_DEFAUT,
            formulaire: { code: "", libelle: "" },
            ajoutOuvert: false,
            suppression: { ouverte: false, langue: null, enCours: false },
            erreurSuppression: "",
            erreur: "",
            succes: "",
            erreurFormulaire: "",
        };
    },

    /**
     * Charge les langues à l'affichage de la page.
     */
    mounted() {
        this.chargerLangues();
    },

    methods: {
        /**
         * Recharge la liste des langues puis vérifie leurs fichiers de traduction.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerLangues() {
            const reponse = await appelerApi("/admin/langues");
            if (!reponse.ok) {
                this.erreur = t("admin.langues.erreur_chargement");
                return;
            }
            this.langues = await reponse.json();
            this.verifierFichiers();
        },

        /**
         * Vérifie, langue par langue, que le fichier de traduction est accessible (requête HEAD
         * sans cache), pour signaler une langue déclarée mais encore sans traductions.
         *
         * @async
         * @returns {Promise<void>}
         */
        async verifierFichiers() {
            for (const langue of this.langues) {
                try {
                    const reponse = await fetch(`${LOCALES_URL}/${langue.code}.json`, { method: "HEAD", cache: "no-store" });
                    this.fichiers[langue.code] = reponse.ok;
                } catch (erreur) {
                    this.fichiers[langue.code] = false;
                }
            }
        },

        /**
         * Ouvre la fenêtre d'ajout d'une langue avec un formulaire vide.
         */
        ouvrirAjout() {
            this.formulaire = { code: "", libelle: "" };
            this.erreurFormulaire = "";
            this.ajoutOuvert = true;
        },

        /**
         * Crée la langue saisie (code et libellé), puis recharge la liste.
         *
         * @async
         * @returns {Promise<void>}
         */
        async ajouter() {
            this.erreurFormulaire = "";
            const reponse = await appelerApi("/admin/langues", {
                method: "POST",
                body: JSON.stringify(this.formulaire),
            });
            if (!reponse.ok) {
                this.erreurFormulaire = (await reponse.json()).erreur;
                return;
            }
            this.ajoutOuvert = false;
            this.chargerLangues();
        },

        /**
         * Envoie le fichier JSON choisi comme traductions d'une langue. Le champ fichier est vidé
         * aussitôt pour pouvoir réimporter le même fichier. Affiche le nombre de textes importés.
         *
         * @async
         * @param {Object} langue - Langue concernée.
         * @param {Event} evenement - Événement change du champ fichier.
         * @returns {Promise<void>}
         */
        async importer(langue, evenement) {
            this.erreur = "";
            this.succes = "";
            const fichier = evenement.target.files[0];
            evenement.target.value = "";
            if (!fichier) {
                return;
            }

            const reponse = await appelerApi(`/admin/langues/${langue.id}/traduction`, {
                method: "PUT",
                body: await fichier.text(),
            });
            const resultat = await reponse.json();
            if (!reponse.ok) {
                this.erreur = resultat.erreur;
                return;
            }
            this.succes = t("admin.langues.import_reussi", { langue: langue.libelle, nombre: resultat.textes });
            this.verifierFichiers();
        },

        /**
         * Ouvre la fenêtre de confirmation de suppression d'une langue.
         *
         * @param {Object} langue - Langue à supprimer.
         */
        demanderSuppression(langue) {
            this.erreurSuppression = "";
            this.suppression = { ouverte: true, langue, enCours: false };
        },

        /**
         * Supprime la langue confirmée. L'API bascule ses utilisateurs vers une autre langue
         * et renvoie leur nombre. Les traductions en cache sont oubliées ; si l'administrateur
         * utilisait cette langue, l'interface repasse sur la langue par défaut (rechargement de la page).
         *
         * @async
         * @returns {Promise<void>}
         */
        async supprimer() {
            const langue = this.suppression.langue;
            this.erreurSuppression = "";
            this.succes = "";
            this.suppression.enCours = true;
            try {
                const reponse = await appelerApi(`/admin/langues/${langue.id}`, { method: "DELETE" });
                if (!reponse.ok) {
                    this.erreurSuppression = (await reponse.json()).erreur;
                    return;
                }
                const resultat = await reponse.json();
                this.suppression.ouverte = false;
                this.succes = t("admin.langues.supprimee", { langue: langue.libelle, nombre: resultat.utilisateurs_bascules });
                try {
                    localStorage.removeItem(`traductions_${langue.code}`);
                } catch (erreur) {
                }
                if (langueCourante() === langue.code) {
                    changerLangue(LANGUE_PAR_DEFAUT);
                    return;
                }
                this.chargerLangues();
            } finally {
                this.suppression.enCours = false;
            }
        },

        /**
         * Active ou désactive une langue (son libellé est renvoyé tel quel).
         *
         * @async
         * @param {Object} langue - Langue concernée.
         * @returns {Promise<void>}
         */
        async basculer(langue) {
            this.erreur = "";
            const reponse = await appelerApi(`/admin/langues/${langue.id}`, {
                method: "PUT",
                body: JSON.stringify({ libelle: langue.libelle, actif: !langue.actif }),
            });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerLangues();
        },
    },
});
