# UpcycleConnect

Plateforme web d'upcycling : mise en relation de particuliers, professionnels/artisans et salariés
autour du réemploi d'objets et de matériaux.

## Stack

| Couche | Technologie |
|---|---|
| API (toute la logique métier) | Go (`net/http`, `database/sql`) |
| Base de données | PostgreSQL |
| Front | PHP + JavaScript (Vue 3 chargé par CDN, sans build) |
| Conteneurs | Docker Compose |

## Arborescence

```
.
├── api/                 # API Go (module github.com/linaoueslati03/upcycleconnect-pa/api)
│   ├── cmd/api/         # point d'entrée : main.go
│   └── internal/
│       ├── api/         # handlers HTTP, un fichier par domaine + routes.go
│       ├── database/    # connexion PostgreSQL
│       ├── middleware/  # CORS (front autorisé) et erreurs en JSON
│       └── ml/          # modèle de prédiction (arbre de décision exporté par sciences/)
├── db/
│   ├── migrations/      # schéma SQL, un fichier numéroté par évolution
│   ├── seeds/           # données de démonstration
│   ├── migrer.sh        # applique les migrations pas encore passées
│   └── initialiser.sh   # migrations + données, à la création de la base
├── front/
│   ├── espace/          # application des particuliers, professionnels et salariés
│   │   └── inclus/espace.php   # liste des pages et rôles autorisés pour chacune
│   ├── admin/           # back-office administrateur
│   ├── inclus/          # en-tête et menu communs
│   └── assets/          # css, js, traductions (locales/), images
├── sciences/            # bloc Sciences : génération des données, dataset, entraînement (hors ligne, voir sciences/README.md)
├── outils/              # scripts annexes (documents PDF de démonstration)
├── docker-compose.yml
└── .env.example
```

## Lancer le projet

Prérequis : Docker Desktop.

```bash
cp .env.example .env      # puis compléter les clés (OneSignal, Stripe)
docker compose up -d --build
```

| Service | URL |
|---|---|
| Front (conteneur `web`, Apache + PHP) | http://localhost:8082 |
| API | http://localhost:8081/api/sante |
| Adminer (base de données) | http://localhost:8080 |
| PostgreSQL | localhost:5433 |

Après une modification du code Go : `docker compose up -d --build api`. Le front est monté en lecture
seule dans le conteneur `web` : une modification PHP/JS/CSS est visible tout de suite.
Sans Docker pour le front, `php -S localhost:8000 -t front front/routeur.php` reste possible.

## Base de données

À la première création du volume, `db/initialiser.sh` applique toutes les migrations puis charge
les données de démonstration (mot de passe des comptes : `Test1234!`) :

| Compte | Rôle |
|---|---|
| admin@upcycleconnect.fr | Administrateur |
| salarie@upcycleconnect.fr | Salarié (responsable) |
| particulier@upcycleconnect.fr | Particulier |
| pro@upcycleconnect.fr | Professionnel |

Pour faire évoluer le schéma, on ne modifie jamais une migration déjà appliquée : on ajoute un
nouveau fichier `db/migrations/013_....sql`, puis on l'applique sur la base existante :

```bash
docker compose exec postgres sh /db/migrer.sh
```

La table `schema_migrations` liste les migrations déjà appliquées. Pour repartir d'une base vide :
`docker compose down -v && docker compose up -d` (efface toutes les données locales).

### Base vide (déploiement)

Pour un vrai déploiement, sans aucune donnée de test, `db/creer_base_vide.sh` crée une base à côté de la base de travail :

```bash
sh db/creer_base_vide.sh                        # base « upcycleconnect_vide »
sh db/creer_base_vide.sh ma_base --remplacer    # recrée une base existante
```

