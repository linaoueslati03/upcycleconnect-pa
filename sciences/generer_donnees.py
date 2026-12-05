"""Génère des acteurs simulés et leur historique dans la base, pour le bloc Sciences.

Crée des salariés, des offres (formations, ateliers, événements), puis des particuliers et des
professionnels qui suivent les profils de profils.py : inscriptions, dépôts, achats d'annonces,
abonnements Premium, annonces publiées, paiements, points de score, ainsi que les charges de la plateforme.
Les comptes générés sont reconnaissables à leur domaine e-mail (DOMAINE), ce qui permet de les supprimer
et de les régénérer avec --reinitialiser sans toucher aux autres données.

Utilisation (base démarrée, migrations appliquées) :
    python3 generer_donnees.py [--acteurs 600] [--graine 42] [--date-reference AAAA-MM-JJ] [--reinitialiser]
    python3 generer_donnees.py --charges-seulement
"""

import argparse
import bisect
import math
import random
import sys
import unicodedata
from datetime import date, datetime, time, timedelta
from decimal import Decimal

import psycopg

from config import parametres_connexion
from profils import PART_SITE_HABITUEL, PROFILS, SITES, TYPES_DEMANDE, tirer_demande, tirer_poids

# Domaine e-mail des comptes générés (domaine réservé, aucun e-mail réel).
DOMAINE = "example.com"
# Empreinte bcrypt du mot de passe commun aux comptes de démonstration (même valeur que les seeds).
HASH_MOT_DE_PASSE = "$2a$10$HDK2AXzOOGuvVHeeI759R.Xz2oREQp2BAQRL381FMBAvIrXZZGqGO"
# Durée de l'historique simulé, en jours avant la date de référence.
JOURS_HISTORIQUE = 540
NB_SALARIES = 6

# Points de score gagnés pour chaque action (inscription, annonce cédée, dépôt récupéré).
POINTS_INSCRIPTION = 5
POINTS_ANNONCE_CEDEE = 15
POINTS_DEPOT_RECUPERE = 10

# Listes utilisées pour composer des noms, titres, lieux et descriptions vraisemblables.
PRENOMS = [
    "Emma", "Louise", "Jade", "Alice", "Chloé", "Lina", "Léa", "Manon", "Inès", "Camille",
    "Sarah", "Zoé", "Anna", "Julia", "Nora", "Yasmine", "Clara", "Maëlys", "Rose", "Lou",
    "Gabriel", "Léo", "Raphaël", "Louis", "Arthur", "Jules", "Adam", "Hugo", "Nathan", "Paul",
    "Tom", "Noah", "Sacha", "Mohamed", "Ethan", "Théo", "Victor", "Malo", "Karim", "Antoine",
]
NOMS = [
    "Martin", "Bernard", "Dubois", "Thomas", "Robert", "Richard", "Petit", "Durand", "Leroy", "Moreau",
    "Simon", "Laurent", "Lefebvre", "Michel", "Garcia", "David", "Bertrand", "Roux", "Vincent", "Fournier",
    "Morel", "Girard", "André", "Mercier", "Dupont", "Lambert", "Bonnet", "François", "Martinez", "Legrand",
    "Garnier", "Faure", "Rousseau", "Blanc", "Guerin", "Muller", "Henry", "Benali", "Nguyen", "Haddad",
]
TITRES = {
    "formation": [
        "Upcycling textile : les bases", "Restaurer un meuble ancien", "Fabriquer avec des palettes",
        "Soudure et récupération de métal", "Couture zéro déchet", "Luminaires en matériaux récupérés",
        "Réparer son petit électroménager", "Tapisserie de sièges", "Mosaïque en verre recyclé",
        "Initiation à l'ébénisterie durable", "Créer sa marque upcyclée", "Vendre ses créations upcyclées",
    ],
    "atelier": [
        "Réparer ses vêtements", "Bijoux en capsules", "Tote bag en tissu récupéré", "Cadres en bois flotté",
        "Pots de fleurs en pneus", "Lampe en bocal", "Patchwork de chutes", "Étagère en caisses de vin",
        "Customiser un jean", "Repair Café vélo",
    ],
    "evenement": [
        "Repair Café", "Troc de printemps", "Marché des créateurs upcycling", "Conférence économie circulaire",
        "Journée portes ouvertes", "Défi zéro déchet", "Expo des projets de la communauté", "Nettoyage de quartier",
    ],
}
LIEUX_EVENEMENT = ["Salle polyvalente", "Hall d'accueil", "Cour intérieure", "Salle de conférence"]
DESCRIPTIONS = {
    "formation": [
        "Session pratique en petit groupe, matériel fourni.",
        "Formation pour débutants, aucun prérequis.",
        "Session de perfectionnement animée avec un artisan partenaire.",
    ],
    "atelier": [
        "Atelier convivial de deux heures, ouvert à tous.",
        "Venez avec vos objets, on les transforme ensemble.",
        "Atelier découverte, outils et conseils sur place.",
    ],
    "evenement": [
        "Événement gratuit ouvert à toute la communauté.",
        "Rencontre entre particuliers, artisans et salariés d'UpcycleConnect.",
        "Animations, démonstrations et échanges autour de l'upcycling.",
    ],
    "annonce": [
        "Bon état général, à récupérer sur place.",
        "Quelques traces d'usage, idéal pour un projet d'upcycling.",
        "Lot complet, disponible rapidement.",
    ],
}
OBJETS = {
    "bois": ["Lot de planches en chêne", "Chaises bistrot à restaurer", "Palettes", "Portes anciennes", "Caisses de vin"],
    "metal": ["Radiateur en fonte", "Tôles de zinc", "Pieds de table en acier", "Jantes de vélo", "Chutes de cuivre"],
    "textile": ["Rouleaux de tissu ancien", "Chutes de cuir", "Jeans usés", "Rideaux en lin", "Sacs de laine"],
    "verre": ["Bocaux en verre", "Portes vitrées", "Bouteilles colorées", "Miroirs anciens", "Vitraux"],
    "plastique": ["Bidons propres", "Caisses en plastique", "Bouchons triés", "Bâches", "Jouets à réparer"],
}

