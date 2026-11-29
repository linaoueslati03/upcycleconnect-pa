/**
 * @file Outils de période partagés par les pages admin tableau-de-bord.php, finances.php
 * et reporting.php (chargé avant leur script). Aucun appel à l'API.
 */

/**
 * Formate une date au format AAAA-MM-JJ en heure locale. toISOString() n'est pas utilisé
 * car il passe en UTC et peut décaler la date d'un jour.
 *
 * @param {Date} date - Date à formater.
 * @returns {string} Date au format AAAA-MM-JJ.
 */
function dateLocale(date) {
    const mois = String(date.getMonth() + 1).padStart(2, "0");
    const jour = String(date.getDate()).padStart(2, "0");
    return `${date.getFullYear()}-${mois}-${jour}`;
}

/**
 * Calcule les bornes d'une période prédéfinie, qui se termine toujours aujourd'hui.
 *
 * @param {string} raccourci - "30_jours", "12_mois" (depuis le 1er du mois, 11 mois avant),
 *   "mois_courant" ou "annee_courante".
 * @returns {{debut: string, fin: string}} Bornes au format AAAA-MM-JJ.
 */
function periodeRaccourci(raccourci) {
    const aujourdhui = new Date();
    const debuts = {
        "30_jours": new Date(aujourdhui.getFullYear(), aujourdhui.getMonth(), aujourdhui.getDate() - 29),
        "12_mois": new Date(aujourdhui.getFullYear(), aujourdhui.getMonth() - 11, 1),
        mois_courant: new Date(aujourdhui.getFullYear(), aujourdhui.getMonth(), 1),
        annee_courante: new Date(aujourdhui.getFullYear(), 0, 1),
    };
    return { debut: dateLocale(debuts[raccourci]), fin: dateLocale(aujourdhui) };
}
