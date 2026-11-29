/**
 * @file Galerie publique des projets d'upcycling (projets.php, adresse /projets), ouverte à tous.
 * - /projets : galerie, avec les projets partagés, le projet mis en avant en grand, le filtre par matériau ;
 * - /projets?materiau=bois : galerie filtrée ;
 * - /projets?projet=12 : un projet, avec avant / après, frise des étapes, auteur, lien vers le forum.
 * Les photos des projets partagés sont publiques : <img src> pointe directement sur l'API.
 * Langue et connexion : mixin vitrine.js.
 * Routes API appelées : GET /api/projets, GET /api/projets/{id}, GET /api/projets/photos/{id}.
 */

/**
 * Matériaux proposés dans le filtre de la galerie ; une autre valeur dans l'adresse est ignorée.
 * @type {Array<string>}
 */
const MATERIAUX_PROJETS = ["bois", "metal", "textile", "verre", "plastique"];

/**
 * Lit la vue demandée dans l'adresse (?projet= ou ?materiau=), en ignorant les valeurs invalides.
 * @returns {{projet: ?number, materiau: string}}
 */
function etatGalerieDeLAdresse() {
    const parametres = new URLSearchParams(window.location.search);
    const projet = Number(parametres.get("projet"));
    const materiau = parametres.get("materiau");
    return {
        projet: Number.isInteger(projet) && projet > 0 ? projet : null,
        materiau: MATERIAUX_PROJETS.includes(materiau) ? materiau : "",
    };
}