# Poids type de chaque objet (kg), utilisé pour estimer le CO2 évité dans l'espace professionnel.
# Les dépôts générés sont marqués « poids estimé ». Même table que la migration 026.
POIDS_OBJETS = {
    "Lot de planches en chêne": 25, "Chaises bistrot à restaurer": 10, "Palettes": 20, "Portes anciennes": 25,
    "Caisses de vin": 4, "Radiateur en fonte": 40, "Tôles de zinc": 10, "Pieds de table en acier": 8,
    "Jantes de vélo": 3, "Chutes de cuivre": 5, "Rouleaux de tissu ancien": 6, "Chutes de cuir": 3, "Jeans usés": 3,
    "Rideaux en lin": 3, "Sacs de laine": 5, "Bocaux en verre": 5, "Portes vitrées": 20, "Bouteilles colorées": 6,
    "Miroirs anciens": 8, "Vitraux": 10, "Bidons propres": 3, "Caisses en plastique": 4, "Bouchons triés": 2,
    "Bâches": 4, "Jouets à réparer": 3,
}
# Matériau de chaque objet, déduit de OBJETS (objet -> code du matériau).
MATERIAU_OBJET = {objet: code for code, objets in OBJETS.items() for objet in objets}


def sans_accents(texte):
    """Simplifie un texte pour un e-mail : sans accents, sans espaces ni apostrophes, en minuscules."""
    texte = unicodedata.normalize("NFKD", texte)
    return "".join(c for c in texte if not unicodedata.combining(c)).replace(" ", "").replace("'", "").lower()


