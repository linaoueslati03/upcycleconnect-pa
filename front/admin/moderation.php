<?php
/**
 * Back-office : modération des forums (sujets à valider, messages signalés).
 *
 * Le contenu est partagé avec l'espace salarié : gabarit inclus/moderation-forums.php et script
 * assets/js/moderation-forums.js.
 * Accès : administrateur uniquement (admin/inclus/espace.php) ; l'API refuse aussi ces routes aux autres rôles.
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
