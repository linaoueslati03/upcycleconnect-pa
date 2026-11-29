/**
 * @file Application Vue de la page « Dépôts » (espace/depots.php) ; son contenu dépend du rôle :
 * - particulier : demande de dépôt (objet, matériau, poids approximatif) et suivi avec les codes ;
 * - salarié : validation des demandes (avec correction du poids) puis confirmation du dépôt ;
 * - professionnel : récupération d'un objet déposé grâce à son code-barre.
 * Routes API appelées : GET /api/categories, GET /api/conteneurs, GET /api/moi/depots, POST /api/depots
 * (particulier), GET /api/depots (salarié), PUT /api/depots/{id}/statut (salarié et professionnel),
 * GET /api/pro/depots/code-barre/{code} (professionnel).
 */

/**
 * Directive Vue `v-code-barre` : dessine un code-barre Code 128 (même format que celui du bon
 * de dépôt PDF) dans l'élément, et le redessine seulement si le code change.
 * @type {Object}
 */
const directiveCodeBarre = {
    mounted(element, { value }) {
        dessinerCodeBarre(element, value);
    },
    updated(element, { value, oldValue }) {
        if (value !== oldValue) {
            dessinerCodeBarre(element, value);
        }
    },
};

/**
 * Dessine un code-barre avec la bibliothèque JsBarcode (chargée par depots.php) ;
 * ne fait rien si le code est vide ou si la bibliothèque n'a pas pu être chargée.
 * @param {Element} element - Élément SVG ou canvas qui reçoit le dessin.
 * @param {string} code - Code à encoder.
 * @returns {void}
 */
function dessinerCodeBarre(element, code) {
    if (!code || typeof JsBarcode === "undefined") {
        return;
    }
    JsBarcode(element, code, { format: "CODE128", width: 2, height: 70, fontSize: 16, font: "monospace", margin: 8 });
}

/**
 * Crée un formulaire de demande de dépôt vide.
 * @returns {Object}
 */