def ajouter_mois(jour, nb):
    """Ajoute nb mois à une date.

    Le jour est ramené à 28 au plus, pour que la date existe quel que soit le mois.
    """
    mois = jour.month - 1 + nb
    return date(jour.year + mois // 12, mois % 12 + 1, min(jour.day, 28))


def argent(valeur):
    """Convertit une valeur en montant Decimal arrondi au centime."""
    return Decimal(str(valeur)).quantize(Decimal("0.01"))


class Generateur:
    """Simule en mémoire l'activité de la plateforme avant son écriture en base.

    Les objets créés (utilisateurs, offres, inscriptions, annonces, abonnements, dépôts, paiements,
    points de score) sont de simples dictionnaires reliés entre eux ; leurs identifiants ne sont
    attribués qu'à l'écriture (voir reserver_identifiants).
    """

    def __init__(self, rng, reference, nb_acteurs, categories, conteneurs, prix_premium, codes_existants):
        """Prépare un générateur vide.

        Args:
            rng (random.Random): générateur aléatoire à graine fixe.
            reference (datetime): date de fin de l'historique.
            nb_acteurs (int): nombre de particuliers et professionnels à créer.
            categories (dict): code du matériau -> identifiant en base.
            conteneurs (dict): site -> liste des identifiants de conteneurs.
            prix_premium (Decimal): prix mensuel de l'abonnement Premium.
            codes_existants (list[str]): codes de dépôt déjà utilisés, à ne pas réattribuer.
        """
        self.rng = rng
        self.reference = reference
        self.nb_acteurs = nb_acteurs
        self.categories = categories
        self.conteneurs = conteneurs
        self.prix_premium = prix_premium
        self.codes = set(codes_existants)
        self.utilisateurs = []
        self.salaries = []
        self.offres = {t: [] for t in ("formation", "atelier", "evenement")}
        self.dates_offres = {}
        self.inscriptions = []
        self.annonces = []
        self.abonnements = []
        self.depots = []
        self.paiements = []
        self.scores = []
        self.compteur_paiements = 0

    def debut_taux_actuel(self):
        """Renvoie la date à partir de laquelle le taux de commission actuel s'applique (il y a 5 mois)."""
        debut_mois = self.reference.replace(day=1, hour=0, minute=0, second=0, microsecond=0)
        return datetime.combine(ajouter_mois(debut_mois.date(), -5), time())

    def taux_commission(self, quand):
        """Renvoie le taux de commission en vigueur à une date : 7 % avant le changement de taux, 8 % après."""
        return Decimal("7.00") if quand < self.debut_taux_actuel() else Decimal("8.00")

    def nouvel_identifiant_paiement(self, prefixe):
        """Renvoie un identifiant de paiement fictif unique, au format des identifiants Stripe (pi_...)."""
        self.compteur_paiements += 1
        return f"pi_gen_{prefixe}_{self.compteur_paiements}"

    def nouveau_code(self, octets):
        """Tire un code hexadécimal de la longueur demandée (en octets) qui n'a encore jamais servi.

        Sert pour les codes d'ouverture et les codes-barres des dépôts, uniques en base.
        """
        while True:
            code = f"{self.rng.getrandbits(octets * 8):0{octets * 2}x}"
            if code not in self.codes:
                self.codes.add(code)
                return code

    def ajouter_score(self, utilisateur, delta, motif, quand):
        """Enregistre un gain de points et met à jour le score de l'utilisateur."""
        self.scores.append({"utilisateur": utilisateur, "delta": delta, "motif": motif, "date": quand})
        utilisateur["score"] += delta

    def creer_salaries(self):
        """Crée les salariés ; les deux premiers sont responsables (ils valident les offres)."""
        for i in range(NB_SALARIES):
            prenom, nom = self.rng.choice(PRENOMS), self.rng.choice(NOMS)
            salarie = {
                "role": "salarie",
                "prenom": prenom,
                "nom": nom,
                "email": f"{sans_accents(prenom)}.{sans_accents(nom)}.salarie{i + 1}@{DOMAINE}",
                "date_creation": self.reference - timedelta(days=JOURS_HISTORIQUE + 60),
                "statut": "actif",
                "score": 0,
                "abonnement": "freemium",
                "responsable": i < 2,
            }
            self.utilisateurs.append(salarie)
            self.salaries.append(salarie)

    def creer_offres(self):
        """Crée les offres sur toute la période, à intervalles irréguliers, pour chaque type.

        Les offres passées sont terminées, les futures sont publiées ; une formation sur sept environ
        est gratuite. Les dates de début sont gardées triées pour la recherche par bisect.
        """
        responsables = [s for s in self.salaries if s["responsable"]]
        intervalles = {"formation": 3.5, "atelier": 3.5, "evenement": 6.0}
        for type_offre, intervalle in intervalles.items():
            jour = self.reference - timedelta(days=JOURS_HISTORIQUE + 20)
            fin = self.reference + timedelta(days=45)
            while jour < fin:
                debut = datetime.combine(jour.date(), time(self.rng.choice([10, 14, 18])))
                offre = {
                    "type": type_offre,
                    "titre": self.rng.choice(TITRES[type_offre]),
                    "site": tirer_poids(self.rng, SITES),
                    "date_debut": debut,
                    "date_fin": debut + timedelta(hours=self.rng.choice([2, 3])),
                    "statut": "termine" if debut < self.reference else "publie",
                    "createur": self.rng.choice(self.salaries),
                    "valideur": self.rng.choice(responsables),
                    "inscrits": set(),
                    "nb_places": None,
                    "tarif": Decimal("0"),
                }
                if type_offre == "formation":
                    offre["nb_places"] = self.rng.choice([10, 12, 15, 20])
                    # Tarif de 20 à 100 € par personne, comme le fixe l'annexe du sujet.
                    offre["tarif"] = argent(self.rng.randrange(20, 101, 5))
                self.offres[type_offre].append(offre)
                jour += timedelta(days=intervalle * self.rng.uniform(0.6, 1.4))
            self.dates_offres[type_offre] = [o["date_debut"] for o in self.offres[type_offre]]

    def creer_acteurs(self):
        """Crée les particuliers et professionnels, chacun avec un profil tiré selon la part de chaque profil.

        Les dates d'inscription sont plus nombreuses dans la période récente (croissance de la plateforme).
        Prépare aussi les listes de professionnels (récupérateurs de dépôts) et de vendeurs pondérés.
        """
        noms_profils = list(PROFILS)
        parts = [PROFILS[p]["part"] for p in noms_profils]
        for i in range(self.nb_acteurs):
            profil = self.rng.choices(noms_profils, weights=parts)[0]
            prenom, nom = self.rng.choice(PRENOMS), self.rng.choice(NOMS)
            jours = max(1.0, JOURS_HISTORIQUE * (1 - math.sqrt(self.rng.random())))
            self.utilisateurs.append({
                "role": PROFILS[profil]["role"],
                "profil": profil,
                "prenom": prenom,
                "nom": nom,
                "email": f"{sans_accents(prenom)}.{sans_accents(nom)}.{i + 1}@{DOMAINE}",
                "date_creation": self.reference - timedelta(days=jours),
                "statut": "suspendu" if self.rng.random() < 0.03 else "actif",
                "site": tirer_poids(self.rng, SITES),
                "categories": PROFILS[profil]["categories"],
                "score": 0,
                "abonnement": "freemium",
                "abonnement_en_cours": None,
            })
        self.pros = self.acteurs("professionnel")
        self.poids_pros = [3 if p["profil"] == "artisan_acheteur" else 1 for p in self.pros]
        self.vendeurs = sorted(self.acteurs("particulier"), key=lambda u: u["date_creation"])
        self.dates_vendeurs = [v["date_creation"] for v in self.vendeurs]
        cumul, total = [], 0.0
        for vendeur in self.vendeurs:
            total += PROFILS[vendeur["profil"]]["annonces_par_mois"]
            cumul.append(total)
        self.cumul_vendeurs = cumul

    def acteurs(self, role=None):
        """Renvoie les acteurs simulés (pas les salariés), éventuellement filtrés par rôle."""
        return [u for u in self.utilisateurs if "profil" in u and (role is None or u["role"] == role)]

    def site_demande(self, acteur):
        """Renvoie le site d'une demande : le plus souvent celui de l'acteur, parfois un autre."""
        if self.rng.random() < PART_SITE_HABITUEL:
            return acteur["site"]
        return tirer_poids(self.rng, SITES)

    def categorie(self, acteur):
        """Tire un matériau selon les préférences de l'acteur, limité aux matériaux présents en base."""
        code = tirer_poids(self.rng, acteur["categories"])
        return code if code in self.categories else self.rng.choice(list(self.categories))

    def abonnement_actif(self, acteur, quand):
        """Indique si l'acteur a un abonnement Premium en cours à cette date."""
        abo = acteur["abonnement_en_cours"]
        if abo is None:
            return False
        return abo["date_fin"] is None or quand.date() < abo["date_fin"]

    def inscrire(self, acteur, type_offre, quand):
        """Inscrit l'acteur à une offre qui commence dans les 45 jours, de préférence sur son site.

        Une offre payante crée aussi un paiement. L'inscription rapporte des points.

        Returns:
            bool: False si aucune offre n'a de place libre dans la période.
        """
        dates = self.dates_offres[type_offre]
        debut = bisect.bisect_left(dates, quand + timedelta(days=1))
        fin = bisect.bisect_right(dates, quand + timedelta(days=45))
        candidates = [
            o for o in self.offres[type_offre][debut:fin]
            if id(acteur) not in o["inscrits"] and (o["nb_places"] is None or len(o["inscrits"]) < o["nb_places"])
        ]
        if not candidates:
            return False
        site = self.site_demande(acteur)
        du_site = [o for o in candidates if o["site"] == site]
        offre = self.rng.choice(du_site or candidates)
        offre["inscrits"].add(id(acteur))
        payant = offre["tarif"] > 0
        self.inscriptions.append({
            "utilisateur": acteur,
            "offre": offre,
            "date": quand,
            "statut_paiement": "paye" if payant else "gratuit",
            "montant": offre["tarif"],
        })
        if payant:
            self.paiements.append({
                "utilisateur": acteur, "source": type_offre, "reference": offre, "montant": offre["tarif"],
                "taux": None, "commission": None, "statut": "reussi",
                "stripe_id": self.nouvel_identifiant_paiement("ins"), "date": quand,
            })
        self.ajouter_score(acteur, POINTS_INSCRIPTION, "Inscription à une offre", quand)
        return True

    def deposer(self, acteur, quand):
        """Crée un dépôt en conteneur.

        Un dépôt de plus de 20 jours est considéré comme validé puis récupéré par un professionnel,
        avec des codes uniques ; la récupération rapporte des points au déposant.
        """
        site = self.site_demande(acteur)
        conteneur = self.rng.choice(self.conteneurs.get(site) or [c for liste in self.conteneurs.values() for c in liste])
        depot = {
            "utilisateur": acteur,
            "conteneur": conteneur,
            "description": self.rng.choice(OBJETS[self.categorie(acteur)]),
            "date_demande": quand,
            "statut": "demande",
            "code_ouverture": None,
            "code_barre": None,
            "recuperateur": None,
            "date_validation": None,
            "date_recuperation": None,
        }
        if self.reference - quand > timedelta(days=20):
            validation = quand + timedelta(days=self.rng.uniform(1, 3))
            recuperation = min(validation + timedelta(days=self.rng.uniform(2, 15)), self.reference - timedelta(hours=1))
            depot.update({
                "statut": "recuperee",
                "code_ouverture": self.nouveau_code(3),
                "code_barre": self.nouveau_code(8),
                "recuperateur": self.rng.choices(self.pros, weights=self.poids_pros)[0],
                "date_validation": validation,
                "date_recuperation": recuperation,
            })
            self.ajouter_score(acteur, POINTS_DEPOT_RECUPERE, "Dépôt récupéré", recuperation)
        self.depots.append(depot)
        return True

    def acheter_annonce(self, acheteur, quand):
        """Simule l'achat d'une annonce de vente auprès d'un particulier inscrit avant la demande.

        Le vendeur est tiré proportionnellement à son rythme de publication ; le paiement porte la
        commission en vigueur et l'annonce cédée rapporte des points au vendeur.

        Returns:
            bool: False s'il n'existe pas encore d'autre vendeur.
        """
        nb = bisect.bisect_left(self.dates_vendeurs, quand - timedelta(days=2))
        if nb == 0 or (nb == 1 and self.vendeurs[0] is acheteur):
            return False
        vendeur = acheteur
        while vendeur is acheteur:
            vendeur = self.rng.choices(self.vendeurs[:nb], cum_weights=self.cumul_vendeurs[:nb])[0]
        code = self.categorie(acheteur)
        mini, maxi = (30, 400) if acheteur["role"] == "professionnel" else (10, 150)
        prix = argent(self.rng.randrange(mini, maxi + 1, 5))
        creation = max(vendeur["date_creation"] + timedelta(hours=1), quand - timedelta(days=self.rng.uniform(1, 20)))
        annonce = {
            "utilisateur": vendeur,
            "titre": self.rng.choice(OBJETS[code]),
            "type": "vente",
            "prix": prix,
            "categorie": code,
            "localisation": self.site_demande(acheteur),
            "statut": "cedee",
            "date_creation": creation,
        }
        self.annonces.append(annonce)
        taux = self.taux_commission(quand)
        self.paiements.append({
            "utilisateur": acheteur, "source": "vente", "reference": annonce, "montant": prix,
            "taux": taux, "commission": argent(prix * taux / 100), "statut": "reussi",
            "stripe_id": self.nouvel_identifiant_paiement("vente"), "date": quand,
        })
        self.ajouter_score(vendeur, POINTS_ANNONCE_CEDEE, "Annonce cédée", quand)
        return True

    def abonner(self, acteur, quand):
        """Abonne un professionnel à Premium, avec un paiement par mois écoulé.

        Environ un abonnement sur trois est résilié après 2 à 8 mois, si cette date est déjà passée.
        """
        debut = quand.date()
        fin = None
        if self.rng.random() < 0.35:
            fin_prevue = ajouter_mois(debut, self.rng.randint(2, 8))
            if fin_prevue < self.reference.date():
                fin = fin_prevue
        abonnement = {
            "utilisateur": acteur,
            "montant": self.prix_premium,
            "statut": "resilie" if fin else "actif",
            "date_debut": debut,
            "date_fin": fin,
        }
        self.abonnements.append(abonnement)
        acteur["abonnement_en_cours"] = abonnement
        if fin is None:
            acteur["abonnement"] = "premium"
        limite = min(datetime.combine(fin, time(23, 59)), self.reference) if fin else self.reference
        mois = 0
        while datetime.combine(ajouter_mois(debut, mois), time(9)) < limite:
            self.paiements.append({
                "utilisateur": acteur, "source": "abonnement", "reference": abonnement, "montant": self.prix_premium,
                "taux": None, "commission": None, "statut": "reussi",
                "stripe_id": self.nouvel_identifiant_paiement("abo"),
                "date": datetime.combine(ajouter_mois(debut, mois), time(9)),
            })
            mois += 1
        return True

    def realiser(self, acteur, type_demande, quand):
        """Réalise une demande du type donné et renvoie True si elle a pu avoir lieu."""
        if type_demande in ("formation", "atelier", "evenement"):
            return self.inscrire(acteur, type_demande, quand)
        if type_demande == "depot":
            return self.deposer(acteur, quand)
        if type_demande == "achat_annonce":
            return self.acheter_annonce(acteur, quand)
        return self.abonner(acteur, quand)

    def simuler_demandes(self, acteur):
        """Simule toutes les demandes d'un acteur, de son inscription à la date de référence.

        Les intervalles suivent une loi exponentielle (demandes au hasard dans le temps, au rythme du profil).
        Premium n'est proposé qu'aux professionnels sans abonnement en cours.
        """
        profil = acteur["profil"]
        par_jour = PROFILS[profil]["demandes_par_mois"] / 30
        quand = acteur["date_creation"] + timedelta(days=self.rng.expovariate(par_jour))
        derniere = None
        while quand < self.reference:
            permis = [t for t in TYPES_DEMANDE if not (t == "premium" and (
                acteur["role"] != "professionnel" or self.abonnement_actif(acteur, quand)))]
            type_demande = tirer_demande(self.rng, profil, derniere, permis)
            if self.realiser(acteur, type_demande, quand):
                derniere = type_demande
            quand += timedelta(days=self.rng.expovariate(par_jour))

    def publier_annonces(self, acteur):
        """Simule les annonces publiées par un acteur et leur statut actuel selon leur âge."""
        profil = PROFILS[acteur["profil"]]
        par_jour = profil["annonces_par_mois"] / 30
        quand = acteur["date_creation"] + timedelta(days=self.rng.expovariate(par_jour))
        while quand < self.reference:
            vente = self.rng.random() < profil["part_vente"]
            code = self.categorie(acteur)
            age = self.reference - quand
            if age < timedelta(days=3):
                statut = "en_attente"
            else:
                tirage = self.rng.random()
                if tirage < 0.05:
                    statut = "refusee"
                elif not vente and tirage < 0.55:
                    statut = "cedee"
                elif tirage < 0.65:
                    statut = "reservee"
                else:
                    statut = "en_ligne"
            self.annonces.append({
                "utilisateur": acteur,
                "titre": self.rng.choice(OBJETS[code]),
                "type": "vente" if vente else "don",
                "prix": argent(self.rng.randrange(10, 200, 5)) if vente else None,
                "categorie": code,
                "localisation": self.site_demande(acteur),
                "statut": statut,
                "date_creation": quand,
            })
            if statut == "cedee":
                cession = min(quand + timedelta(days=self.rng.uniform(3, 30)), self.reference - timedelta(hours=1))
                self.ajouter_score(acteur, POINTS_ANNONCE_CEDEE, "Annonce cédée", cession)
            quand += timedelta(days=self.rng.expovariate(par_jour))

    def generer(self):
        """Lance toute la simulation : salariés, offres, acteurs, demandes puis annonces."""
        self.creer_salaries()
        self.creer_offres()
        self.creer_acteurs()
        for acteur in self.acteurs():
            self.simuler_demandes(acteur)
        for acteur in self.acteurs():
            self.publier_annonces(acteur)


# Charges de la plateforme (page Finances et tableau de bord admin).
# Elles sont enregistrées sans auteur (auteur_id NULL) : c'est ce qui les distingue des charges
# saisies par un administrateur, et ce qui permet de les remplacer avec --reinitialiser.
CHARGES_MENSUELLES = [
    # libellé, catégorie, montant, jour du mois, mois de démarrage après le début de l'historique
    ("Loyer des locaux", "loyers", 1200, 5, 0),
    ("Hébergement et serveurs", "infrastructure", 90, 10, 0),
    ("Licences logicielles", "infrastructure", 45, 10, 0),
    ("Salaire du coordinateur", "salaires", 2100, 28, 8),
]
# Coût d'animation d'une session (formation, atelier ou événement) pour la rémunération des animateurs.
COUT_ANIMATION_SESSION = 55
CHARGES_PONCTUELLES = [
    # libellé, catégorie, montant, mois après le début de l'historique
    ("Achat de conteneurs", "autre", 2400, 0),
    ("Campagne réseaux sociaux", "marketing", 350, 3),
    ("Salon de l'économie circulaire", "marketing", 600, 7),
    ("Achat de conteneurs", "autre", 1200, 9),
    ("Campagne réseaux sociaux", "marketing", 450, 11),
    ("Campagne réseaux sociaux", "marketing", 500, 15),
]


def ecrire_charges(cur, graine, reference):
    """Remplace les charges générées (sans auteur) depuis le premier mois de l'historique simulé.

    Args:
        cur: curseur psycopg ouvert dans la transaction.
        graine (int): graine du générateur (décalée pour ne pas reproduire les tirages des acteurs).
        reference (datetime): date de fin de l'historique.

    Returns:
        int: nombre de charges écrites (0 s'il n'y a pas de données générées).
    """
    cur.execute("DELETE FROM charges WHERE auteur_id IS NULL")
    cur.execute(f"SELECT min(date_creation) FROM utilisateurs WHERE id IN ({SOUS_REQUETE_GENERES})")
    premier = cur.fetchone()[0]
    if premier is None:
        return 0
    debut = premier.date().replace(day=1)
    fin = reference.date()

    # Rémunération des animateurs : proportionnelle au nombre de sessions passées de chaque mois
    cur.execute("""
        SELECT to_char(date_trunc('month', date_debut), 'YYYY-MM'), count(*) FROM (
            SELECT date_debut FROM formations UNION ALL SELECT date_debut FROM ateliers
            UNION ALL SELECT date_debut FROM evenements) o
        WHERE date_debut >= %s AND date_debut <= %s
        GROUP BY 1""", (debut, reference))
    sessions = dict(cur.fetchall())

    rng = random.Random(graine + 1)
    lignes = []
    mois = debut
    numero = 0
    while mois <= fin:
        for libelle, categorie, montant, jour, depart in CHARGES_MENSUELLES:
            if numero >= depart:
                lignes.append((libelle, categorie, argent(montant * rng.uniform(0.97, 1.03)), mois.replace(day=jour)))
        nb_sessions = sessions.get(mois.strftime("%Y-%m"), 0)
        if nb_sessions:
            lignes.append((f"Rémunération des animateurs ({nb_sessions} sessions)", "salaires",
                           argent(nb_sessions * COUT_ANIMATION_SESSION), mois.replace(day=27)))
        for libelle, categorie, montant, quand in CHARGES_PONCTUELLES:
            if quand == numero:
                lignes.append((libelle, categorie, argent(montant), mois.replace(day=15)))
        mois = ajouter_mois(mois, 1).replace(day=1)
        numero += 1

    lignes = [ligne for ligne in lignes if ligne[3] <= fin]
    copier(cur, "charges", ["libelle", "categorie", "montant", "date_charge"], lignes)
    return len(lignes)


def reserver_identifiants(cur, table, objets):
    """Réserve en une requête les identifiants SERIAL des objets avant leur insertion.

    Connaître les identifiants à l'avance permet de relier les objets entre eux et de tout insérer
    avec COPY, bien plus rapide que des INSERT ligne par ligne.
    """
    if not objets:
        return
    cur.execute(
        "SELECT nextval(pg_get_serial_sequence(%s, 'id')) FROM generate_series(1, %s)",
        (table, len(objets)),
    )
    for objet, (identifiant,) in zip(objets, cur.fetchall()):
        objet["id"] = identifiant


def copier(cur, table, colonnes, lignes):
    """Insère des lignes dans une table avec COPY ... FROM STDIN."""
    with cur.copy(f"COPY {table} ({', '.join(colonnes)}) FROM STDIN") as copie:
        for ligne in lignes:
            copie.write_row(ligne)


# Sous-requête qui désigne les comptes générés par ce script.
# « %% » vaut % une fois les paramètres psycopg traités, et reste équivalent à % dans LIKE sinon.
SOUS_REQUETE_GENERES = f"SELECT id FROM utilisateurs WHERE email LIKE '%%@{DOMAINE}'"


def supprimer_donnees_generees(cur):
    """Supprime les données générées, dans l'ordre imposé par les clés étrangères.

    Les références des autres données vers des comptes générés sont remises à NULL plutôt que supprimées.
    """
    g = SOUS_REQUETE_GENERES
    requetes = [
        f"DELETE FROM paiements WHERE utilisateur_id IN ({g})",
        f"DELETE FROM score_historique WHERE utilisateur_id IN ({g})",
        f"""DELETE FROM inscriptions WHERE utilisateur_id IN ({g})
            OR (type_offre = 'formation' AND offre_id IN (SELECT id FROM formations WHERE createur_id IN ({g})))
            OR (type_offre = 'atelier' AND offre_id IN (SELECT id FROM ateliers WHERE createur_id IN ({g})))
            OR (type_offre = 'evenement' AND offre_id IN (SELECT id FROM evenements WHERE createur_id IN ({g})))""",
        f"DELETE FROM depots WHERE utilisateur_id IN ({g})",
        f"UPDATE depots SET professionnel_recuperateur_id = NULL WHERE professionnel_recuperateur_id IN ({g})",
        f"DELETE FROM abonnements WHERE utilisateur_id IN ({g})",
        f"DELETE FROM annonces WHERE utilisateur_id IN ({g})",
        f"DELETE FROM formations WHERE createur_id IN ({g})",
        f"DELETE FROM ateliers WHERE createur_id IN ({g})",
        f"DELETE FROM evenements WHERE createur_id IN ({g})",
        f"UPDATE formations SET valide_par_id = NULL WHERE valide_par_id IN ({g})",
        f"UPDATE ateliers SET responsable_id = NULL WHERE responsable_id IN ({g})",
        f"UPDATE evenements SET valide_par_id = NULL WHERE valide_par_id IN ({g})",
        f"DELETE FROM utilisateurs WHERE id IN ({g})",
    ]
    for requete in requetes:
        cur.execute(requete)


def charger_referentiels(cur):
    """Lit les référentiels nécessaires et complète ceux qui manquent.

    Crée les matériaux s'il n'y en a aucun et deux conteneurs pour chaque site qui n'en a pas.

    Returns:
        tuple: rôles (code -> id), langue française (id ou None), matériaux (code -> id),
        conteneurs (site -> ids), prix Premium et codes de dépôt déjà utilisés.
    """
    cur.execute("SELECT code, id FROM roles")
    roles = dict(cur.fetchall())
    cur.execute("SELECT id FROM langues WHERE code = 'fr'")
    langue = cur.fetchone()
    cur.execute("SELECT count(*) FROM categories_materiaux")
    if cur.fetchone()[0] == 0:
        cur.execute("""INSERT INTO categories_materiaux (code, libelle) VALUES
            ('bois', 'Bois'), ('metal', 'Métal'), ('textile', 'Textile'), ('verre', 'Verre'), ('plastique', 'Plastique')""")
    cur.execute("SELECT code, id FROM categories_materiaux ORDER BY id")
    categories = {code: identifiant for code, identifiant in cur.fetchall() if code in OBJETS}
    if not categories:
        sys.exit("Aucune catégorie de matériaux connue (bois, metal, textile, verre, plastique) en base.")
    cur.execute("SELECT id, normaliser_site(site) FROM conteneurs ORDER BY id")
    conteneurs = {}
    for identifiant, site in cur.fetchall():
        conteneurs.setdefault(site, []).append(identifiant)
    for site in SITES:
        if site not in conteneurs:
            cur.execute("INSERT INTO conteneurs (site) VALUES (%s), (%s) RETURNING id", (site, site))
            conteneurs[site] = [r[0] for r in cur.fetchall()]
    conteneurs = {site: ids for site, ids in conteneurs.items() if site in SITES}
    cur.execute("SELECT prix_premium_mensuel FROM parametres_finances WHERE id = 1")
    ligne = cur.fetchone()
    prix_premium = argent(ligne[0]) if ligne else argent(20)
    cur.execute("SELECT code_ouverture FROM depots WHERE code_ouverture IS NOT NULL "
                "UNION SELECT code_barre FROM depots WHERE code_barre IS NOT NULL")
    codes = [r[0] for r in cur.fetchall()]
    return roles, (langue[0] if langue else None), categories, conteneurs, prix_premium, codes


def ecrire(cur, gen, roles, langue, categories):
    """Écrit en base tous les objets du générateur, avec COPY."""
    reserver_identifiants(cur, "utilisateurs", gen.utilisateurs)
    for type_offre in ("formation", "atelier", "evenement"):
        reserver_identifiants(cur, f"{type_offre}s", gen.offres[type_offre])
    reserver_identifiants(cur, "annonces", gen.annonces)
    reserver_identifiants(cur, "abonnements", gen.abonnements)

    copier(cur, "utilisateurs",
           ["id", "role_id", "nom", "prenom", "email", "mot_de_passe_hash", "statut", "langue_preferee_id",
            "upcycling_score", "tutoriel_vu", "abonnement", "date_creation"],
           ([u["id"], roles[u["role"]], u["nom"], u["prenom"], u["email"], HASH_MOT_DE_PASSE, u["statut"], langue,
             u["score"], True, u["abonnement"], u["date_creation"]] for u in gen.utilisateurs))
    copier(cur, "salaries", ["utilisateur_id", "est_responsable", "created_at"],
           ([s["id"], s["responsable"], s["date_creation"]] for s in gen.salaries))

    def creation_offre(o):
        """Date de création fictive d'une offre : 30 jours avant son début."""
        return o["date_debut"] - timedelta(days=30)

    copier(cur, "formations",
           ["id", "titre", "description", "date_debut", "date_fin", "lieu", "nb_places", "tarif", "statut",
            "createur_id", "valide_par_id", "created_at", "updated_at"],
           ([o["id"], o["titre"], gen.rng.choice(DESCRIPTIONS["formation"]), o["date_debut"], o["date_fin"], o["site"],
             o["nb_places"], o["tarif"], o["statut"], o["createur"]["id"], o["valideur"]["id"],
             creation_offre(o), creation_offre(o)] for o in gen.offres["formation"]))
    copier(cur, "ateliers",
           ["id", "titre", "description", "date_debut", "date_fin", "lieu", "statut", "createur_id",
            "responsable_id", "created_at", "updated_at"],
           ([o["id"], o["titre"], gen.rng.choice(DESCRIPTIONS["atelier"]), o["date_debut"], o["date_fin"], o["site"],
             o["statut"], o["createur"]["id"], o["valideur"]["id"], creation_offre(o), creation_offre(o)]
            for o in gen.offres["atelier"]))
    copier(cur, "evenements",
           ["id", "titre", "description", "date_debut", "date_fin", "lieu", "site", "statut", "createur_id",
            "valide_par_id", "created_at", "updated_at"],
           ([o["id"], o["titre"], gen.rng.choice(DESCRIPTIONS["evenement"]), o["date_debut"], o["date_fin"],
             gen.rng.choice(LIEUX_EVENEMENT), o["site"], o["statut"], o["createur"]["id"], o["valideur"]["id"],
             creation_offre(o), creation_offre(o)] for o in gen.offres["evenement"]))
    copier(cur, "annonces",
           ["id", "utilisateur_id", "titre", "description", "type", "prix", "categorie_id", "localisation", "statut",
            "date_creation"],
           ([a["id"], a["utilisateur"]["id"], a["titre"], gen.rng.choice(DESCRIPTIONS["annonce"]), a["type"],
             a["prix"], categories[a["categorie"]], a["localisation"], a["statut"], a["date_creation"]]
            for a in gen.annonces))
    copier(cur, "abonnements",
           ["id", "utilisateur_id", "montant_mensuel", "statut", "stripe_abonnement_id", "date_debut", "date_fin"],
           ([a["id"], a["utilisateur"]["id"], a["montant"], a["statut"], f"sub_gen_{a['id']}", a["date_debut"],
             a["date_fin"]] for a in gen.abonnements))
    copier(cur, "inscriptions",
           ["utilisateur_id", "type_offre", "offre_id", "date_inscription", "statut_paiement", "montant_paye"],
           ([i["utilisateur"]["id"], i["offre"]["type"], i["offre"]["id"], i["date"], i["statut_paiement"],
             i["montant"]] for i in gen.inscriptions))
    copier(cur, "depots",
           ["utilisateur_id", "conteneur_id", "description_objet", "code_ouverture", "code_barre", "statut",
            "professionnel_recuperateur_id", "date_demande", "date_validation", "date_recuperation",
            "categorie_id", "poids_kg", "poids_estime"],
           ([d["utilisateur"]["id"], d["conteneur"], d["description"], d["code_ouverture"], d["code_barre"],
             d["statut"], d["recuperateur"]["id"] if d["recuperateur"] else None, d["date_demande"],
             d["date_validation"], d["date_recuperation"],
             categories.get(MATERIAU_OBJET.get(d["description"])), POIDS_OBJETS.get(d["description"]), True]
            for d in gen.depots))
    copier(cur, "paiements",
           ["utilisateur_id", "source", "reference_id", "montant", "taux_commission", "montant_commission", "statut",
            "stripe_id", "date_paiement"],
           ([p["utilisateur"]["id"], p["source"], p["reference"]["id"], p["montant"], p["taux"], p["commission"],
             p["statut"], p["stripe_id"], p["date"]] for p in gen.paiements))
    copier(cur, "score_historique", ["utilisateur_id", "delta", "motif", "date"],
           ([s["utilisateur"]["id"], s["delta"], s["motif"], s["date"]] for s in gen.scores))


def afficher_resume(cur):
    """Affiche le nombre d'utilisateurs et de demandes générés, et d'acteurs vus par le modèle."""
    cur.execute(f"""SELECT r.code, count(*) FROM utilisateurs u JOIN roles r ON r.id = u.role_id
                    WHERE u.id IN ({SOUS_REQUETE_GENERES}) GROUP BY r.code ORDER BY r.code""")
    print("Utilisateurs générés :", ", ".join(f"{code} {nb}" for code, nb in cur.fetchall()))
    cur.execute(f"""SELECT type_demande, count(*) FROM vue_demandes_acteurs
                    WHERE utilisateur_id IN ({SOUS_REQUETE_GENERES}) GROUP BY 1 ORDER BY 1""")
    print("Demandes générées :", ", ".join(f"{t} {nb}" for t, nb in cur.fetchall()))
    cur.execute("SELECT count(*) FROM vue_variables_acteurs")
    print("Acteurs dans vue_variables_acteurs :", cur.fetchone()[0])


def lire_arguments():
    """Lit les options de la ligne de commande."""
    parser = argparse.ArgumentParser(description="Génère des acteurs et leur historique pour le bloc Sciences.")
    parser.add_argument("--acteurs", type=int, default=600, help="nombre d'acteurs à générer (défaut : 600)")
    parser.add_argument("--graine", type=int, default=42, help="graine du générateur aléatoire (défaut : 42)")
    parser.add_argument("--date-reference", type=date.fromisoformat, default=date.today(),
                        help="date de fin de l'historique, AAAA-MM-JJ (défaut : aujourd'hui)")
    parser.add_argument("--reinitialiser", action="store_true",
                        help="supprime d'abord les données déjà générées par ce script")
    parser.add_argument("--charges-seulement", action="store_true",
                        help="ne (re)génère que les charges de la plateforme, sans toucher au reste")
    return parser.parse_args()


def main():
    """Point d'entrée : vérifie la base, génère puis écrit les données dans une seule transaction."""
    args = lire_arguments()
    reference = datetime.combine(args.date_reference, time())
    with psycopg.connect(**parametres_connexion()) as connexion, connexion.cursor() as cur:
        cur.execute("SELECT to_regclass('vue_variables_acteurs') IS NOT NULL AND to_regclass('paiements') IS NOT NULL")
        if not cur.fetchone()[0]:
            sys.exit("La base n'a pas toutes les migrations (il faut au moins 022_reporting.sql).\n"
                     "Appliquez-les depuis la racine du projet : docker compose exec postgres sh /db/migrer.sh")
        if args.charges_seulement:
            print("Charges générées :", ecrire_charges(cur, args.graine, reference))
            return
        cur.execute(f"SELECT count(*) FROM ({SOUS_REQUETE_GENERES}) g")
        if cur.fetchone()[0] > 0:
            if not args.reinitialiser:
                sys.exit("Des données générées existent déjà : relancez avec --reinitialiser pour les remplacer.")
            supprimer_donnees_generees(cur)
        roles, langue, categories, conteneurs, prix_premium, codes = charger_referentiels(cur)
        gen = Generateur(random.Random(args.graine), reference, args.acteurs, categories, conteneurs,
                         prix_premium, codes)
        gen.generer()
        ecrire(cur, gen, roles, langue, categories)
        print("Charges générées :", ecrire_charges(cur, args.graine, reference))
        afficher_resume(cur)
    print("Terminé.")


if __name__ == "__main__":
    main()
