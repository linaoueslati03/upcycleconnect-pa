demarrerApp({
    data() {
        return {
            annonces: [],
            urlsPhotos: {},
            statutSelectionne: "en_attente",
            erreur: "",
            filtres: [
                { nom: "admin.annonces.a_valider", valeur: "en_attente" },
                { nom: "annonce.en_ligne", valeur: "en_ligne" },
                { nom: "admin.annonces.refusees", valeur: "refusee" },
                { nom: "commun.tous", valeur: "tous" },
            ],
        };
    },

    mounted() {
        this.chargerAnnonces();
    },

    methods: {
        formaterPrix(prix) {
            return prix.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        async chargerAnnonces() {
            const reponse = await appelerApi(`/admin/annonces?statut=${this.statutSelectionne}`);
            if (!reponse.ok) {
                this.erreur = t("admin.annonces.erreur_chargement");
                return;
            }
            this.erreur = "";
            this.annonces = await reponse.json();
            this.chargerPhotos(this.annonces.flatMap((a) => a.photos));
        },

        // Photos d'annonces pas encore validées : téléchargées avec le jeton (une balise <img> ne peut pas l'envoyer)
        chargerPhotos(ids) {
            for (const id of ids) {
                if (this.urlsPhotos[id] !== undefined) {
                    continue;
                }
                this.urlsPhotos[id] = "";
                appelerApi(`/annonces/photos/${id}`)
                    .then((reponse) => (reponse.ok ? reponse.blob() : null))
                    .then((blob) => {
                        if (blob) {
                            this.urlsPhotos[id] = URL.createObjectURL(blob);
                        }
                    })
                    .catch(() => {});
            }
        },

        async decider(id, decision) {
            const reponse = await appelerApi(`/annonces/${id}/${decision}`, { method: "POST" });
            if (!reponse.ok) {
                this.erreur = (await reponse.json()).erreur;
                return;
            }
            this.chargerAnnonces();
        },
    },
});
