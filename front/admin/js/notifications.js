/**
 * @file Envoi de notifications push, page admin/notifications.php (réservée aux administrateurs).
 * L'administrateur choisit une cible (tout le monde, particuliers, professionnels, un utilisateur
 * précis ou les acteurs dont la prochaine action prédite correspond à une classe), voit le nombre
 * de destinataires avant d'envoyer, rédige le message en français et en anglais, puis consulte
 * l'historique paginé des envois.
 *
 * Routes API appelées :
 * - GET /api/admin/notifications/destinataires?cible=… : nombre de destinataires (aperçu) ;
 * - GET /api/utilisateurs?recherche=…&statut=actif : recherche d'un destinataire précis ;
 * - POST /api/admin/notifications : envoi ;
 * - GET /api/admin/notifications?page=… : historique.
 */

/**
 * Cibles possibles d'une notification (mêmes valeurs que ciblesNotification côté API).
 *
 * @type {Array<string>}
 */
const CIBLES = ["tous", "particuliers", "professionnels", "utilisateur", "prediction"];
/**
 * Classes de prochaine action prédite, pour la cible "prediction" (module de prédiction du reporting).
 *
 * @type {Array<string>}
 */
const CLASSES = ["formation", "atelier", "evenement", "depot", "achat_annonce", "premium"];
/**
 * Identifiants des rôles pouvant recevoir une notification individuelle :
 * 1 = particulier, 2 = professionnel (ordre d'insertion de la table roles).
 *
 * @type {Array<number>}
 */
const ROLES_ACTEURS = [1, 2];

/**
 * Crée un formulaire de notification vide (cible « tous » par défaut).
 *
 * @returns {Object} Nouveau formulaire.
 */
function formulaireVide() {
    return {
        cible: "tous", destinataire_id: null, classe_predite: "formation",
        titre_fr: "", message_fr: "", titre_en: "", message_en: "",
    };
}

