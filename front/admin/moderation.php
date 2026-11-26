<?php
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
