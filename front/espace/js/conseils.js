/**
 * @file Application Vue de la page « Conseils » (espace/conseils.php), pour les particuliers et les salariés.
 * Tout le monde lit les conseils publiés (recherche par mot-clé et filtre par catégorie) ;
 * le salarié rédige en plus ses propres articles (brouillon ou publication) et suit leur statut.
 * Routes API appelées : GET /api/conseils, GET /api/salaries/conseils (salarié),
 * POST /api/conseils et PUT /api/conseils/{id} (salarié).
 */

/**
 * Valeurs d'un formulaire d'article vide (création d'un nouvel article).
 * @type {{id: ?number, titre: string, categorie: string, contenu: string}}
 */
const ARTICLE_VIDE = { id: null, titre: "", categorie: "", contenu: "" };

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : la première partie sert à la lecture des conseils publiés,
     * la seconde à la rédaction des articles du salarié.
     * @returns {Object}
     */
    data() {
        return {
            conseils: [],
            recherche: "",
            categorie: "",
            selection: null,
            erreur: "",

            articles: [],
            formulaireVisible: false,
            formulaire: { ...ARTICLE_VIDE },
            erreurArticle: "",
        };
    },

    computed: {
        /**
         * Catégories distinctes présentes dans les conseils publiés (pour le filtre), sans valeur vide.
         * @returns {Array<string>}
         */
        categories() {
            return [...new Set(this.conseils.map((c) => c.categorie).filter(Boolean))];
        },

        /**
         * Conseils correspondant à la catégorie choisie et dont le titre ou le contenu contient
         * le mot-clé recherché (sans tenir compte des majuscules).
         * @returns {Array<Object>}
         */
        conseilsFiltres() {
            const motCle = this.recherche.toLowerCase();
            return this.conseils.filter((c) =>
                (!this.categorie || c.categorie === this.categorie) &&
                (c.titre.toLowerCase().includes(motCle) || c.contenu.toLowerCase().includes(motCle))
            );
        },
    },

    /**
     * Charge les conseils publiés, et les articles du salarié si l'utilisateur connecté en est un.
     * @returns {void}
     */
    mounted() {
        this.chargerConseils();
        if (roleConnecte() === "salarie") {
            this.chargerArticles();
        }
    },

    /**
     * Méthodes de la page ; formaterDate et formaterStatut viennent de outils.js.
     */
    methods: {
        formaterDate,
        formaterStatut,

        /**
         * Charge la liste des conseils publiés.
         * @async
         * @returns {Promise<void>}
         */
        async chargerConseils() {
            const reponse = await appelerApi("/conseils");
            if (!reponse.ok) {
                this.erreur = t("conseils.erreur_chargement");
                return;
            }
            this.conseils = await reponse.json();
        },

        /**
         * Charge les articles rédigés par le salarié connecté, quel que soit leur statut.
         * @async
         * @returns {Promise<void>}
         */
        async chargerArticles() {
            const reponse = await appelerApi("/salaries/conseils");
            if (!reponse.ok) {
                this.erreurArticle = t("salaries.articles.erreur_chargement");
                return;
            }
            this.articles = await reponse.json();
        },

        /**
         * Ouvre le formulaire vide pour rédiger un nouvel article.
         * @returns {void}
         */
        nouvelArticle() {
            this.formulaire = { ...ARTICLE_VIDE };
            this.formulaireVisible = true;
            this.erreurArticle = "";
        },

        /**
         * Ouvre le formulaire prérempli avec un article existant.
         * @param {Object} article - Article choisi dans la liste du salarié.
         * @returns {void}
         */
        modifier(article) {
            this.formulaire = {
                id: article.id,
                titre: article.titre,
                categorie: article.categorie || "",
                contenu: article.contenu,
            };
            this.formulaireVisible = true;
            this.erreurArticle = "";
        },

        /**
         * Crée (POST) ou met à jour (PUT) l'article du formulaire avec le statut demandé,
         * puis recharge les deux listes, puisqu'un article peut changer de visibilité.
         * @async
         * @param {string} statut - Statut demandé par le bouton cliqué (« brouillon » ou « publie »).
         * @returns {Promise<void>}
         */
        async enregistrer(statut) {
            this.erreurArticle = "";
            const id = this.formulaire.id;
            const reponse = await appelerApi(id ? `/conseils/${id}` : "/conseils", {
                method: id ? "PUT" : "POST",
                body: JSON.stringify({
                    titre: this.formulaire.titre,
                    contenu: this.formulaire.contenu,
                    categorie: this.formulaire.categorie || null,
                    statut: statut,
                }),
            });
            if (!reponse.ok) {
                this.erreurArticle = (await reponse.json()).erreur;
                return;
            }

            this.formulaireVisible = false;
            this.chargerArticles();
            this.chargerConseils();
        },
    },
});
