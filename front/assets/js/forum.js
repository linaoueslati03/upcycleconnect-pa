/**
 * @file Forum public (forum.php, adresse /forum), sur le modèle d'un forum classique. Trois vues sur la même page :
 * - /forum : index, avec les catégories, leurs sujets et messages, le dernier message ;
 * - /forum?categorie=bois : tableau des sujets de la catégorie (épinglés en haut) ; une recherche donne le même tableau ;
 * - /forum?sujet=12 : les messages du sujet, avec la carte de leur auteur.
 * Ces adresses sont partageables et le bouton « retour » du navigateur est pris en compte.
 * Lisible par tous ; écrire, répondre, citer et signaler sont réservés aux inscrits connectés.
 * Les règles de visibilité sont appliquées par l'API (api/internal/api/forums.go).
 * Langue et connexion : mixin vitrine.js.
 *
 * Routes API appelées : GET /api/forums/categories, GET /api/forums/sujets, GET /api/forums/sujets/{id},
 * POST /api/forums/sujets, POST /api/forums/sujets/{id}/messages, POST /api/forums/messages/{id}/signalement.
 */

/**
 * Codes des catégories du forum, les mêmes que la migration 030 (les noms sont dans les fichiers de langue :
 * forums.categories.<code>). Sert aussi à refuser une catégorie inconnue dans l'adresse.
 * @type {Array<string>}
 */
const CATEGORIES_FORUM = ["entraide", "bois", "textile", "metal_verre_plastique", "recup", "projets", "communaute"];

/**
 * Message d'erreur renvoyé par l'API, ou message générique si la réponse n'est pas du JSON.
 * @async
 * @param {Response} reponse - Réponse en erreur.
 * @returns {Promise<string>}
 */
async function lireErreur(reponse) {
    try {
        return (await reponse.json()).erreur || t("commun.erreur");
    } catch (erreur) {
        return t("commun.erreur");
    }
}

/**
 * Lit la vue demandée dans l'adresse (?sujet= ou ?categorie=), en ignorant les valeurs invalides.
 * @returns {{sujet: ?number, categorie: string}}
 */
function etatDeLAdresse() {
    const parametres = new URLSearchParams(window.location.search);
    const sujet = Number(parametres.get("sujet"));
    const categorie = parametres.get("categorie");
    return {
        sujet: Number.isInteger(sujet) && sujet > 0 ? sujet : null,
        categorie: CATEGORIES_FORUM.includes(categorie) ? categorie : "",
    };
}