const formulaireDepotVide = () => ({ description_objet: "", conteneur_id: null, categorie_id: null, poids_kg: null });

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    directives: { codeBarre: directiveCodeBarre },

    /**
     * État de la page, commun aux trois rôles. Pour le salarié : `poidsCorriges` (identifiant du dépôt → poids saisi),
     * `statutSuivant` donne l'étape qui suit chaque statut et `libellesAction` le texte du bouton correspondant.
     * Pour le professionnel : code saisi et objet trouvé.
     * @returns {Object}
     */
    data() {
        return {
            depots: [],
            conteneurs: [],
            categories: [],
            etapes: ETAPES_DEPOT,
            formulaire: formulaireDepotVide(),
            erreur: "",
            erreurListe: "",
            confirmation: false,
            demandeOuverte: false,
            scannerOuvert: false,
            poidsCorriges: {},

            statutSelectionne: "demande",
            filtres: [
                { nom: "salaries.depots.a_valider", valeur: "demande" },
                { nom: "salaries.depots.valides", valeur: "validee" },
                { nom: "salaries.depots.deposes", valeur: "deposee" },
                { nom: "commun.tous", valeur: "" },
            ],
            statutSuivant: { demande: "validee", validee: "deposee" },
            libellesAction: { demande: "salaries.depots.valider_demande", validee: "salaries.depots.confirmer_depot" },

            codeObjet: "",
            objetTrouve: null,
            succes: "",
            recuperationEnCours: false,
        };
    },

    computed: {
        /**
         * Catégories de matériaux encore actives, proposées dans le formulaire de demande.
         * @returns {Array<Object>}
         */
        categoriesActives() {
            return this.categories.filter((c) => c.actif);
        },
    },

    /**
     * Charge les données utiles au rôle : catégories (particulier, salarié), conteneurs et dépôts
     * du particulier, demandes à valider pour le salarié. Le professionnel n'a rien à charger.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        const role = roleConnecte();
        if (role === "particulier" || role === "salarie") {
            const reponse = await appelerApi("/categories");
            if (reponse.ok) {
                this.categories = await reponse.json();
            }
        }
        if (role === "particulier") {
            const reponse = await appelerApi("/conteneurs");
            if (reponse.ok) {
                this.conteneurs = await reponse.json();
            }
            this.chargerDepots();
        } else if (role === "salarie") {
            this.chargerDepotsAValider();
        }
    },

    /**
     * Méthodes de la page ; formaterDate vient de outils.js.
     */
    methods: {
        formaterDate,

        /**
         * Site du conteneur d'un dépôt, ou un tiret s'il est inconnu.
         * @param {number} id - Identifiant du conteneur.
         * @returns {string}
         */
        nomConteneur(id) {
            const conteneur = this.conteneurs.find((c) => c.id === id);
            return conteneur ? conteneur.site : "—";
        },

        /**
         * Nom traduit d'une catégorie de matériau (le libellé enregistré sert de repli sans traduction).
         * @param {number} id - Identifiant de la catégorie.
         * @returns {string}
         */
        nomMateriau(id) {
            const categorie = this.categories.find((c) => c.id === id);
            return categorie ? t("categorie." + categorie.code, categorie.libelle) : "";
        },

        /**
         * Formate un poids en kilogrammes avec au plus une décimale.
         * @param {number} poids - Poids en kg.
         * @returns {string}
         */
        formaterPoids(poids) {
            return `${Number(poids).toLocaleString(langueCourante(), { maximumFractionDigits: 1 })} kg`;
        },

        /**
         * Position d'un statut dans ETAPES_DEPOT, pour colorer les étapes déjà franchies du suivi.
         * @param {string} statut - Statut du dépôt.
         * @returns {number} L'index, ou -1 si le statut n'est pas une étape.
         */
        indexStatut(statut) {
            return ETAPES_DEPOT.indexOf(statut);
        },

        /**
         * Charge les dépôts du particulier connecté.
         * @async
         * @returns {Promise<void>}
         */
        async chargerDepots() {
            const reponse = await appelerApi("/moi/depots");
            if (!reponse.ok) {
                this.erreurListe = t("depots.erreur_chargement");
                return;
            }
            this.depots = await reponse.json();
        },

        /**
         * Ouvre le formulaire vide de demande de dépôt.
         * @returns {void}
         */
        ouvrirDemande() {
            this.formulaire = formulaireDepotVide();
            this.erreur = "";
            this.confirmation = false;
            this.demandeOuverte = true;
        },

        /**
         * Envoie une demande de dépôt (poids converti en nombre, ou null s'il n'est pas renseigné).
         * @async
         * @returns {Promise<void>}
         */
        async demanderDepot() {
            this.erreur = "";
            this.confirmation = false;
            const corps = { ...this.formulaire, poids_kg: this.formulaire.poids_kg ? Number(this.formulaire.poids_kg) : null };
            const reponse = await appelerApi("/depots", { method: "POST", body: JSON.stringify(corps) });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.confirmation = true;
            this.demandeOuverte = false;
            this.formulaire = formulaireDepotVide();
            this.chargerDepots();
        },

        /**
         * Charge, pour le salarié, les dépôts du statut choisi (tous si le filtre est vide)
         * et prépare un champ de poids prérempli avec le poids annoncé pour chacun.
         * @async
         * @returns {Promise<void>}
         */
        async chargerDepotsAValider() {
            const chemin = this.statutSelectionne ? `/depots?statut=${this.statutSelectionne}` : "/depots";
            const reponse = await appelerApi(chemin);
            if (!reponse.ok) {
                this.erreur = t("salaries.depots.erreur_chargement");
                return;
            }
            this.erreur = "";
            this.depots = await reponse.json();
            this.poidsCorriges = Object.fromEntries(this.depots.map((d) => [d.id, d.poids_kg ?? ""]));
        },

        /**
         * Fait passer un dépôt à l'étape suivante (demande → validée → déposée). À la validation,
         * le poids corrigé par le salarié n'est envoyé que s'il diffère du poids annoncé.
         * @async
         * @param {Object} depot - Dépôt de la liste.
         * @returns {Promise<void>}
         */
        async avancer(depot) {
            const corps = { statut: this.statutSuivant[depot.statut] };
            // À la validation, le salarié peut corriger le poids annoncé
            const poids = this.poidsCorriges[depot.id];
            if (depot.statut === "demande" && poids !== "" && poids !== null && Number(poids) !== depot.poids_kg) {
                corps.poids_kg = Number(poids);
            }
            const reponse = await appelerApi(`/depots/${depot.id}/statut`, { method: "PUT", body: JSON.stringify(corps) });
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.chargerDepotsAValider();
        },

        /**
         * Ouvre la fenêtre de saisie du code-barre (professionnel), remise à zéro.
         * @returns {void}
         */
        ouvrirScanner() {
            this.codeObjet = "";
            this.objetTrouve = null;
            this.erreur = "";
            this.succes = "";
            this.scannerOuvert = true;
        },

        /**
         * Recherche l'objet correspondant au code-barre saisi ou scanné. Le code est celui du bon de dépôt ;
         * seuls les objets déposés dans un conteneur sont trouvés.
         * @async
         * @returns {Promise<void>}
         */
        async verifierCode() {
            this.erreur = "";
            this.succes = "";
            this.objetTrouve = null;
            const code = this.codeObjet.trim();
            if (!code) {
                return;
            }
            const reponse = await appelerApi(`/pro/depots/code-barre/${encodeURIComponent(code)}`);
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.objetTrouve = await reponse.json();
        },

        /**
         * Confirme que le professionnel a récupéré l'objet trouvé (statut « recuperee »).
         * @async
         * @returns {Promise<void>}
         */
        async confirmerRecuperation() {
            this.erreur = "";
            this.recuperationEnCours = true;
            const reponse = await appelerApi(`/depots/${this.objetTrouve.id}/statut`, {
                method: "PUT",
                body: JSON.stringify({ statut: "recuperee" }),
            });
            this.recuperationEnCours = false;
            if (!reponse.ok) {
                this.erreur = await messageErreur(reponse);
                return;
            }
            this.succes = t("depots.pro.recuperation_confirmee", { objet: this.objetTrouve.description_objet });
            this.objetTrouve = null;
            this.codeObjet = "";
        },
    },
});
