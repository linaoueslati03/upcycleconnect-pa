<?php
/**
 * Chargement de OneSignal (notifications push du navigateur).
 *
 * Inclus par inclus/entete.php, donc dans toutes les pages des espaces et du back-office.
 * L'identifiant de l'application vient de la variable d'environnement ONESIGNAL_APP_ID (chaîne vide si absente) ;
 * il est encodé en JSON avec les options JSON_HEX_* pour ne jamais pouvoir fermer la balise <script>.
 *
 * @see assets/js/onesignal.js
 */
$appId = getenv('ONESIGNAL_APP_ID') ?: '';
?>
<script>
window.ONESIGNAL_APP_ID = <?= json_encode($appId, JSON_HEX_TAG | JSON_HEX_AMP | JSON_HEX_APOS | JSON_HEX_QUOT) ?>;
</script>
<script src="https://cdn.onesignal.com/sdks/web/v16/OneSignalSDK.page.js" defer></script>
<script src="/assets/js/onesignal.js?v=<?= filemtime(__DIR__ . '/../assets/js/onesignal.js') ?>" defer></script>