Elle contient toutes les migrations et les référentiels (rôles, langues, matériaux avec leurs facteurs CO2, paramètres financiers), un conteneur par site de collecte et **un seul compte administrateur**. Le script demande son e-mail, son nom et son mot de passe au clavier (même règle que l'application, jamais écrit dans un fichier). Pour que l'API l'utilise : `DB_NAME=upcycleconnect_vide` dans `.env`, puis `docker compose up -d api`. Retirer la ligne pour revenir à la base de travail.

## Page d'accueil et inscription

`/` (`front/index.php`) est la page d'accueil publique : bandeau plein écran avec le logo et le slogan, le concept en 3 étapes, des chiffres, les 6 dernières annonces en ligne, les 3 prochains rendez-vous publiés, les 3 dernières discussions publiques du forum, « Pour qui ? » et un appel à l'inscription. Les données viennent d'une seule route publique, `GET /api/accueil` (`api/internal/api/accueil.go`), qui ne renvoie aucune donnée personnelle. Un visiteur connecté voit « Mon espace » à la place des boutons de connexion.

L'inscription (`/inscription`) crée un compte particulier ou professionnel puis connecte directement la personne. Le profil peut être choisi depuis l'accueil (`/inscription?role=professionnel`), le mot de passe est saisi deux fois et le compte garde la langue choisie. L'e-mail est enregistré en minuscules et sans espaces, et la connexion ne tient pas compte des majuscules. La page de connexion propose « Pas encore de compte ? Créer un compte ».

## Forum public

`/forum` (`front/forum.php`, `assets/js/forum.js`) est la même page pour tout le monde, organisée comme un forum classique : un index des 7 catégories (sujets, messages, dernier message, statistiques), le tableau des sujets d'une catégorie (`/forum?categorie=bois` : réponses, vues, dernier message, sujets épinglés en haut) et les messages d'un sujet avec la carte de leur auteur (rôle Membre / Artisan / Équipe, membre depuis, nombre de messages), numérotés, avec « Citer » (lignes commençant par « > »). Les catégories sont créées par la migration 030 et nommées dans les fichiers de langue (`forums.categories.*`) ; les modérateurs épinglent un sujet depuis la page Modération. Un visiteur lit les sujets publics ; seuls les inscrits connectés (particuliers, professionnels, salariés) publient, répondent et signalent. À la création, l'auteur choisit si son sujet est **public** (lisible aussi par les visiteurs) ou réservé aux **membres** (inscrits connectés) ; un visiteur ne voit que le nombre de sujets réservés. Un sujet n'apparaît qu'après validation par un salarié ou un administrateur (« Modération » dans l'espace salarié et dans le back-office), sauf s'il est écrit par l'un d'eux ; en attendant, seul son auteur le voit. Les règles sont dans `api/internal/api/forums.go` (tableau en tête du fichier) et testées par `forums_test.go`. `/forum?sujet=12` ouvre directement un sujet ; après la connexion ou l'inscription (`?retour=`), on revient sur la page du forum quittée. L'accueil y mène par le lien « Forum » et le bloc « La communauté en parle ».

## Adresses et pages d'erreur

Les adresses s'écrivent sans `.php` : `/connexion`, `/espace/annonces`, `/admin/tableau-de-bord?onglet=…`. Les règles sont dans `front/.htaccess` (Apache, conteneur `web`, avec `mod_rewrite` activé dans `docker-compose.yml`) et reprises dans `front/routeur.php` pour `php -S` ; une modification de l'un doit être reportée dans l'autre.

- une ancienne adresse en `.php` redirige définitivement (301) vers la nouvelle, paramètres conservés (anciens liens de notifications, favoris) ;
- les dossiers `inclus/` (morceaux de page) et `routeur.php` renvoient 404, la liste des fichiers d'un dossier renvoie 403 ;
- une page d'erreur unique, `front/erreur.php`, avec le fond et la carte de la page de connexion (403, 404, 500, 503, et un message générique pour les autres codes). Elle n'utilise ni Vue ni l'API, pour s'afficher même quand le reste est en panne ; textes dans `erreur.*` des fichiers de langue ;
- une erreur PHP dans une page affiche la page 500 au lieu d'une page blanche ou d'un message technique (`front/inclus/erreurs.php`, le détail va dans le journal du serveur) ;
- un utilisateur connecté qui ouvre une page réservée à un autre rôle arrive sur la page 403 (`exigerConnexion` dans `api.js`).

