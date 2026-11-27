const STATUTS_ANNONCE = ["en_ligne", "reservee", "cedee"];

const TYPES_OFFRE = ["formation", "atelier", "evenement"];

const ETAPES_DEPOT = ["demande", "validee", "deposee", "recuperee"];

const FILTRES_STATUT = [
    { nom: "commun.tous", valeur: "tous" },
    { nom: "statut.brouillon", valeur: "brouillon" },
    { nom: "statut.en_attente", valeur: "en_attente" },
    { nom: "statut.publie", valeur: "publie" },
    { nom: "statut.refuse", valeur: "refuse" },
    { nom: "statut.annule", valeur: "annule" },
    { nom: "statut.termine", valeur: "termine" },
];

function formaterDate(date) {
    return new Date(date).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
}

function formaterDateHeure(date) {
    return new Date(date).toLocaleString(langueCourante(), {
        weekday: "long", day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit",
    });
}

function formaterPrix(prix) {
    if (!prix) {
        return t("commun.gratuit");
    }
    return prix.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
}

function formaterStatut(statut) {
    return t("statut." + statut);
}

async function messageErreur(reponse) {
    const resultat = await reponse.json();
    return resultat.erreur || t("commun.erreur");
}

function versChampDate(dateAPI) {
    if (!dateAPI) {
        return "";
    }
    const date = new Date(dateAPI);
    const decalage = date.getTimezoneOffset() * 60000;
    return new Date(date - decalage).toISOString().slice(0, 16);
}

function versDateAPI(valeurChamp) {
    if (!valeurChamp) {
        return null;
    }
    return new Date(valeurChamp).toISOString();
}

// Achat d'une formation payante ou d'un objet : crée la commande puis envoie vers la page de paiement
// (page de démonstration aujourd'hui, Stripe Checkout une fois branché). Renvoie un message d'erreur sinon.
// « details » complète la commande (campagne publicitaire : cible_type, cible_id, montant).
async function demarrerAchat(type, referenceId, details = {}) {
    try {
        const reponse = await appelerApi("/commandes", {
            method: "POST",
            body: JSON.stringify({ type, reference_id: referenceId, ...details }),
        });
        if (!reponse.ok) {
            return await messageErreur(reponse);
        }
        window.location.href = (await reponse.json()).url_paiement;
        return "";
    } catch (erreur) {
        return t("commun.serveur_injoignable");
    }
}

// Photos envoyées (projets, annonces) : réduites dans le navigateur (1 600 px au plus, en JPEG) avant l'envoi.
// L'envoi est plus rapide, et les informations cachées de la photo (position GPS, appareil) ne sont pas transmises.
const COTE_MAX_PHOTO = 1600;

async function reduirePhoto(fichier) {
    const image = await createImageBitmap(fichier);
    const echelle = Math.min(1, COTE_MAX_PHOTO / Math.max(image.width, image.height));
    const toile = document.createElement("canvas");
    toile.width = Math.round(image.width * echelle);
    toile.height = Math.round(image.height * echelle);
    const contexte = toile.getContext("2d");
    contexte.fillStyle = "#fff"; // fond blanc pour les PNG transparents
    contexte.fillRect(0, 0, toile.width, toile.height);
    contexte.drawImage(image, 0, 0, toile.width, toile.height);
    image.close();
    return new Promise((resolu, rejete) => {
        toile.toBlob((blob) => (blob ? resolu(blob) : rejete(new Error())), "image/jpeg", 0.85);
    });
}

// Photo d'un élément pas encore public : téléchargée avec le jeton (une balise <img> ne peut pas l'envoyer),
// puis affichée depuis la mémoire du navigateur. « urls » est un objet réactif de la page (id → adresse).
function chargerPhotosPrivees(chemin, ids, urls) {
    for (const id of ids) {
        if (!id || urls[id] !== undefined) {
            continue;
        }
        urls[id] = "";
        appelerApi(`${chemin}/${id}`)
            .then((reponse) => (reponse.ok ? reponse.blob() : null))
            .then((blob) => {
                if (blob) {
                    urls[id] = URL.createObjectURL(blob);
                }
            })
            .catch(() => {});
    }
}

// Envoi de fichiers : pas d'en-tête JSON, le navigateur prépare lui-même le formulaire multipart
async function envoyerFormulaire(chemin, formulaire) {
    return fetch(API_BASE_URL + chemin, {
        method: "POST",
        headers: { Authorization: localStorage.getItem("token") },
        body: formulaire,
    });
}
