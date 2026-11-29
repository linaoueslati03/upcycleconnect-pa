<?php
/**
 * Modération des forums par les salariés (« Suivi et modération des forums », partie salariés du sujet).
 *
 * Même contenu et même script que la page du back-office (admin/moderation.php) : gabarit
 * inclus/moderation-forums.php.
 *
 * Rôles autorisés : salarié.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 *
 * @see ../assets/js/moderation-forums.js
 */
require "inclus/espace.php";
$titrePage = "nav.moderation";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main>

            <?php include "../inclus/moderation-forums.php"; ?>

        </main>
    </div>

    <script src="<?= ressource("../assets/js/moderation-forums.js") ?>"></script>
</body>

</html>
