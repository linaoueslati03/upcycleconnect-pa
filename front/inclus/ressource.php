<?php
/**
 * Version des fichiers CSS et JS locaux.
 *
 * Ajoute à chaque fichier CSS/JS local sa date de modification (?v=...) :
 * dès qu'un fichier change, le navigateur télécharge la nouvelle version au lieu de garder l'ancienne en cache.
 * Inclus par inclus/entete.php et par les pages publiques (index, connexion, inscription, forum, projets).
 */
// Garde-fou : le fichier peut être inclus plusieurs fois sans redéclarer la fonction
if (!function_exists("ressource")) {
    /**
     * Renvoie le chemin d'un fichier local suivi de sa version, échappé pour un attribut HTML.
     *
     * Le chemin est relatif au dossier de la page appelée (SCRIPT_FILENAME). Si le fichier est introuvable,
     * le chemin est renvoyé sans version.
     *
     * @param string $chemin Chemin relatif du fichier, par exemple "../assets/css/style.css".
     * @return string Chemin échappé avec « ?v=<date de modification> ».
     */
    function ressource(string $chemin): string
    {
        $fichier = realpath(dirname($_SERVER["SCRIPT_FILENAME"]) . "/" . $chemin);
        return htmlspecialchars($chemin . ($fichier ? "?v=" . filemtime($fichier) : ""));
    }
}
