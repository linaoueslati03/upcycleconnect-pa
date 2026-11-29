<?php
/**
 * Routeur du serveur de développement PHP, qui ne lit pas le .htaccess.
 *
 * Utilisation :
 *   php -S localhost:8000 -t front front/routeur.php
 *
 * Mêmes règles que front/.htaccess (Apache) : adresses sans .php, anciennes adresses en .php redirigées,
 * dossiers inclus/ cachés, pages d'erreur personnalisées.
 * Pour le serveur intégré de PHP, renvoyer false signifie « servir le fichier demandé tel quel » ;
 * renvoyer true signifie que le routeur a lui-même produit la réponse.
 */

$racine = __DIR__;
$chemin = rawurldecode(parse_url($_SERVER["REQUEST_URI"], PHP_URL_PATH) ?? "/");
$requete = $_SERVER["QUERY_STRING"] ?? "";

/**
 * Affiche la page d'erreur commune avec le code HTTP donné.
 *
 * La variable $codeErreur est lue par erreur.php, incluse dans la portée de cette fonction.
 *
 * @param int $codeErreur Code HTTP à afficher (400, 403, 404…).
 * @return bool Toujours true : la réponse est produite par le routeur.
 */
function pageErreur(int $codeErreur): bool
{
    require __DIR__ . "/erreur.php";
    return true;
}

/**
 * Envoie une redirection HTTP en conservant les paramètres de l'adresse d'origine.
 *
 * @param string $adresse Adresse de destination, sans paramètres.
 * @param int $code Code de redirection (301 définitive, 302 temporaire).
 * @param string $requete Paramètres d'origine (partie après « ? »), chaîne vide s'il n'y en a pas.
 * @return bool Toujours true : la réponse est produite par le routeur.
 */
function rediriger(string $adresse, int $code, string $requete): bool
{
    header("Location: " . $adresse . ($requete !== "" ? "?" . $requete : ""), true, $code);
    return true;
}

/**
 * Fait exécuter une page comme si elle avait été appelée directement (chemins relatifs, nom de la page).
 *
 * Les variables $_SERVER sont corrigées car espace/inclus/espace.php lit SCRIPT_NAME pour trouver les rôles
 * autorisés et ressource() part de SCRIPT_FILENAME pour calculer les chemins.
 *
 * @param string $fichier Chemin absolu de la page .php à exécuter.
 * @param string $racine Chemin absolu du dossier front/ (retiré de $fichier pour obtenir l'adresse).
 * @return bool Toujours true : la réponse est produite par la page.
 */
function executer(string $fichier, string $racine): bool
{
    $adresse = substr($fichier, strlen($racine));
    $_SERVER["SCRIPT_FILENAME"] = $fichier;
    $_SERVER["SCRIPT_NAME"] = $adresse;
    $_SERVER["PHP_SELF"] = $adresse;
    chdir(dirname($fichier));
    require $fichier;
    return true;
}

// Remontée de dossier ou caractère nul dans l'adresse : refusé avant toute lecture de fichier
if (str_contains($chemin, "..") || str_contains($chemin, "\0")) {
    return pageErreur(400);
}

// 1. Morceaux de page et routeur : jamais accessibles par une adresse
if (preg_match('#(^|/)inclus(/|$)#', $chemin) || $chemin === "/routeur.php") {
    return pageErreur(404);
}

// 2. /espace/ et /admin/ seuls : vers la page d'accueil
if (preg_match('#^/(espace|admin)/?$#', $chemin)) {
    return rediriger("/", 302, "");
}

// 3. Anciennes adresses en .php → adresse sans .php
if (preg_match('#^(.*/)index\.php$#', $chemin, $m)) {
    return rediriger($m[1], 301, $requete);
}
if ($chemin !== "/erreur.php" && preg_match('#^(.+)\.php$#', $chemin, $m)) {
    return rediriger($m[1], 301, $requete);
}

$fichier = $racine . $chemin;

// Fichiers statiques (CSS, JS, images, traductions) : servis tels quels par PHP
if (is_file($fichier) && !str_ends_with($fichier, ".php")) {
    return false;
}

if (is_dir($fichier)) {
    if (is_file(rtrim($fichier, "/") . "/index.php")) {
        return executer(rtrim($fichier, "/") . "/index.php", $racine);
    }
    return pageErreur(403);
}

// 4. Barre oblique finale en trop (/espace/annonces/) → /espace/annonces (sinon les chemins relatifs cassent)
if (strlen($chemin) > 1 && str_ends_with($chemin, "/")) {
    return rediriger(rtrim($chemin, "/"), 301, $requete);
}

// 5. Adresse sans .php → page .php correspondante
$page = $racine . $chemin . ".php";
if (is_file($page)) {
    return executer($page, $racine);
}
if ($chemin === "/erreur.php") {
    return executer($fichier, $racine);
}

return pageErreur(404);