demarrerApp({
    /**
     * État de la page : référentiels, formulaire et destinataire choisi, recherche (avec son minuteur),
     * aperçu du nombre de destinataires, état et résultat de l'envoi, historique paginé.
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            cibles: CIBLES,
            classes: CLASSES,
            formulaire: formulaireVide(),
            formulaireOuvert: false,
            destinataire: null,
            recherche: "",
            resultatsRecherche: [],
            delaiRecherche: null,
            apercu: null,
            envoiEnCours: false,
            resultat: null,
            erreur: "",
            historique: { notifications: [], total: 0, par_page: 20 },
            page: 1,
        };
    },

    computed: {
        /**
         * Nombre de pages de l'historique (au moins une).
         *
         * @returns {number}
         */
        nombrePages() {
            return Math.max(1, Math.ceil(this.historique.total / this.historique.par_page));
        },

        /**
         * Message affiché après un envoi : nombre de destinataires si l'envoi a réussi,
         * erreur du service d'envoi sinon.
         *
         * @returns {string}
         */
        messageResultat() {
            if (!this.resultat) {
                return "";
            }
            if (this.resultat.statut === "envoyee") {
                return t("admin.notifications.envoyee", { nombre: this.resultat.nb_destinataires });
            }
            return t("admin.notifications.echec", { erreur: this.resultat.erreur });
        },
    },

    /**
     * Calcule l'aperçu pour la cible par défaut et charge la première page de l'historique.
     */
    mounted() {
        this.actualiserApercu();
        this.chargerHistorique(1);
    },

    methods: {
        /**
         * Met en forme une date et une heure courtes selon la langue de l'interface.
         *
         * @param {string} date - Date au format ISO.
         * @returns {string} Date lisible.
         */
        formaterDate(date) {
            return new Date(date).toLocaleString(langueCourante(), {
                day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        /**
         * Libellé de la cible d'une notification de l'historique, complété par le destinataire
         * ou par la classe prédite selon le cas.
         *
         * @param {Object} notification - Notification de l'historique.
         * @returns {string}
         */
        libelleCible(notification) {
            const libelle = t(`admin.notifications.cibles.${notification.cible}`);
            if (notification.cible === "utilisateur") {
                return `${libelle} : ${notification.destinataire || "—"}`;
            }
            if (notification.cible === "prediction") {
                return `${libelle} : ${t(`admin.reporting.predictions.classe.${notification.classe_predite}`)}`;
            }
            return libelle;
        },

        /**
         * Extrait le message d'erreur d'une réponse de l'API, avec un message générique
         * si le corps n'est pas du JSON.
         *
         * @async
         * @param {Response} reponse - Réponse en erreur.
         * @returns {Promise<string>} Message à afficher.
         */
        async lireErreur(reponse) {
            try {
                return (await reponse.json()).erreur || t("commun.erreur");
            } catch (erreur) {
                return t("commun.erreur");
            }
        },

        /**
         * Paramètres d'adresse décrivant la cible choisie, pour l'aperçu des destinataires.
         *
         * @returns {URLSearchParams}
         */
        parametresCible() {
            const parametres = new URLSearchParams({ cible: this.formulaire.cible });
            if (this.formulaire.cible === "utilisateur" && this.formulaire.destinataire_id) {
                parametres.set("destinataire_id", this.formulaire.destinataire_id);
            }
            if (this.formulaire.cible === "prediction") {
                parametres.set("classe_predite", this.formulaire.classe_predite);
            }
            return parametres;
        },

        /**
         * Recalcule le nombre de destinataires de la cible choisie. Pour un utilisateur précis,
         * rien n'est demandé tant qu'aucun destinataire n'est choisi.
         *
         * @async
         * @returns {Promise<void>}
         */
        async actualiserApercu() {
            this.apercu = null;
            if (this.formulaire.cible === "utilisateur" && !this.formulaire.destinataire_id) {
                return;
            }
            const reponse = await appelerApi(`/admin/notifications/destinataires?${this.parametresCible()}`);
            if (reponse.ok) {
                this.apercu = (await reponse.json()).nombre;
            }
        },

        /**
         * Ouvre le formulaire d'envoi en effaçant le résultat précédent.
         */
        ouvrirFormulaire() {
            this.resultat = null;
            this.erreur = "";
            this.formulaireOuvert = true;
        },

        /**
         * Réagit à un changement de cible : efface les messages et le destinataire précédent
         * (ce qui recalcule l'aperçu).
         */
        changerCible() {
            this.resultat = null;
            this.erreur = "";
            this.retirerDestinataire();
        },

        /**
         * Recherche, 250 ms après la dernière frappe, des utilisateurs actifs correspondant au texte
         * (au moins deux caractères) ; ne garde que les particuliers et professionnels, huit au plus.
         */
        rechercherDestinataires() {
            clearTimeout(this.delaiRecherche);
            this.delaiRecherche = setTimeout(async () => {
                const texte = this.recherche.trim();
                if (texte.length < 2) {
                    this.resultatsRecherche = [];
                    return;
                }
                const reponse = await appelerApi(`/utilisateurs?${new URLSearchParams({ recherche: texte, statut: "actif" })}`);
                if (reponse.ok) {
                    const { utilisateurs } = await reponse.json();
                    this.resultatsRecherche = utilisateurs.filter((u) => ROLES_ACTEURS.includes(u.role_id)).slice(0, 8);
                }
            }, 250);
        },

        /**
         * Retient l'utilisateur choisi comme destinataire et met l'aperçu à jour.
         *
         * @param {Object} utilisateur - Utilisateur proposé.
         */
        choisirDestinataire(utilisateur) {
            this.destinataire = utilisateur;
            this.formulaire.destinataire_id = utilisateur.id;
            this.resultatsRecherche = [];
            this.actualiserApercu();
        },

        /**
         * Retire le destinataire choisi, vide la recherche et met l'aperçu à jour.
         */
        retirerDestinataire() {
            this.destinataire = null;
            this.formulaire.destinataire_id = null;
            this.recherche = "";
            this.resultatsRecherche = [];
            this.actualiserApercu();
        },

        /**
         * Envoie la notification après confirmation (avec le nombre de destinataires).
         * Le destinataire n'est transmis que pour la cible "utilisateur". Si l'envoi réussit,
         * le formulaire est vidé en gardant la cible et la classe choisies ; l'historique est rechargé
         * dans tous les cas, car un échec du service d'envoi y est aussi enregistré.
         *
         * @async
         * @returns {Promise<void>}
         */
        async envoyer() {
            this.erreur = "";
            this.resultat = null;
            if (!confirm(t("admin.notifications.confirmer", { nombre: this.apercu }))) {
                return;
            }
            this.envoiEnCours = true;
            try {
                const corps = { ...this.formulaire };
                if (corps.cible !== "utilisateur") {
                    corps.destinataire_id = null;
                }
                const reponse = await appelerApi("/admin/notifications", { method: "POST", body: JSON.stringify(corps) });
                if (!reponse.ok) {
                    this.erreur = await this.lireErreur(reponse);
                    return;
                }
                this.resultat = await reponse.json();
                if (this.resultat.statut === "envoyee") {
                    const { cible, classe_predite: classe } = this.formulaire;
                    this.formulaire = { ...formulaireVide(), cible, classe_predite: classe };
                    this.retirerDestinataire();
                    this.formulaireOuvert = false;
                }
                this.chargerHistorique(1);
            } finally {
                this.envoiEnCours = false;
            }
        },

        /**
         * Charge une page de l'historique des notifications envoyées.
         *
         * @async
         * @param {number} page - Numéro de page (à partir de 1).
         * @returns {Promise<void>}
         */
        async chargerHistorique(page) {
            const reponse = await appelerApi(`/admin/notifications?page=${page}`);
            if (!reponse.ok) {
                this.erreur = await this.lireErreur(reponse);
                return;
            }
            this.historique = await reponse.json();
            this.page = page;
        },
    },
});
