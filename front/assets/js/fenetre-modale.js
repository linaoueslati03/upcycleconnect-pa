/**
 * @file Composant Vue <fenetre-modale>, commun à tous les formulaires (enregistré par demarrerApp dans api.js).
 * Utilisation : <fenetre-modale :ouverte="formulaireOuvert" :titre="..." @fermer="formulaireOuvert = false"> <form>…</form> </fenetre-modale>
 * Elle se ferme avec la croix, la touche Échap ou un clic sur le fond, bloque le défilement de la page
 * derrière elle, place le curseur dans le premier champ et le rend à l'élément d'origine à la fermeture.
 * Chargé par inclus/entete.php (espaces connectés) et par forum.php.
 */

/**
 * Nombre de fenêtres modales ouvertes en même temps : le défilement de la page (classe « modale-ouverte »
 * sur body) n'est rendu qu'à la fermeture de la dernière.
 * @type {number}
 */
let fenetresOuvertes = 0;

/**
 * Définition du composant. Le contenu est téléporté dans body pour s'afficher au-dessus de toute la page.
 * @type {Object}
 */
const FenetreModale = {
    /**
     * @property {boolean} ouverte - Affiche ou cache la fenêtre.
     * @property {string} titre - Titre affiché et nom de la boîte de dialogue pour les lecteurs d'écran.
     * @property {boolean} large - Fenêtre plus large (formulaires longs).
     */
    props: {
        ouverte: { type: Boolean, default: false },
        titre: { type: String, default: "" },
        large: { type: Boolean, default: false },
    },

    /** Événement « fermer » : le parent remet sa variable d'ouverture à faux. */
    emits: ["fermer"],

    /**
     * @returns {{elementPrecedent: ?HTMLElement}} Élément qui avait le focus avant l'ouverture, pour le lui rendre.
     */
    data() {
        return { elementPrecedent: null };
    },

    template: `
        <Teleport to="body">
            <Transition name="modale" @after-enter="placerCurseur">
                <div v-if="ouverte" class="modale-fond" @mousedown.self="fermer">
                    <div class="modale-boite" :class="{ 'modale-large': large }" role="dialog" aria-modal="true"
                        :aria-label="titre" ref="boite" @keydown="gererClavier">
                        <header class="modale-entete">
                            <h2>{{ titre }}</h2>
                            <button type="button" class="modale-fermer" :aria-label="$t('commun.fermer')" :title="$t('commun.fermer')" @click="fermer">
                                <span aria-hidden="true"></span>
                            </button>
                        </header>
                        <div class="modale-corps">
                            <slot></slot>
                        </div>
                    </div>
                </div>
            </Transition>
        </Teleport>
    `,

    /**
     * Suit l'ouverture et la fermeture : mémorise l'élément actif à l'ouverture, lui rend le focus à la
     * fermeture, et tient à jour le compteur de fenêtres ouvertes. « immediate » traite aussi une fenêtre
     * déjà ouverte à la création du composant.
     */
    watch: {
        ouverte: {
            immediate: true,
            handler(ouverte, avant) {
                if (ouverte && !avant) {
                    this.elementPrecedent = document.activeElement;
                    fenetresOuvertes++;
                } else if (!ouverte && avant) {
                    fenetresOuvertes = Math.max(0, fenetresOuvertes - 1);
                    if (this.elementPrecedent && document.contains(this.elementPrecedent)) {
                        this.elementPrecedent.focus({ preventScroll: true });
                    }
                }
                document.body.classList.toggle("modale-ouverte", fenetresOuvertes > 0);
            },
        },
    },

    /**
     * Si le composant disparaît alors qu'il était ouvert (changement de page dans l'application),
     * décompte la fenêtre pour ne pas laisser le défilement de la page bloqué.
     */
    unmounted() {
        if (this.ouverte) {
            fenetresOuvertes = Math.max(0, fenetresOuvertes - 1);
            document.body.classList.toggle("modale-ouverte", fenetresOuvertes > 0);
        }
    },

    methods: {
        /** Demande au parent de fermer la fenêtre (événement « fermer »). */
        fermer() {
            this.$emit("fermer");
        },

        /**
         * Après l'animation d'ouverture, place le focus dans le premier champ modifiable,
         * ou à défaut sur la boîte elle-même.
         */
        placerCurseur() {
            const champ = this.$refs.boite?.querySelector(
                "input:not([type=hidden]):not([disabled]), select:not([disabled]), textarea:not([disabled])");
            (champ || this.$refs.boite)?.focus({ preventScroll: true });
        },

        /**
         * Clavier dans la fenêtre : Échap ferme ; Tab et Maj+Tab font boucler le focus entre le premier
         * et le dernier élément visible, pour qu'il ne sorte pas de la fenêtre (accessibilité).
         * @param {KeyboardEvent} evenement - Touche pressée.
         */
        gererClavier(evenement) {
            if (evenement.key === "Escape") {
                evenement.stopPropagation();
                this.fermer();
                return;
            }
            if (evenement.key !== "Tab") {
                return;
            }
            // Garde le focus clavier dans la fenêtre
            const focusables = [...this.$refs.boite.querySelectorAll(
                "a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled])")]
                .filter((e) => e.offsetParent !== null);
            if (focusables.length === 0) {
                return;
            }
            const premier = focusables[0];
            const dernier = focusables[focusables.length - 1];
            if (evenement.shiftKey && document.activeElement === premier) {
                dernier.focus();
                evenement.preventDefault();
            } else if (!evenement.shiftKey && document.activeElement === dernier) {
                premier.focus();
                evenement.preventDefault();
            }
        },
    },
};