Pour essayer : `/nimporte-quoi` (404), `/assets/` (403), `/erreur?code=500`, ou `/admin/utilisateurs` connecté en particulier (403).

## Une application, un affichage par rôle

Particuliers, professionnels et salariés utilisent la même application (`front/espace/`). Le fichier
`front/espace/inclus/espace.php` liste chaque page avec les rôles qui y ont accès : le menu n'affiche
que les pages du rôle connecté, et une page refuse un rôle qui n'est pas dans sa liste. Dans une page
partagée, une partie propre à un rôle s'écrit `<div v-if="roleConnecte() === 'professionnel'">`.

Ces contrôles ne règlent que l'affichage : les droits sont vérifiés par l'API Go sur chaque route.

Pour ajouter une page : créer `front/espace/ma-page.php` et `front/espace/js/ma-page.js`, puis l'ajouter
dans la liste de `espace.php` avec son libellé, son icône et ses rôles.

## Multilingue

Le front utilise la bibliothèque [vue-i18n](https://vue-i18n.intlify.dev/) (v11, chargée par CDN).
Les textes sont dans un fichier JSON par langue : `front/assets/locales/fr.json`, `en.json`. La liste
des langues proposées est en base (table `langues`, liée à la langue préférée de chaque utilisateur).

Dans un template Vue, un texte s'écrit `{{ $t('nav.mes_annonces') }}`, avec des paramètres
`{{ $t('accueil.bonjour', { prenom }) }}` ou une valeur par défaut `{{ $t('categorie.' + code, code) }}`.
Dans le JavaScript, on utilise `t(...)` de la même façon.

**Ajouter une langue, sans modifier le code** : back-office, page **Langues** (`/admin/langues`).
L'administrateur crée la langue (code à deux lettres, nom), télécharge `fr.json` comme modèle, le traduit
et importe le fichier : l'API refuse un fichier auquel il manque des textes (`api/internal/api/langues.go`),
puis l'enregistre dans `front/assets/locales/`. La langue apparaît alors dans le sélecteur de langue.
Une clé absente d'une langue s'affiche en français (`fallbackLocale`).

**Textes venant de l'API** : l'API écrit ses messages d'erreur et ses notifications en français. Le front
les traduit au moment de les afficher, sans rien changer dans le code Go :
- `appelerApi` (`assets/js/api.js`) remplace le message `{"erreur": "..."}` de toute réponse en erreur par
  sa traduction, prise dans la section `erreurs_api` du fichier de langue ;
- la cloche des notifications traduit le titre et le message avec la section `notifications_api` ;
- la notification push OneSignal part en français et en anglais : l'API prend le texte anglais dans la même
  section de `en.json` (`traduireNotification`, `notifications.go`), et l'appareil affiche sa langue.

Les clés de ces deux sections sont les textes français, dont les parties variables sont remplacées :
`{n}` pour un nombre, `{t}` pour un titre entre « », `{m}` pour le motif d'un refus (après « Motif : »).
Exemple : `"Ton annonce « {t} » a été refusée. Motif : {m}": "Your listing \"{t}\" was rejected. Reason: {m}"`.
Un nouveau message d'erreur s'ajoute dans ces sections de `fr.json` et `en.json` ; sans traduction, il
s'affiche en français. Les documents PDF (factures, contrats, attestations) restent en français : ce sont
des documents à valeur légale établis par une entreprise française.

## Annonces

`/espace/annonces` (`espace/annonces.php`, `espace/js/annonces.js`, `assets/css/annonces.css`) se présente comme un site de petites annonces : recherche, filtres demandés par le sujet (« type, localisation et projet potentiel ») — don ou vente, matériau, projet potentiel (meuble, luminaire, décoration, rangement, jardin, mode et accessoires, jouets, bricolage), lieu (liste des lieux existants), prix maximum, tri —, grille de cartes avec photo et prix, « Voir plus » (pages de 24, calculées par l'API) et fiche détaillée (photos, projets potentiels, vendeur, action). `/espace/annonces?annonce=12` ouvre directement une fiche.
- **Photos** : 4 au plus par annonce (`photos_annonce`, migration 032), réduites dans le navigateur, vérifiées par le serveur comme celles des projets (`api/internal/api/photos.go`). Ajouter une photo à une annonce publiée la renvoie en validation ; l'administrateur voit les photos dans la page de validation.
- **Dons** : « Réserver ce don » (particuliers et professionnels) passe l'annonce en « réservée » avec la personne dans `acheteur_id` ; le donneur est notifié, voit ses coordonnées dans Mes annonces, puis la marque « cédée » ou annule la réservation. L'onglet « **Mes objets** » regroupe ce que la personne a réservé, reçu (don remis) ou acheté, avec la facture d'un achat ; elle est notifiée quand le donneur marque le don « cédé » et quand son achat est confirmé (« Achat confirmé »), le vendeur recevant toujours « Objet vendu ! ». (Une vente reste achetée par une commande, voir « Achats et paiement ».)
- **Projets potentiels** : 3 au plus par annonce ; les annonces existantes ont reçu une proposition déduite de leur matériau (migration 032), modifiable par leur auteur.
- **Dépôt et validation** : particuliers et professionnels déposent leurs annonces depuis « Mes annonces » (un professionnel peut ensuite les sponsoriser, page Contrats). Chaque annonce est validée par l'administrateur ; un refus demande un motif, envoyé à l'auteur dans sa notification.

## Projets d'upcycling

Le sujet demande de « documenter les étapes de transformation des objets et partager leurs créations avec la communauté » (et, pour les professionnels, la « mise en avant des projets »).
- **Mes projets** (`/espace/projets`, particuliers et professionnels) : créer un projet (titre, description, matériau principal), ajouter des étapes (avant, pendant, après) avec jusqu'à 3 photos chacune, partager le projet ou le garder privé. Les photos sont réduites dans le navigateur (1 600 px au plus, en JPEG, sans les informations cachées comme la position GPS) puis envoyées en `multipart/form-data` à `POST /api/projets/{id}/etapes`.
- **Galerie publique** (`/projets`, `front/projets.php`, `assets/js/galerie-projets.js`) : les projets partagés, visibles par tous dès leur partage (le sujet ne demande pas de validation pour les projets), filtre par matériau, recherche, et une page par projet (`/projets?projet=12`) avec l'avant / après, la frise des étapes, l'auteur, « Discuter sur le forum » (catégorie Projets & réalisations, titre proposé) et « Copier le lien ». L'accueil montre les 4 derniers dans « Ils l'ont fait ».
- **Mise en avant** : une campagne publicitaire active qui cible le projet (Contrats & facturation des professionnels) ; le projet passe alors en tête de la galerie, en grand.
- **Photos** : stockées dans la base (table `photos_projet`, migration 031), comme les PDF. Le serveur vérifie le vrai format d'après le contenu (JPG, PNG ou WebP, 5 Mo au plus, 3 par étape). `GET /api/projets/photos/{id}` : publique pour un projet partagé, réservée à l'auteur sinon.
- L'en-tête des pages publiques secondaires (forum, projets) est commun : `front/inclus/bandeau-public.php` et `assets/css/pages-publiques.css`.

## Catalogue des particuliers

`/espace/catalogue` (`espace/catalogue.php`, `espace/js/catalogue.js`, `assets/css/catalogue.css`) présente les formations, ateliers et événements comme un agenda : « À la une » (les prochaines formations où il reste de la place), onglets À venir / Mes inscriptions / Passées (avec l'attestation à télécharger), recherche et filtres (type, gratuit, places disponibles, cette semaine, lieu), sessions groupées par mois avec une couleur par type (formation verte, atelier brun, événement bleu) et une jauge de places, et une fiche détaillée (durée, lieu, matériel à apporter, animateur, bouton d'inscription) à droite sur grand écran, en plein écran sinon. `/espace/catalogue?offre=formation-12` ouvre directement une fiche. Données : `GET /api/catalogue` (sessions à venir) et `GET /api/catalogue?vue=passees` (`api/internal/api/catalogue.go`).

## Achats et paiement

Quatre achats passent par le même parcours : payer une **formation** (Catalogue → « Payer et s'inscrire »), acheter un **objet en vente** (Annonces → « Acheter »), et pour les professionnels l'**abonnement Premium** (Mon compte → « Passer Premium ») et une **campagne publicitaire** (Contrats & Facturation → « Nouvelle campagne », 100 à 500 €/mois, l'élément apparaît « À la une »). Chaque achat produit une facture PDF ; l'abonnement et la campagne produisent aussi un contrat PDF. Le parcours est dans `api/internal/api/commandes.go` :

1. `POST /api/commandes` crée une commande en attente : l'objet est réservé, la place de formation est retenue pendant 30 minutes ;
2. paiement confirmé → `confirmerCommande()` : inscription payée ou objet cédé à l'acheteur, paiement enregistré avec `enregistrerPaiement()` (commission comprise pour les ventes), facture PDF archivée, vendeur ou formateur notifié ;
3. paiement abandonné ou délai dépassé → `annulerCommande()` : l'objet est remis en vente.

### Factures conformes

Les factures suivent les mentions obligatoires des fiches officielles service-public.gouv.fr [F31808](https://entreprendre.service-public.gouv.fr/vosdroits/F31808), [F23208](https://entreprendre.service-public.gouv.fr/vosdroits/F23208) et [F23211](https://entreprendre.service-public.gouv.fr/vosdroits/F23211) (`api/internal/api/factures.go` pour les données, `factures_pdf.go` pour la mise en page) :

- **identité de l'émetteur** (dénomination, forme juridique, capital, adresse du siège, SIREN, n° de TVA intracommunautaire) lue dans la table `informations_entreprise` (migration 033). UpcycleConnect étant l'entreprise fictive du sujet, le SIREN et le n° de TVA sont des valeurs d'exemple ;
- **numéro chronologique et continu** par année (`FAC-2026-000001`, table `factures`) : il est attribué dans la même transaction que l'enregistrement du PDF, donc un échec ne laisse pas de trou ;
- dates d'émission et de la vente, client (SIREN et adresse pour un professionnel), quantité, prix unitaire HT, taux et montant de TVA (20 %, calculée à partir du TTC payé), totaux HT et TTC, paiement, nature de l'opération, escompte (néant), pénalités de retard (taux BCE + 10 points) et, pour un client professionnel, l'indemnité forfaitaire de 40 € ;
- **vente d'un objet** : la facture de l'acheteur est établie au nom et pour le compte du vendeur, sans TVA quand le vendeur est un particulier ; le vendeur reçoit une seconde facture (« Facture de commission », avec TVA) pour la commission retenue par UpcycleConnect.

Les factures émises avant la migration 033 ne sont pas modifiées (une facture émise ne se réécrit pas).

Le paiement passe uniquement par Stripe Checkout (voir « Stripe Checkout (mode test) » plus bas) : sans `STRIPE_SECRET_KEY` dans `.env`, l'achat est refusé avec le message « STRIPE_SECRET_KEY n'est pas configurée ».

### Impact CO2 (statistiques des professionnels)

CO2 évité = poids de chaque objet récupéré × facteur de son matériau. Le particulier indique le matériau et un poids approximatif à la demande de dépôt, le salarié peut corriger le poids à la validation. Les facteurs (kg CO2e évités par kg réemployé) sont modifiables par l'admin (page Catégories) et sourcés : ADEME Base Carbone n° 20907 (bois/mobilier), 26729 (acier), 26741 (verre), 20836 (plastique), et Refashion, bilan environnemental 2026 (textile). C'est une estimation, présentée comme telle aux professionnels.

### Stripe Checkout (mode test)

Les paiements UpcycleConnect utilisent exclusivement Stripe Checkout.

#### Configuration

Dans `.env` :

- `STRIPE_SECRET_KEY=sk_test_...`
- `STRIPE_WEBHOOK_SECRET=whsec_...`
- `FRONTEND_URL=http://localhost:8082` (adresse du site, **sans `/` à la fin** : sur le serveur, `http://192.168.100.10:8082`). C'est la page où Stripe renvoie le navigateur après le paiement.

Les variables Stripe sont transmises au conteneur API via `docker-compose.yml`.

#### Parcours de paiement

Lorsqu'une commande est créée :

1. L'API crée la commande.
2. L'API crée une session Stripe Checkout.
3. L'utilisateur est redirigé vers Stripe.
4. Stripe transmet l'événement au webhook `/api/stripe/webhook`.
5. Le webhook vérifie la signature, le montant et la devise.
6. La commande est confirmée par `confirmerCommande()`.
7. Le paiement, la facture et les notifications sont enregistrés.
8. Le service acheté est activé.

#### Webhook local

Pour le développement local, utiliser Stripe CLI :

```bash
stripe listen --forward-to localhost:8081/api/stripe/webhook --events checkout.session.completed,checkout.session.expired,checkout.session.async_payment_succeeded,checkout.session.async_payment_failed
```

Sans installer la Stripe CLI, la même commande passe par Docker (`host.docker.internal` = la machine hôte, où tourne l'API) :

```bash
docker run --rm -it stripe/stripe-cli listen --api-key sk_test_... --forward-to host.docker.internal:8081/api/stripe/webhook --events checkout.session.completed,checkout.session.expired,checkout.session.async_payment_succeeded,checkout.session.async_payment_failed
```

`--events` est obligatoire avec les versions récentes de la Stripe CLI (sinon : « must specify events to forward »). La commande affiche `whsec_...` : à copier dans `STRIPE_WEBHOOK_SECRET` du `.env`, puis relancer l'API (`docker compose up -d api`). Le terminal doit rester ouvert pendant les tests. Sur le serveur, la commande est lancée sur la VM avec `--forward-to localhost:8081/api/stripe/webhook`.

#### Cartes de test

- `4242 4242 4242 4242` : paiement accepté (date future, CVC au choix) ;
- `4000 0000 0000 0002` : carte refusée, la commande n'est pas confirmée ;
- bouton retour de la page Stripe : la commande est annulée et l'objet est remis en vente.

## Formations, ateliers et événements

- Les salariés proposent les offres (`/espace/formations`, `ateliers`, `evenements`) ; **seul l'administrateur
  les valide** (back-office, page Validations), avec un motif obligatoire en cas de refus.
- Le tarif d'une formation est compris entre **20 et 100 € par personne** (annexe du sujet), contrôlé par
  l'API (`validerFormation`, `formations.go`) et par le formulaire.
- Un clic sur une offre ouvre sa fiche de détail (composant `assets/js/fiche-offre.js`). Pour le salarié qui
  l'anime et pour l'administrateur, la fiche affiche la **liste des inscrits**
  (`GET /api/salaries/offres/{type}/{id}/inscrits`, `planning.go`).
- Le planning du salarié (`/espace/planning`) regroupe les formations qu'il a créées, les ateliers et les
  événements qu'il anime.

## Upcycling Score

`/espace/score` (particuliers) : points gagnés (barème dans `score.go`), historique, et impact écologique :
kg de déchets évités et kg de CO2 évité, calculés sur les dépôts récupérés par un professionnel avec le
poids et le facteur CO2 du matériau de chaque objet (même calcul que les statistiques des professionnels).

## Notifications

- **Dans le site** : chaque notification métier (inscription, annonce validée ou refusée avec son motif, dépôt,
  achat, réponse sur le forum…) est enregistrée en base (`notifications_utilisateurs`) et affichée dans la
  cloche de l'espace. Cela fonctionne partout, sans configuration.
- **Push OneSignal** : en plus, si `ONESIGNAL_APP_ID` et `ONESIGNAL_REST_API_KEY` sont remplis dans `.env`.
  Le navigateur n'accepte les notifications push que sur `localhost` ou en HTTPS, et l'adresse du site doit
  être déclarée dans le tableau de bord OneSignal. L'administrateur envoie des notifications à un groupe
  depuis le back-office, page Notifications.

## Sécurité

- Mots de passe hachés avec bcrypt ; requêtes SQL paramétrées ; droits vérifiés par l'API sur chaque route.
- **Limite des tentatives de connexion** : après 5 échecs pour un même e-mail, la connexion à ce compte est
  bloquée 15 minutes (`limite_connexion.go`).
- **CORS** : l'API n'accepte que les appels du front d'UpcycleConnect, c'est-à-dire une page servie par la
  même machine (localhost en développement, l'adresse du serveur une fois déployé) ou l'adresse
  `FRONTEND_URL` (`api/internal/middleware/cors.go`).

## Déploiement en production

Le serveur de production (`192.168.100.10`) fait tourner le même `docker compose` qu'en local, derrière
un **reverse proxy Nginx installé sur la VM**, en HTTPS. C'est la seule porte d'entrée du site :

| Adresse | Renvoyée vers |
|---|---|
| https://192.168.100.10/ | le front (conteneur `web`, `127.0.0.1:8082`) |
| https://192.168.100.10/api | l'API (`127.0.0.1:8081`) |

- **Ports fermés au réseau** : dans `docker-compose.yml`, tous les ports publiés écoutent seulement sur
  `127.0.0.1` (front 8082, API 8081, Adminer 8080, PostgreSQL 5433). Seuls le proxy Nginx et le
  service Stripe CLI (`stripe listen --forward-to localhost:8081/api/stripe/webhook`), qui tournent sur
  la VM, y accèdent. En local, rien ne change : `localhost` fonctionne comme avant.
- **Adresse de l'API côté front** : `front/assets/js/config.js` appelle `/api` sur la même origine quand
  la page est en HTTPS (derrière le proxy), et `http://<hôte>:8081/api` en HTTP (développement).
- **`.env` du serveur** : `FRONTEND_URL=https://192.168.100.10`. C'est l'adresse de retour après un
  paiement Stripe, et l'origine acceptée par le CORS de l'API.
- **HTTPS** : il permet aussi les notifications push OneSignal (voir « Notifications »), à condition de
  déclarer `https://192.168.100.10` dans le tableau de bord OneSignal.

Mise à jour du serveur :

```bash
git pull origin main
docker compose exec -T postgres sh /db/migrer.sh   # nouvelles migrations éventuelles
docker compose up -d --build                       # reconstruit l'API, applique docker-compose.yml et .env
```

## Organisation Git

- `main` : version stable, modifiée uniquement par Pull Request
- `develop` : branche d'intégration
- `feature/<sujet>`, `fix/<sujet>`, `chore/<sujet>` : une branche par tâche, fusionnée dans `develop` par Pull Request

Messages de commit au format [Conventional Commits](https://www.conventionalcommits.org/fr/) :
`feat(api): ...`, `fix(front): ...`, `chore: ...`.

## Déploiement 

sudo ./deploy/install.sh                        # base avec données de démonstration
sudo MODE_BASE=vide ./deploy/install.sh         # base vide + création du compte administrateur 

Pour fabriquer l'archive à rendre sans .env ni historique :

git archive --format=tar.gz -o upcycleconnect.tar.gz HEAD