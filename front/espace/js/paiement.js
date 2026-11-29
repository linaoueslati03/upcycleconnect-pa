/**
 * @file Application Vue de la page « Paiement » (espace/paiement.php, hors menu), pour les particuliers
 * et les professionnels. Elle sert de page de retour de Stripe Checkout (success_url et cancel_url :
 * /espace/paiement?commande=<id>&stripe=success|cancel) et affiche l'état réel de la commande.
 * Le paiement est confirmé côté serveur par le webhook Stripe : la page interroge donc la commande
 * régulièrement tant qu'elle est « en_attente ». Au retour d'une annulation, la commande est annulée
 * pour libérer tout de suite l'objet ou la place réservés.
 * Routes API appelées : GET /api/commandes/{id}, POST /api/commandes/{id}/payer, POST /api/commandes/{id}/annuler,
 * GET /api/documents/{id}/pdf (facture).
 */

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : `maintenant` est mis à jour chaque seconde pour faire défiler le compte à rebours.
     * @returns {{commande: ?Object, erreur: string, enCours: boolean, maintenant: number}}
     */
    data() {
        return {
            commande: null,
            erreur: "",
            enCours: false,
            maintenant: Date.now(),
            /** @type {boolean} Retour depuis Stripe après un paiement (?stripe=success) : la confirmation est attendue. */
            retourStripe: new URLSearchParams(window.location.search).get("stripe") === "success",
        };
    },

    computed: {
        /**
         * Page de l'espace où revenir après le paiement, selon le type de commande.
         * @returns {string}
         */
        pageRetour() {
            return { formation: "catalogue", vente: "annonces", abonnement: "statistiques", publicite: "contrats" }[this.commande.type];
        },

        /**
         * Temps restant avant l'expiration de la réservation (« 12 min 05 s »), jamais négatif.
         * @returns {string}
         */
        tempsRestant() {
            const secondes = Math.max(0, Math.floor((new Date(this.commande.date_expiration) - this.maintenant) / 1000));
            return `${Math.floor(secondes / 60)} min ${String(secondes % 60).padStart(2, "0")} s`;
        },
    },

    /**
     * Charge la commande ; si l'utilisateur revient d'une annulation sur Stripe Checkout et que la commande
     * est encore en attente, elle est annulée. Lance ensuite un minuteur d'une seconde qui met à jour
     * le compte à rebours et, tant que la commande est en attente, la recharge toutes les 3 secondes
     * (pour voir la confirmation du webhook) ou dès qu'elle arrive à expiration.
     * @returns {void}
     */
    mounted() {
        Promise.resolve(this.charger()).then(() => {
            const params = new URLSearchParams(window.location.search);
    
            // Le client a annulé depuis Stripe Checkout.
            if (
                params.get("stripe") === "cancel"
                && this.commande?.statut === "en_attente"
            ) {
                this.annuler();
            }
        });
    
        this.minuteur = setInterval(() => {
            this.maintenant = Date.now();
    
            const enAttente =
                this.commande?.statut === "en_attente";
    
            if (
                enAttente &&
                (
                    new Date(this.commande.date_expiration)
                        <= this.maintenant
                    ||
                    // Interrogation toutes les 3 s seulement au retour de Stripe, en attendant le webhook
                    (this.retourStripe && Math.floor(this.maintenant / 1000) % 3 === 0)
                )
            ) {
                this.charger();
            }
        }, 1000);
    },
    /**
     * Arrête le minuteur quand l'application est démontée.
     * @returns {void}
     */
    unmounted() {
        clearInterval(this.minuteur);
    },

    /**
     * Méthodes de la page ; formaterPrix vient de outils.js.
     */
    methods: {
        formaterPrix,

        /**
         * Identifiant de la commande lu dans l'adresse (?commande=).
         * @returns {number} L'identifiant, ou 0 s'il est absent ou invalide.
         */
        idCommande() {
            return Number(new URLSearchParams(window.location.search).get("commande"));
        },

        /**
         * Appelle l'API et remplace la commande affichée par celle renvoyée. Sur un conflit 409
         * (commande expirée, déjà payée…), recharge la commande pour afficher son état réel avec le message.
         * Ne renvoie rien : le résultat est rangé dans `commande` et l'erreur dans `erreur`.
         * @async
         * @param {string} chemin - Route API.
         * @param {Object} [options] - Options de fetch (méthode…).
         * @returns {Promise<void>}
         */
        async appel(chemin, options) {
            this.erreur = "";
            try {
                const reponse = await appelerApi(chemin, options);
                if (!reponse.ok) {
                    const message = await messageErreur(reponse);
                    if (reponse.status === 409) {
                        // La commande a changé entre-temps (expirée, déjà payée…) : on affiche son état réel
                        await this.charger();
                    }
                    this.erreur = message;
                    return;
                }
                this.commande = await reponse.json();
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            }
        },

        /**
         * Recharge la commande indiquée dans l'adresse, ou affiche « commande introuvable » sans identifiant.
         * @returns {Promise<void>|undefined}
         */
        charger() {
            if (!this.idCommande()) {
                this.erreur = t("paiement.introuvable");
                return;
            }
            return this.appel(`/commandes/${this.idCommande()}`);
        },

        /**
         * Bouton « Payer » d'une commande en attente : POST /api/commandes/{id}/payer ouvre une nouvelle
         * session Stripe Checkout (l'ancienne est fermée par l'API), puis la page part vers Stripe.
         * En cas de refus (déjà payée, expirée…), le message est affiché et la commande rechargée.
         * @async
         * @returns {Promise<void>}
         */
        async payer() {
            this.enCours = true;
            this.erreur = "";
            try {
                const reponse = await appelerApi(`/commandes/${this.commande.id}/payer`, { method: "POST" });
                if (!reponse.ok) {
                    this.erreur = await messageErreur(reponse);
                    await this.charger();
                    this.enCours = false;
                    return;
                }
                window.location.href = (await reponse.json()).url_paiement;
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
                this.enCours = false;
            }
        },

        /**
         * Annule la commande en attente (libère la réservation) et affiche son nouvel état.
         * @async
         * @returns {Promise<void>}
         */
        async annuler() {
            this.enCours = true;
            await this.appel(`/commandes/${this.commande.id}/annuler`, { method: "POST" });
            this.enCours = false;
        },

        /**
         * Ouvre la facture PDF de la commande payée (recupererPdf, api.js, car l'API exige le jeton).
         * @async
         * @returns {Promise<void>}
         */
        async ouvrirFacture() {
            try {
                await recupererPdf(`/documents/${this.commande.facture_id}/pdf`);
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },
    },
});
