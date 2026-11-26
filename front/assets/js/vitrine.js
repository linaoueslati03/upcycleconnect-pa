// Partie commune aux pages publiques (accueil, forum) : qui est connecté, choix de la langue avec drapeaux.
// S'utilise comme « mixin » Vue : demarrerApp({ mixins: [vitrine], ... }).
// Langues affichées en drapeaux (bibliothèque flag-icons) ; une langue sans drapeau connu garde son code.
// Un visiteur déjà connecté voit « Mon espace » à la place de « Se connecter » / « Créer un compte ».

const PAYS_DES_LANGUES = { fr: "fr", en: "gb", es: "es", de: "de", it: "it", pt: "pt", nl: "nl" };

const vitrine = {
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
        // Changement de langue sans recharger la page : on charge les textes de la langue choisie,
        // puis on bascule dessus, avec un court fondu pour éviter le clignotement.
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

        // Code de la langue → code du pays du drapeau (l'anglais n'a pas de pays « en »)
        pays(code) {
            return PAYS_DES_LANGUES[code] || "";
        },
    },
};
