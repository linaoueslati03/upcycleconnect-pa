/**
 * @file Partie commune aux pages publiques (accueil, forum, galerie des projets) : qui est connecté,
 * et choix de la langue avec drapeaux.
 * S'utilise comme « mixin » Vue : demarrerApp({ mixins: [vitrine], ... }).
 * Langues affichées en drapeaux (bibliothèque flag-icons) ; une langue sans drapeau connu garde son code.
 * Un visiteur déjà connecté voit « Mon espace » à la place de « Se connecter » / « Créer un compte ».
 * Routes API appelées : GET /api/langues, PUT /api/moi/langue (si connecté).
 */

/**
 * Code de langue vers code de pays du drapeau (flag-icons attend un pays : l'anglais devient « gb »).
 * @type {Object<string, string>}
 */
const PAYS_DES_LANGUES = { fr: "fr", en: "gb", es: "es", de: "de", it: "it", pt: "pt", nl: "nl" };

/**
 * Mixin Vue des pages publiques ; ses data, mounted et methods s'ajoutent à ceux de la page.
 * @type {Object}
 */
const vitrine = {
    /**
     * État commun : rôle connecté (null pour un visiteur ou une session absente), adresse de son espace,
     * langues proposées, langue affichée, ouverture du menu des langues et année du pied de page.
     * @returns {Object}
     */
    data() {
        const role = localStorage.getItem("token") ? roleConnecte() : null;
        return {
            role,
            espace: ESPACES[role] || "",
            langues: [],
            langue: langueCourante(),
            menuLangue: false,
            annee: new Date().getFullYear(),
        };
    },

    /**
     * Ferme le menu des langues au clic en dehors, puis charge les langues actives (GET /api/langues).
     * Une erreur réseau laisse simplement la liste vide.
     * @async
     */
    async mounted() {
        // La liste des langues se ferme quand on clique ailleurs
        document.addEventListener("click", (evenement) => {
            if (this.menuLangue && !this.$refs.choixLangue.contains(evenement.target)) {
                this.menuLangue = false;
            }
        });

        try {
            const reponse = await appelerApi("/langues");
            if (reponse.ok) {
                // Langue par défaut (français) en premier, comme sur la maquette
                this.langues = (await reponse.json()).sort((a, b) =>
                    (b.code === LANGUE_PAR_DEFAUT) - (a.code === LANGUE_PAR_DEFAUT) || a.code.localeCompare(b.code));
            }
        } catch (erreur) {
        }
    },

    methods: {
        /**
         * Change de langue sans recharger la page : on charge les textes de la langue choisie, puis on bascule
         * dessus, avec un court fondu (classe « changement-langue », au moins 150 ms) pour éviter le clignotement.
         * Si l'utilisateur est connecté, la langue est aussi enregistrée dans son compte (PUT /api/moi/langue),
         * sans attendre la réponse.
         * @async
         * @param {string} code - Code de la langue choisie.
         * @returns {Promise<void>}
         */
        async choisirLangueVitrine(code) {
            this.menuLangue = false;
            if (code === this.langue) {
                return;
            }
            document.body.classList.add("changement-langue");
            if (localStorage.getItem("token")) {
                appelerApi("/moi/langue", { method: "PUT", body: JSON.stringify({ code }) }).catch(() => {});
            }
            localStorage.setItem("langue", code);
            await Promise.all([chargerMessages(code), new Promise((fin) => setTimeout(fin, 150))]);
            i18n.global.locale.value = code;
            this.langue = code;
            traduireElementsStatiques();
            requestAnimationFrame(() => document.body.classList.remove("changement-langue"));
        },

        /**
         * Code du pays du drapeau d'une langue (l'anglais n'a pas de pays « en »).
         * @param {string} code - Code de la langue.
         * @returns {string} Code du pays, ou chaîne vide si aucun drapeau n'est connu.
         */
        pays(code) {
            return PAYS_DES_LANGUES[code] || "";
        },
    },
};
