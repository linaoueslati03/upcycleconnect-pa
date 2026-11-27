// Annonces, présentées comme un site de petites annonces.
// Les filtres sont appliqués par l'API (GET /api/annonces) ; « Voir plus » ajoute la page suivante (24 annonces).
// /espace/annonces?annonce=12 ouvre directement la fiche d'une annonce (adresse partageable).
// Les photos des annonces publiées sont publiques : <img src> pointe directement sur l'API.

const GRAND_ECRAN_ANNONCES = window.matchMedia("(min-width: 1200px)");
const MATERIAUX_ANNONCES = ["bois", "metal", "textile", "verre", "plastique"];
const PROJETS_POTENTIELS = ["meuble", "luminaire", "decoration", "rangement", "jardin", "mode", "jouets", "bricolage"];
const filtresVides = () => ({ q: "", type: "", materiau: "", projet: "", lieu: "", prix_max: "", tri: "recentes" });

demarrerApp({
    data() {
        return {
            onglet: "toutes",
            annonces: [],
            objets: [],
            total: 0,
            page: 1,
            lieux: [],
            materiaux: MATERIAUX_ANNONCES,
            projets: PROJETS_POTENTIELS,
            filtres: filtresVides(),

            fiche: null,
            photoActive: 0,
            chargement: true,
            chargementSuite: false,
            envoi: false,
            erreur: "",
            erreurAction: "",
        };
    },

    computed: {
        annoncesAffichees() {
            return this.onglet === "objets" ? this.objets : this.annonces;
        },

        filtresActifs() {
            const f = this.filtres;
            return Boolean(f.q.trim() || f.type || f.materiau || f.projet || f.lieu || f.prix_max);
        },
    },

    created() {
        this.filtrerPlusTard = differer(() => this.filtrer());
    },

    async mounted() {
        await Promise.all([this.charger(), this.chargerObjets()]);
        this.chargement = false;

        // Fiche demandée dans l'adresse (lien d'une notification) ; un objet réservé, reçu ou acheté
        // s'ouvre dans l'onglet « Mes objets »
        const demandee = Number(new URLSearchParams(window.location.search).get("annonce"));
        if (demandee) {
            await this.ouvrir(demandee);
            if (this.fiche && this.fiche.etat_objet) {
                this.onglet = "objets";
            }
        } else if (GRAND_ECRAN_ANNONCES.matches && this.annonces.length) {
            this.ouvrir(this.annonces[0].id, false);
        }

        document.addEventListener("keydown", (evenement) => {
            if (evenement.key === "Escape" && this.fiche && !GRAND_ECRAN_ANNONCES.matches) {
                this.fermer();
            }
        });
    },

    methods: {
        formaterDate,
        formaterPrix,

        parametres(page) {
            const parametres = new URLSearchParams({ page, tri: this.filtres.tri });
            for (const cle of ["type", "materiau", "projet", "lieu", "prix_max"]) {
                if (this.filtres[cle]) {
                    parametres.set(cle, this.filtres[cle]);
                }
            }
            if (this.filtres.q.trim()) {
                parametres.set("q", this.filtres.q.trim());
            }
            return parametres;
        },

        // Première page (ou page suivante si « suite »), dans l'ordre des requêtes : une réponse en retard est ignorée
        async charger(suite = false) {
            const numero = (this.numeroRequete = (this.numeroRequete || 0) + 1);
            const page = suite ? this.page + 1 : 1;
            try {
                const reponse = await appelerApi(`/annonces?${this.parametres(page)}`);
                if (numero !== this.numeroRequete) {
                    return;
                }
                if (!reponse.ok) {
                    throw new Error();
                }
                const liste = await reponse.json();
                this.annonces = suite ? [...this.annonces, ...liste.annonces] : liste.annonces;
                this.total = liste.total;
                this.page = page;
                this.lieux = liste.lieux;
                this.erreur = "";
            } catch (erreur) {
                this.erreur = t("annonces.erreur_chargement");
            }
        },

        // Mes objets : dons réservés ou reçus, objets achetés
        async chargerObjets() {
            const reponse = await appelerApi("/annonces?mes_objets=true");
            if (reponse.ok) {
                this.objets = await reponse.json();
            }
        },

        filtrer(cle, valeur) {
            if (cle) {
                this.filtres[cle] = valeur;
            }
            this.charger();
        },

        effacerFiltres() {
            this.filtres = filtresVides();
            this.charger();
        },

        async voirPlus() {
            this.chargementSuite = true;
            await this.charger(true);
            this.chargementSuite = false;
        },

        changerOnglet(onglet) {
            this.onglet = onglet;
            const premiere = this.annoncesAffichees[0];
            if (GRAND_ECRAN_ANNONCES.matches && premiere) {
                this.ouvrir(premiere.id, false);
            } else {
                this.fermer();
            }
        },

        // Ouvre la fiche (détail complet : photos, vendeur, réservation)
        async ouvrir(id, mettreAJourAdresse = true) {
            this.erreurAction = "";
            try {
                const reponse = await appelerApi(`/annonces/${id}`);
                if (!reponse.ok) {
                    throw new Error(await messageErreur(reponse));
                }
                this.fiche = await reponse.json();
                this.photoActive = 0;
                if (mettreAJourAdresse) {
                    history.replaceState(null, "", `?annonce=${id}`);
                }
                this.$nextTick(() => {
                    const fiche = document.querySelector(".fiche-annonce");
                    if (fiche && GRAND_ECRAN_ANNONCES.matches) {
                        fiche.scrollTop = 0;
                    } else if (fiche) {
                        fiche.querySelector(".fermer-fiche").focus();
                    }
                });
            } catch (erreur) {
                this.erreur = erreur.message || t("annonces.erreur_chargement");
            }
        },

        fermer() {
            this.fiche = null;
            history.replaceState(null, "", window.location.pathname);
        },

        // Vente : l'objet est réservé le temps du paiement, puis cédé à l'acheteur une fois payé
        async acheter() {
            this.erreurAction = "";
            this.envoi = true;
            const erreur = await demarrerAchat("vente", this.fiche.id);
            if (erreur) {
                this.erreurAction = erreur;
                this.envoi = false;
                this.charger();
            }
        },

        async reserver() {
            await this.action(`/annonces/${this.fiche.id}/reserver`, "POST");
        },

        async annulerReservation() {
            await this.action(`/annonces/${this.fiche.id}/reservation`, "DELETE");
        },

        async action(chemin, methode) {
            this.erreurAction = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi(chemin, { method: methode });
                if (!reponse.ok) {
                    this.erreurAction = await messageErreur(reponse);
                    return;
                }
                const id = this.fiche.id;
                await Promise.all([this.charger(), this.chargerObjets()]);
                await this.ouvrir(id, false);
            } catch (erreur) {
                this.erreurAction = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        async voirFacture() {
            this.erreurAction = "";
            try {
                await recupererPdf(`/documents/${this.fiche.facture_id}/pdf`);
            } catch (erreur) {
                this.erreurAction = erreur.message;
            }
        },

        photo(id) {
            return `${API_BASE_URL}/annonces/photos/${id}`;
        },

        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },

        // « aujourd'hui », « il y a 3 jours », « il y a 2 semaines »… puis la date
        ilYA(valeur) {
            const jours = Math.floor((Date.now() - new Date(valeur)) / 86400000);
            const format = new Intl.RelativeTimeFormat(langueCourante(), { numeric: "auto" });
            if (jours < 7) {
                return format.format(-jours, "day");
            }
            if (jours < 60) {
                return format.format(-Math.floor(jours / 7), "week");
            }
            return formaterDate(valeur);
        },
    },
});
