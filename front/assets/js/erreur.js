/**
 * @file Page d'erreur (erreur.php, codes 403, 404, 500…) : bouton « Retour à l'accueil » vers l'espace du rôle
 * connecté, bouton « Page précédente » quand il y a un historique, et traduction des textes si la langue choisie
 * n'est pas le français.
 * Sans Vue ni API : la page doit s'afficher même quand le reste du site ne fonctionne pas.
 * Seul config.js est chargé avant ce script ; les textes viennent de la section « erreur » des fichiers de traduction.
 */

/**
 * Fonction exécutée immédiatement, pour ne pas créer de variables globales.
 */
(function () {
    const carte = document.querySelector(".carte-erreur");
    const code = carte.dataset.code;
    const role = lireStockage("role");
    const langue = lireStockage("langue") || LANGUE_PAR_DEFAUT;

    /**
     * Lit une valeur de localStorage sans jamais lever d'erreur (stockage bloqué, navigation privée).
     * @param {string} cle - Clé à lire.
     * @returns {?string} La valeur, ou null.
     */
    function lireStockage(cle) {
        try {
            return localStorage.getItem(cle);
        } catch (erreur) {
            return null;
        }
    }

    const accueil = document.getElementById("retour-accueil");
    if (lireStockage("token") && ESPACES[role]) {
        accueil.href = ESPACES[role];
    }

    const precedente = document.getElementById("page-precedente");
    if (window.history.length > 1) {
        precedente.hidden = false;
        precedente.addEventListener("click", () => window.history.back());
    }

    /**
     * Textes de la page d'erreur dans la langue choisie : d'abord le cache laissé par api.js,
     * sinon le fichier de traduction.
     * @async
     * @returns {Promise<?Object>} La section « erreur » des traductions, ou null si elle est introuvable.
     */
    async function traductions() {
        try {
            const enCache = JSON.parse(lireStockage(`traductions_${langue}`));
            if (enCache && enCache.erreur) {
                return enCache.erreur;
            }
        } catch (erreur) {
        }
        try {
            const reponse = await fetch(`${LOCALES_URL}/${langue}.json`);
            return reponse.ok ? (await reponse.json()).erreur : null;
        } catch (erreur) {
            return null;
        }
    }

    if (langue === LANGUE_PAR_DEFAUT) {
        return;
    }
    /**
     * Remplace les textes [data-t] par leur traduction : textes communs, puis textes propres au code d'erreur
     * (ou « autre »). « {code} » est remplacé par le code affiché.
     */
    traductions().then((textes) => {
        if (!textes) {
            return;
        }
        document.documentElement.lang = langue;
        const propres = textes.codes[code] || textes.codes.autre;
        const valeurs = { ...textes, ...propres };
        document.querySelectorAll("[data-t]").forEach((element) => {
            const texte = valeurs[element.dataset.t];
            if (texte) {
                element.textContent = texte.replace("{code}", carte.querySelector(".code-erreur").textContent);
            }
        });
    });
})();
