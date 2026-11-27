// Galerie publique des projets d'upcycling (/projets), ouverte à tous.
// /projets                    galerie : projets partagés, le projet mis en avant en grand, filtre par matériau ;
// /projets?materiau=bois      galerie filtrée ;
// /projets?projet=12          un projet : avant / après, frise des étapes, auteur, lien vers le forum.
// Les photos des projets partagés sont publiques : <img src> pointe directement sur l'API.

const MATERIAUX_PROJETS = ["bois", "metal", "textile", "verre", "plastique"];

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
        connecte() {
            return Boolean(this.role);
        },

        nombrePages() {
            return Math.max(1, Math.ceil(this.liste.total / this.liste.par_page));
        },

        // Le premier projet mis en avant prend la grande place, sur la première page sans recherche
        vedette() {
            if (this.page !== 1 || this.recherche.trim()) {
                return null;
            }
            return this.liste.projets.find((p) => p.mis_en_avant) || null;
        },

        projetsGrille() {
            return this.liste.projets.filter((p) => p !== this.vedette);
        },

        adresseCourante() {
            if (this.projetOuvert) {
                return `/projets?projet=${this.projetOuvert}`;
            }
            return this.materiau ? `/projets?materiau=${this.materiau}` : "/projets";
        },

        lienConnexion() {
            return `${PAGE_CONNEXION}?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        lienInscription() {
            return `/inscription?retour=${encodeURIComponent(this.adresseCourante)}`;
        },

        // « Discuter sur le forum » : catégorie Projets & réalisations, titre du projet proposé pour un nouveau sujet
        lienForum() {
            return this.detail
                ? `/forum?categorie=projets&nouveau=${encodeURIComponent(this.detail.titre)}`
                : "/forum?categorie=projets";
        },
    },

    created() {
        this.rechercherPlusTard = differer(() => {
            this.page = 1;
            this.chargerGalerie();
        });
    },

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
        afficher() {
            if (this.projetOuvert) {
                this.chargerProjet();
            } else {
                traduireElementsStatiques();
                this.chargerGalerie();
            }
        },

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

        ouvrirProjet(id) {
            this.projetOuvert = id;
            history.pushState(null, "", this.adresseCourante);
            window.scrollTo(0, 0);
            this.afficher();
        },

        revenirALaGalerie(materiau = "") {
            this.projetOuvert = null;
            this.materiau = typeof materiau === "string" ? materiau : "";
            history.pushState(null, "", this.adresseCourante);
            this.afficher();
        },

        choisirMateriau(code) {
            this.materiau = code;
            this.page = 1;
            history.replaceState(null, "", this.adresseCourante);
            this.chargerGalerie();
        },

        changerPage(page) {
            this.page = page;
            this.chargerGalerie();
            window.scrollTo(0, 0);
        },

        async copierLien() {
            try {
                await navigator.clipboard.writeText(window.location.href);
                this.lienCopie = true;
            } catch (erreur) {
                window.prompt(t("galerie.copier_lien"), window.location.href);
            }
        },

        photo(id) {
            return `${API_BASE_URL}/projets/photos/${id}`;
        },

        groupeRole(role) {
            if (role === "professionnel") {
                return "artisan";
            }
            return ["salarie", "administrateur"].includes(role) ? "equipe" : "membre";
        },

        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        dateCourte(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "short", year: "numeric" });
        },

        dateLongue(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },
    },
});
