// Forum public (/forum), sur le modèle d'un forum classique. Trois vues sur la même page :
//   /forum                       index : les catégories, leurs sujets et messages, le dernier message ;
//   /forum?categorie=bois        tableau des sujets de la catégorie (épinglés en haut) ; une recherche donne le même tableau ;
//   /forum?sujet=12              les messages du sujet, avec la carte de leur auteur.
// Ces adresses sont partageables et le bouton « retour » du navigateur est pris en compte.
// Lisible par tous ; écrire, répondre, citer et signaler sont réservés aux inscrits connectés.
// Les règles de visibilité sont appliquées par l'API (api/internal/api/forums.go).

// Mêmes codes que la migration 030 (les noms sont dans les fichiers de langue : forums.categories.<code>)
const CATEGORIES_FORUM = ["entraide", "bois", "textile", "metal_verre_plastique", "recup", "projets", "communaute"];

async function lireErreur(reponse) {
    try {
        return (await reponse.json()).erreur || t("commun.erreur");
    } catch (erreur) {
        return t("commun.erreur");
    }
}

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
        vue() {
            if (this.sujetOuvert) {
                return "sujet";
            }
            return this.categorie || this.recherche.trim() ? "liste" : "index";
        },

        // Catégorie affichée dans le fil d'Ariane (celle de la liste, ou celle du sujet ouvert)
        categorieCourante() {
            if (this.vue === "sujet") {
                return this.detail ? this.detail.sujet.categorie : "";
            }
            return this.categorie;
        },

        connecte() {
            return Boolean(this.role);
        },

        moderateur() {
            return ["salarie", "administrateur"].includes(this.role);
        },

        nombrePages() {
            return Math.max(1, Math.ceil(this.liste.total / this.liste.par_page));
        },

        // Après la connexion ou l'inscription, on revient sur la page en cours du forum
        adresseCourante() {
            if (this.sujetOuvert) {
                return `/forum?sujet=${this.sujetOuvert}`;
            }
            return this.categorie ? `/forum?categorie=${this.categorie}` : "/forum";
        },

        lienConnexion() {
            return `${PAGE_CONNEXION}?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        lienInscription() {
            return `/inscription?retour=${encodeURIComponent(this.adresseCourante)}`;
        },
    },

    created() {
        this.rechercherPlusTard = differer(() => {
            this.page = 1;
            this.afficher();
        });
    },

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
        // Change de vue : { sujet: 12 }, { categorie: "bois" } ou {} pour l'index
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

        chargerIndex() {
            return this.charger("/forums/categories", "index");
        },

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

        trier(option) {
            this.tri = option;
            this.page = 1;
            this.chargerListe();
        },

        changerPage(page) {
            this.page = page;
            this.chargerListe();
            window.scrollTo(0, 0);
        },

        ouvrirNouveauSujet() {
            this.nouveauSujet = { categorie: this.categorie, titre: "", contenu: "", visibilite: "public" };
            this.erreur = "";
            this.nouveauSujetOuvert = true;
        },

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

        // Citer : ajoute le message (sans ses propres citations) à la réponse, chaque ligne précédée de « > »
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

        // Découpe un message en paragraphes et en citations (lignes qui commencent par « > »).
        // Le texte est affiché tel quel (jamais interprété comme du HTML).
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

        ouvrirSignalement(messageID) {
            this.messageSignale = messageID;
            this.motif = "";
            this.erreur = "";
            this.message = "";
            this.signalementOuvert = true;
        },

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

        nomCategorie(code) {
            return code ? t(`forums.categories.${code}.nom`) : "";
        },

        // Rôle affiché sur la carte de l'auteur : Membre, Artisan ou Équipe (salariés et administrateurs)
        groupeRole(role) {
            if (role === "professionnel") {
                return "artisan";
            }
            return ["salarie", "administrateur"].includes(role) ? "equipe" : "membre";
        },

        initiales(nom) {
            return nom.split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        nombre(valeur) {
            return Number(valeur).toLocaleString(langueCourante());
        },

        dateCourte(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "short", year: "numeric" });
        },

        dateHeure(valeur) {
            return new Date(valeur).toLocaleString(langueCourante(), {
                day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },
    },
});
