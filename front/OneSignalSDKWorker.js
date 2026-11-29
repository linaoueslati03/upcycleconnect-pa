/**
 * @file Service worker de OneSignal, servi à la racine du site (/OneSignalSDKWorker.js).
 * Le SDK web OneSignal v16 (chargé par inclus/onesignal.php) enregistre ce fichier, sous ce nom exact
 * et à la racine, comme service worker : c'est lui qui reçoit et affiche les notifications push,
 * même quand aucune page du site n'est ouverte. Il ne contient que l'import du script fourni par OneSignal ;
 * il ne doit être ni renommé, ni déplacé, ni complété.
 */
importScripts("https://cdn.onesignal.com/sdks/web/v16/OneSignalSDK.sw.js");