demarrerApp({
    mixins: [vitrine],

    /**
     * État de la page : vue demandée, recherche, tri et pagination ; données des trois vues (index, liste, detail) ;
     * états de chargement et messages ; formulaires « nouveau sujet » et « signalement ».
     * etatSujet vaut « reserve » (sujet réservé aux membres) ou « introuvable » quand le sujet ne peut pas être affiché.
     * @returns {Object}
     */
    data() {
        const etat = etatDeLAdresse();
        return {
            codesCategories: CATEGORIES_FORUM,
            sujetOuvert: etat.sujet,
            categorie: etat.categorie,
            recherche: "",
            tri: "recents",
            page: 1,

            index: null,
            liste: { sujets: [], total: 0, page: 1, par_page: 20, reserves_membres: 0 },
            detail: null,
            etatSujet: "",
            reponse: "",

            chargement: true,
            erreurChargement: false,
            envoi: false,
            message: "",
            erreur: "",

            nouveauSujetOuvert: false,
            nouveauSujet: { categorie: "", titre: "", contenu: "", visibilite: "public" },
            signalementOuvert: false,
            messageSignale: null,
            motif: "",
        };
    },

    computed: {
        /**
         * Vue à afficher : « sujet » si un sujet est ouvert, « liste » si une catégorie ou une recherche est en cours,
         * sinon « index ».
         * @returns {string}
         */
        vue() {
            if (this.sujetOuvert) {
                return "sujet";
            }
            return this.categorie || this.recherche.trim() ? "liste" : "index";
        },

        /**
         * Catégorie affichée dans le fil d'Ariane (celle de la liste, ou celle du sujet ouvert).
         * @returns {string}
         */
        categorieCourante() {
            if (this.vue === "sujet") {
                return this.detail ? this.detail.sujet.categorie : "";
            }
            return this.categorie;
        },

        /**
         * Vrai si un utilisateur est connecté (il peut alors écrire, répondre et signaler).
         * @returns {boolean}
         */
        connecte() {
            return Boolean(this.role);
        },

        /**
         * Vrai pour un salarié ou un administrateur (affichage seulement : l'API contrôle les droits de modération).
         * @returns {boolean}
         */
        moderateur() {
            return ["salarie", "administrateur"].includes(this.role);
        },

        /**
         * Nombre de pages du tableau des sujets (au moins une).
         * @returns {number}
         */
        nombrePages() {
            return Math.max(1, Math.ceil(this.liste.total / this.liste.par_page));
        },

        /**
         * Adresse de la vue en cours, utilisée pour l'historique du navigateur et pour revenir ici
         * après la connexion ou l'inscription.
         * @returns {string}
         */
        adresseCourante() {
            if (this.sujetOuvert) {
                return `/forum?sujet=${this.sujetOuvert}`;
            }
            return this.categorie ? `/forum?categorie=${this.categorie}` : "/forum";
        },

        /**
         * Lien vers la connexion, avec retour sur la vue en cours du forum.
         * @returns {string}
         */
        lienConnexion() {
            return `${PAGE_CONNEXION}?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        /**
         * Lien vers l'inscription, avec retour sur la vue en cours du forum.
         * @returns {string}
         */
        lienInscription() {
            return `/inscription?retour=${encodeURIComponent(this.adresseCourante)}`;
        },
    },

    /**
     * Prépare la recherche au fil de la frappe : la liste n'est rechargée que 300 ms après la dernière touche.
     */
    created() {
        this.rechercherPlusTard = differer(() => {
            this.page = 1;
            this.afficher();
        });
    },

    /**
     * Affiche la vue demandée et suit les boutons précédent / suivant du navigateur (événement popstate).
     * Si l'adresse contient ?nouveau=, ouvre le formulaire de nouveau sujet prérempli avec ce titre.
     */
    mounted() {
        window.addEventListener("popstate", () => {
            const etat = etatDeLAdresse();
            this.sujetOuvert = etat.sujet;
            this.categorie = etat.categorie;
            this.recherche = "";
            this.page = 1;
            this.afficher();
        });
        this.afficher();

        // Arrivée depuis « Discuter sur le forum » d'un projet : « Nouveau sujet » prérempli avec son titre
        const titrePropose = new URLSearchParams(window.location.search).get("nouveau");
        if (titrePropose && this.connecte) {
            this.ouvrirNouveauSujet();
            this.nouveauSujet.titre = titrePropose.slice(0, 150);
        }
    },

    methods: {
        /**
         * Change de vue et ajoute l'adresse correspondante à l'historique du navigateur.
         * @param {Object} vue - { sujet: 12 }, { categorie: "bois" } ou {} pour l'index.
         * @param {?number} [vue.sujet=null] - Sujet à ouvrir.
         * @param {string} [vue.categorie=""] - Catégorie à lister.
         */
        allerA({ sujet = null, categorie = "" }) {
            this.sujetOuvert = sujet;
            this.categorie = categorie;
            this.recherche = "";
            this.page = 1;
            this.message = "";
            history.pushState(null, "", this.adresseCourante);
            window.scrollTo(0, 0);
            this.afficher();
        },

        /**
         * Charge les données de la vue en cours. Les textes statiques sont retraduits (titre de l'onglet),
         * sauf pour un sujet, dont le titre devient celui de l'onglet.
         */
        afficher() {
            this.erreurChargement = false;
            if (this.vue === "sujet") {
                this.chargerSujet();
            } else if (this.vue === "liste") {
                this.chargerListe();
            } else {
                this.chargerIndex();
            }
            if (this.vue !== "sujet") {
                traduireElementsStatiques();
            }
        },

        /**
         * Charge une route de l'API dans une propriété de data, en gérant l'indicateur de chargement et l'erreur.
         * @async
         * @param {string} chemin - Route de l'API.
         * @param {string} cible - Nom de la propriété à remplir (« index » ou « liste »).
         * @returns {Promise<void>}
         */
        async charger(chemin, cible) {
            this.chargement = true;
            try {
                const reponse = await appelerApi(chemin);
                if (!reponse.ok) {
                    throw new Error();
                }
                this[cible] = await reponse.json();
            } catch (erreur) {
                this.erreurChargement = true;
            }
            this.chargement = false;
        },

        /**
         * Charge l'index du forum (GET /api/forums/categories).
         * @returns {Promise<void>}
         */
        chargerIndex() {
            return this.charger("/forums/categories", "index");
        },

        /**
         * Charge le tableau des sujets (GET /api/forums/sujets) avec le tri, la page, la catégorie et la recherche.
         * @returns {Promise<void>}
         */
        chargerListe() {
            const parametres = new URLSearchParams({ tri: this.tri, page: this.page });
            if (this.categorie) {
                parametres.set("categorie", this.categorie);
            }
            if (this.recherche.trim()) {
                parametres.set("q", this.recherche.trim());
            }
            return this.charger(`/forums/sujets?${parametres}`, "liste");
        },

        /**
         * Charge un sujet et ses messages (GET /api/forums/sujets/{id}). Un 401 signifie que le sujet est réservé
         * aux membres connectés, un 404 qu'il n'existe pas ou n'est pas visible.
         * @async
         * @returns {Promise<void>}
         */
        async chargerSujet() {
            this.chargement = true;
            this.detail = null;
            this.etatSujet = "";
            this.erreur = "";
            this.reponse = "";
            try {
                const reponse = await appelerApi(`/forums/sujets/${this.sujetOuvert}`);
                if (reponse.status === 401) {
                    this.etatSujet = "reserve";
                } else if (reponse.status === 404) {
                    this.etatSujet = "introuvable";
                } else if (!reponse.ok) {
                    this.erreurChargement = true;
                } else {
                    this.detail = await reponse.json();
                    document.title = `${this.detail.sujet.titre} — UpcycleConnect`;
                }
            } catch (erreur) {
                this.erreurChargement = true;
            }
            this.chargement = false;
        },

        /**
         * Change l'ordre du tableau des sujets et revient à la première page.
         * @param {string} option - Ordre choisi (ex. « recents »).
         */
        trier(option) {
            this.tri = option;
            this.page = 1;
            this.chargerListe();
        },

        /**
         * Affiche une autre page du tableau des sujets.
         * @param {number} page - Numéro de page.
         */
        changerPage(page) {
            this.page = page;
            this.chargerListe();
            window.scrollTo(0, 0);
        },

        /**
         * Ouvre le formulaire de nouveau sujet, avec la catégorie en cours déjà choisie.
         */
        ouvrirNouveauSujet() {
            this.nouveauSujet = { categorie: this.categorie, titre: "", contenu: "", visibilite: "public" };
            this.erreur = "";
            this.nouveauSujetOuvert = true;
        },

        /**
         * Crée un sujet (POST /api/forums/sujets) puis l'ouvre. Le message affiché dépend du statut renvoyé :
         * publié tout de suite (« valide ») ou envoyé en attente de modération.
         * @async
         * @returns {Promise<void>}
         */
        async creerSujet() {
            this.erreur = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi("/forums/sujets", {
                    method: "POST",
                    body: JSON.stringify(this.nouveauSujet),
                });
                if (!reponse.ok) {
                    this.erreur = await lireErreur(reponse);
                    return;
                }
                const sujet = await reponse.json();
                this.nouveauSujetOuvert = false;
                this.allerA({ sujet: sujet.id });
                this.message = sujet.statut === "valide" ? t("forums.publie") : t("forums.envoye");
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        /**
         * Cite un message dans la réponse : ajoute son texte (sans ses propres citations), chaque ligne précédée
         * de « > », puis place le curseur à la fin de la zone de réponse.
         * @param {Object} m - Message cité (contenu, auteur).
         */
        citer(m) {
            const lignes = m.contenu.split("\n").filter((ligne) => !ligne.startsWith(">") && ligne.trim());
            const citation = [t("forums.a_ecrit", { auteur: m.auteur }), ...lignes].map((ligne) => "> " + ligne).join("\n");
            this.reponse = (this.reponse.trim() ? this.reponse.trimEnd() + "\n\n" : "") + citation + "\n\n";
            this.$nextTick(() => {
                const zone = this.$refs.reponse;
                zone.scrollIntoView({ behavior: "smooth", block: "center" });
                zone.focus();
                zone.setSelectionRange(zone.value.length, zone.value.length);
            });
        },

        /**
         * Découpe un message en paragraphes et en citations (lignes qui commencent par « > »).
         * Le texte est affiché tel quel (jamais interprété comme du HTML).
         * @param {string} contenu - Texte du message.
         * @returns {Array<{citation: boolean, texte: string}>} Blocs consécutifs, sans bloc vide.
         */
        blocs(contenu) {
            const blocs = [];
            for (const ligne of contenu.split("\n")) {
                const citation = ligne.startsWith(">");
                const texte = citation ? ligne.replace(/^>\s?/, "") : ligne;
                const precedent = blocs[blocs.length - 1];
                if (precedent && precedent.citation === citation) {
                    precedent.texte += "\n" + texte;
                } else {
                    blocs.push({ citation, texte });
                }
            }
            return blocs
                .map((bloc) => ({ ...bloc, texte: bloc.texte.trim() }))
                .filter((bloc) => bloc.texte);
        },

        /**
         * Publie une réponse dans le sujet ouvert (POST /api/forums/sujets/{id}/messages) et l'ajoute à la liste
         * sans recharger le sujet.
         * @async
         * @returns {Promise<void>}
         */
        async repondre() {
            this.erreur = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi(`/forums/sujets/${this.sujetOuvert}/messages`, {
                    method: "POST",
                    body: JSON.stringify({ contenu: this.reponse }),
                });
                if (!reponse.ok) {
                    this.erreur = await lireErreur(reponse);
                    return;
                }
                this.detail.messages.push(await reponse.json());
                this.detail.sujet.nb_reponses += 1;
                this.reponse = "";
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        /**
         * Ouvre le formulaire de signalement d'un message.
         * @param {number} messageID - Identifiant du message signalé.
         */
        ouvrirSignalement(messageID) {
            this.messageSignale = messageID;
            this.motif = "";
            this.erreur = "";
            this.message = "";
            this.signalementOuvert = true;
        },

        /**
         * Envoie le signalement avec son motif (POST /api/forums/messages/{id}/signalement), pour la modération.
         * @async
         * @returns {Promise<void>}
         */
        async signaler() {
            this.erreur = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi(`/forums/messages/${this.messageSignale}/signalement`, {
                    method: "POST",
                    body: JSON.stringify({ motif: this.motif }),
                });
                if (!reponse.ok) {
                    this.erreur = await lireErreur(reponse);
                    return;
                }
                this.signalementOuvert = false;
                this.message = t("forums.signalement_envoye");
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        /**
         * Nom traduit d'une catégorie du forum.
         * @param {string} code - Code de la catégorie.
         * @returns {string}
         */
        nomCategorie(code) {
            return code ? t(`forums.categories.${code}.nom`) : "";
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
         * @param {string} nom - Nom complet.
         * @returns {string}
         */
        initiales(nom) {
            return nom.split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        /**
         * Formate un nombre selon la langue affichée.
         * @param {number|string} valeur
         * @returns {string}
         */
        nombre(valeur) {
            return Number(valeur).toLocaleString(langueCourante());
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
         * Date et heure d'un message.
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        dateHeure(valeur) {
            return new Date(valeur).toLocaleString(langueCourante(), {
                day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        /**
         * Mois et année (ex. « membre depuis novembre 2026 » sur la carte de l'auteur).
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },
    },
});