demarrerApp({
    mixins: [vitrine],

    /**
     * État de la page : projet ouvert, filtre, recherche et pagination, liste et détail chargés,
     * états de chargement et d'erreur, confirmation de copie du lien.
     * @returns {Object}
     */
    data() {
        const etat = etatGalerieDeLAdresse();
        return {
            materiaux: MATERIAUX_PROJETS,
            projetOuvert: etat.projet,
            materiau: etat.materiau,
            recherche: "",
            page: 1,
            liste: { projets: [], total: 0, page: 1, par_page: 12 },
            detail: null,
            chargement: true,
            erreur: false,
            lienCopie: false,
        };
    },

    computed: {
        /**
         * Vrai si un utilisateur est connecté.
         * @returns {boolean}
         */
        connecte() {
            return Boolean(this.role);
        },

        /**
         * Nombre de pages de la galerie (au moins une).
         * @returns {number}
         */
        nombrePages() {
            return Math.max(1, Math.ceil(this.liste.total / this.liste.par_page));
        },

        /**
         * Projet affiché en grand : le premier projet mis en avant, seulement sur la première page et sans recherche.
         * @returns {?Object}
         */
        vedette() {
            if (this.page !== 1 || this.recherche.trim()) {
                return null;
            }
            return this.liste.projets.find((p) => p.mis_en_avant) || null;
        },

        /**
         * Projets de la grille, sans le projet affiché en grand.
         * @returns {Array<Object>}
         */
        projetsGrille() {
            return this.liste.projets.filter((p) => p !== this.vedette);
        },

        /**
         * Adresse de la vue en cours (historique du navigateur, retour après connexion).
         * @returns {string}
         */
        adresseCourante() {
            if (this.projetOuvert) {
                return `/projets?projet=${this.projetOuvert}`;
            }
            return this.materiau ? `/projets?materiau=${this.materiau}` : "/projets";
        },

        /**
         * Lien vers la connexion, avec retour sur la vue en cours.
         * @returns {string}
         */
        lienConnexion() {
            return `${PAGE_CONNEXION}?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        /**
         * Lien vers l'inscription, avec retour sur la vue en cours.
         * @returns {string}
         */
        lienInscription() {
            return `/inscription?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        /**
         * Lien « Discuter sur le forum » : catégorie Projets & réalisations, avec le titre du projet proposé
         * pour un nouveau sujet (paramètre ?nouveau= lu par forum.js).
         * @returns {string}
         */
        lienForum() {
            return this.detail
                ? `/forum?categorie=projets&nouveau=${encodeURIComponent(this.detail.titre)}`
                : "/forum?categorie=projets";
        },
    },

    /**
     * Prépare la recherche au fil de la frappe : la galerie n'est rechargée que 300 ms après la dernière touche.
     */
    created() {
        this.rechercherPlusTard = differer(() => {
            this.page = 1;
            this.chargerGalerie();
        });
    },

    /**
     * Affiche la vue demandée et suit les boutons précédent / suivant du navigateur (événement popstate).
     */
    mounted() {
        window.addEventListener("popstate", () => {
            const etat = etatGalerieDeLAdresse();
            this.projetOuvert = etat.projet;
            this.materiau = etat.materiau;
            this.afficher();
        });
        this.afficher();
    },

    methods: {
        /**
         * Charge le projet ouvert, ou la galerie (en retraduisant alors le titre de l'onglet).
         */
        afficher() {
            if (this.projetOuvert) {
                this.chargerProjet();
            } else {
                traduireElementsStatiques();
                this.chargerGalerie();
            }
        },

        /**
         * Charge une page de la galerie (GET /api/projets) avec le matériau et la recherche.
         * @async
         * @returns {Promise<void>}
         */
        async chargerGalerie() {
            this.chargement = true;
            this.erreur = false;
            const parametres = new URLSearchParams({ page: this.page });
            if (this.materiau) {
                parametres.set("materiau", this.materiau);
            }
            if (this.recherche.trim()) {
                parametres.set("q", this.recherche.trim());
            }
            try {
                const reponse = await appelerApi(`/projets?${parametres}`);
                if (!reponse.ok) {
                    throw new Error();
                }
                this.liste = await reponse.json();
            } catch (erreur) {
                this.erreur = true;
            }
            this.chargement = false;
        },

        /**
         * Charge le projet ouvert (GET /api/projets/{id}). S'il n'est pas partagé publiquement, ou en cas d'erreur,
         * detail reste vide et la page affiche que le projet est introuvable.
         * @async
         * @returns {Promise<void>}
         */
        async chargerProjet() {
            this.chargement = true;
            this.detail = null;
            this.lienCopie = false;
            try {
                const reponse = await appelerApi(`/projets/${this.projetOuvert}`);
                if (reponse.ok) {
                    const projet = await reponse.json();
                    // Un projet privé ne s'affiche ici que pour son auteur, qui le gère depuis « Mes projets »
                    if (projet.partage_public) {
                        this.detail = projet;
                        document.title = `${projet.titre} — UpcycleConnect`;
                    }
                }
            } catch (erreur) {
            }
            this.chargement = false;
        },

        /**
         * Ouvre un projet et ajoute son adresse à l'historique du navigateur.
         * @param {number} id - Identifiant du projet.
         */
        ouvrirProjet(id) {
            this.projetOuvert = id;
            history.pushState(null, "", this.adresseCourante);
            window.scrollTo(0, 0);
            this.afficher();
        },

        /**
         * Revient à la galerie, éventuellement filtrée par un matériau. Le test de type écarte l'objet événement
         * reçu quand la méthode est appelée directement par un @click.
         * @param {string} [materiau=""] - Matériau à filtrer.
         */
        revenirALaGalerie(materiau = "") {
            this.projetOuvert = null;
            this.materiau = typeof materiau === "string" ? materiau : "";
            history.pushState(null, "", this.adresseCourante);
            this.afficher();
        },

        /**
         * Filtre la galerie par matériau ; l'adresse est remplacée (pas de nouvelle entrée d'historique).
         * @param {string} code - Matériau, ou chaîne vide pour tous.
         */
        choisirMateriau(code) {
            this.materiau = code;
            this.page = 1;
            history.replaceState(null, "", this.adresseCourante);
            this.chargerGalerie();
        },

        /**
         * Affiche une autre page de la galerie.
         * @param {number} page - Numéro de page.
         */
        changerPage(page) {
            this.page = page;
            this.chargerGalerie();
            window.scrollTo(0, 0);
        },

        /**
         * Copie l'adresse du projet dans le presse-papiers ; si le navigateur refuse (page non sécurisée),
         * l'adresse est proposée dans une boîte de dialogue pour être copiée à la main.
         * @async
         * @returns {Promise<void>}
         */
        async copierLien() {
            try {
                await navigator.clipboard.writeText(window.location.href);
                this.lienCopie = true;
            } catch (erreur) {
                window.prompt(t("galerie.copier_lien"), window.location.href);
            }
        },

        /**
         * Adresse d'une photo de projet (route publique de l'API).
         * @param {number} id - Identifiant de la photo.
         * @returns {string}
         */
        photo(id) {
            return `${API_BASE_URL}/projets/photos/${id}`;
        },

        /**
         * Groupe affiché sur la carte de l'auteur : Membre, Artisan (professionnel) ou Équipe (salariés et administrateurs).
         * @param {string} role - Rôle de l'auteur.
         * @returns {string} « membre », « artisan » ou « equipe » (clé de traduction).
         */
        groupeRole(role) {
            if (role === "professionnel") {
                return "artisan";
            }
            return ["salarie", "administrateur"].includes(role) ? "equipe" : "membre";
        },

        /**
         * Initiales (deux au plus) affichées dans l'avatar de l'auteur.
         * @param {?string} nom - Nom complet.
         * @returns {string}
         */
        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        /**
         * Date courte (ex. « 12 nov. 2026 »).
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        dateCourte(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "short", year: "numeric" });
        },

        /**
         * Date complète (ex. « 12 novembre 2026 »).
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        dateLongue(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Mois et année (ex. « membre depuis novembre 2026 »).
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },
    },
});
