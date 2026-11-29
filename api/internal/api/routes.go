// Package api contient le serveur HTTP d'UpcycleConnect : les routes de l'API REST
// et les fonctions qui les traitent, regroupées par fonctionnalité (un fichier par domaine :
// annonces, forums, projets, commandes…).
//
// Toutes les routes répondent en JSON, sauf les photos et les documents PDF.
// Les droits ne sont pas vérifiés au niveau des routes : chaque fonction contrôle
// elle-même le jeton de connexion et le rôle de l'utilisateur au début de son traitement.
package api

import "net/http"

// Routes renvoie l'aiguilleur de l'API : chaque route associe une méthode HTTP
// et un chemin à la méthode du [Serveur] qui la traite.
//
// Les paramètres entre accolades ({id}, {type}…) se lisent avec [http.Request.PathValue].
// Quand deux routes peuvent correspondre au même chemin, la plus précise l'emporte,
// quel que soit l'ordre de déclaration.
func (s *Serveur) Routes() http.Handler {
	mux := http.NewServeMux()

	// Santé, accueil public, inscription, connexion et compte de l'utilisateur connecté
	mux.HandleFunc("GET /api/sante", s.gererSante)
	mux.HandleFunc("GET /api/accueil", s.gererAccueil)
	mux.HandleFunc("POST /api/comptes", s.gererCreationCompte)
	mux.HandleFunc("POST /api/login", s.gererLogin)
	mux.HandleFunc("POST /api/logout", s.gererLogout)
	mux.HandleFunc("GET /api/moi", s.gererMonCompte)
	mux.HandleFunc("PUT /api/moi", s.gererModificationMonCompte)
	mux.HandleFunc("PUT /api/moi/tutoriel", s.gererTutorielVu)
	mux.HandleFunc("PUT /api/moi/mot-de-passe", s.gererChangementMotDePasse)
	mux.HandleFunc("PUT /api/moi/langue", s.gererChangementLanguePreferee)
	mux.HandleFunc("GET /api/moi/dashboard", s.gererDashboard)
	mux.HandleFunc("GET /api/moi/notifications", s.gererMesNotifications)
	mux.HandleFunc("PUT /api/moi/notifications/lues", s.gererToutesNotificationsLues)
	mux.HandleFunc("POST /api/moi/notifications/test", s.gererNotificationTest)
	mux.HandleFunc("PUT /api/moi/notifications/{id}/lue", s.gererNotificationLue)
	mux.HandleFunc("GET /api/moi/paiements", s.gererMesPaiements)
	mux.HandleFunc("GET /api/a-la-une", s.gererALaUne)

	// Espace professionnel
	mux.HandleFunc("PUT /api/pro/entreprise", s.gererModificationEntreprise)
	mux.HandleFunc("GET /api/pro/abonnement", s.gererMonAbonnement)
	mux.HandleFunc("POST /api/pro/abonnement/resilier", s.gererResiliationAbonnement)
	mux.HandleFunc("GET /api/pro/campagnes", s.gererMesCampagnes)
	mux.HandleFunc("POST /api/pro/campagnes/{id}/arreter", s.gererArretCampagne)
	mux.HandleFunc("GET /api/pro/statistiques", s.gererStatistiquesPro)
	mux.HandleFunc("GET /api/pro/alertes", s.gererMesAlertes)
	mux.HandleFunc("POST /api/pro/alertes", s.gererCreationAlerte)
	mux.HandleFunc("DELETE /api/pro/alertes/{id}", s.gererSuppressionAlerte)
	mux.HandleFunc("GET /api/pro/depots/code-barre/{code}", s.gererRechercheCodeBarre)

	// Annonces (dons et ventes), photos, réservation des dons et modération
	mux.HandleFunc("GET /api/annonces", s.gererListeAnnonces)
	mux.HandleFunc("GET /api/annonces/{id}", s.gererDetailAnnonce)
	mux.HandleFunc("GET /api/annonces/photos/{id}", s.gererPhotoAnnonce)
	mux.HandleFunc("POST /api/annonces/{id}/photos", s.gererAjoutPhotosAnnonce)
	mux.HandleFunc("DELETE /api/annonces/{id}/photos/{photo}", s.gererSuppressionPhotoAnnonce)
	mux.HandleFunc("POST /api/annonces/{id}/reserver", s.gererReservationDon)
	mux.HandleFunc("DELETE /api/annonces/{id}/reservation", s.gererAnnulationReservationDon)
	mux.HandleFunc("POST /api/annonces", s.gererCreationAnnonce)
	mux.HandleFunc("PUT /api/annonces/{id}", s.gererModificationAnnonce)
	mux.HandleFunc("DELETE /api/annonces/{id}", s.gererSuppressionAnnonce)
	mux.HandleFunc("GET /api/admin/annonces", s.gererModerationAnnonces)
	mux.HandleFunc("POST /api/annonces/{id}/valider", s.gererValidationAnnonce)
	mux.HandleFunc("POST /api/annonces/{id}/refuser", s.gererRefusAnnonce)

	// Dépôts d'objets en conteneur
	mux.HandleFunc("POST /api/depots", s.gererCreationDepot)
	mux.HandleFunc("GET /api/moi/depots", s.gererMesDepots)
	mux.HandleFunc("GET /api/depots", s.gererListeDepots)
	mux.HandleFunc("GET /api/depots/{id}", s.gererDetailDepot)
	mux.HandleFunc("PUT /api/depots/{id}/statut", s.gererChangementStatutDepot)

	// Référentiels : catégories, conteneurs et langues
	mux.HandleFunc("GET /api/categories", s.gererListeCategories)
	mux.HandleFunc("GET /api/admin/categories/prestations", s.gererListeCategoriesPrestations)
	mux.HandleFunc("POST /api/admin/categories/prestations", s.gererCreationCategoriePrestation)
	mux.HandleFunc("PUT /api/admin/categories/prestations/{id}", s.gererModificationCategoriePrestation)
	mux.HandleFunc("POST /api/admin/categories/materiaux", s.gererCreationCategorieMateriau)
	mux.HandleFunc("PUT /api/admin/categories/materiaux/{id}", s.gererModificationCategorieMateriau)
	mux.HandleFunc("PUT /api/admin/categories/materiaux/{id}/impact", s.gererModificationImpactMateriau)
	mux.HandleFunc("GET /api/conteneurs", s.gererListeConteneurs)
	mux.HandleFunc("GET /api/admin/conteneurs", s.gererListeConteneursAdmin)
	mux.HandleFunc("POST /api/admin/conteneurs", s.gererCreationConteneur)
	mux.HandleFunc("PUT /api/admin/conteneurs/{id}/statut", s.gererChangementStatutConteneur)
	mux.HandleFunc("GET /api/admin/conteneurs/{id}/historique", s.gererHistoriqueConteneur)
	mux.HandleFunc("GET /api/langues", s.gererListeLangues)
	mux.HandleFunc("GET /api/admin/langues", s.gererListeLanguesAdmin)
	mux.HandleFunc("POST /api/admin/langues", s.gererCreationLangue)
	mux.HandleFunc("PUT /api/admin/langues/{id}", s.gererModificationLangue)
	mux.HandleFunc("PUT /api/admin/langues/{id}/traduction", s.gererImportTraduction)
	mux.HandleFunc("DELETE /api/admin/langues/{id}", s.gererSuppressionLangue)

	// Conseils
	mux.HandleFunc("GET /api/conseils", s.gererListeConseils)
	mux.HandleFunc("GET /api/conseils/{id}", s.gererDetailConseil)
	mux.HandleFunc("POST /api/conseils", s.gererCreationConseil)
	mux.HandleFunc("PUT /api/conseils/{id}", s.gererModificationConseil)

	// Catalogue, inscriptions et paiement (commandes et webhook Stripe)
	mux.HandleFunc("GET /api/catalogue", s.gererCatalogue)
	mux.HandleFunc("POST /api/inscriptions", s.gererCreationInscription)
	mux.HandleFunc("POST /api/commandes", s.gererCreationCommande)
	mux.HandleFunc("GET /api/commandes/{id}", s.gererDetailCommande)
	mux.HandleFunc("POST /api/commandes/{id}/payer", s.gererReprisePaiement)
	mux.HandleFunc("POST /api/commandes/{id}/annuler", s.gererAnnulationCommande)
	mux.HandleFunc("POST /api/stripe/webhook", s.gererWebhookStripe)

	// Score et planning de l'utilisateur
	mux.HandleFunc("GET /api/moi/score", s.gererMonScore)
	mux.HandleFunc("GET /api/moi/score/historique", s.gererMonScoreHistorique)
	mux.HandleFunc("GET /api/score/bareme", s.gererBaremeScore)
	mux.HandleFunc("GET /api/moi/planning", s.gererMonPlanning)

	// Projets d'upcycling
	mux.HandleFunc("GET /api/projets", s.gererGalerieProjets)
	mux.HandleFunc("POST /api/projets", s.gererCreationProjet)
	mux.HandleFunc("GET /api/projets/photos/{id}", s.gererPhotoProjet)
	mux.HandleFunc("GET /api/moi/projets", s.gererMesProjets)
	mux.HandleFunc("GET /api/projets/{id}", s.gererDetailProjet)
	mux.HandleFunc("PUT /api/projets/{id}", s.gererModificationProjet)
	mux.HandleFunc("DELETE /api/projets/{id}", s.gererSuppressionProjet)
	mux.HandleFunc("POST /api/projets/{id}/etapes", s.gererCreationEtape)
	mux.HandleFunc("DELETE /api/projets/{id}/etapes/{etape}", s.gererSuppressionEtape)

	// Forum et modération
	mux.HandleFunc("GET /api/forums/categories", s.gererIndexForum)
	mux.HandleFunc("GET /api/forums/sujets", s.gererListeSujetsForum)
	mux.HandleFunc("POST /api/forums/sujets", s.gererCreationSujetForum)
	mux.HandleFunc("GET /api/forums/sujets/{id}", s.gererDetailSujetForum)
	mux.HandleFunc("POST /api/forums/sujets/{id}/messages", s.gererReponseSujet)
	mux.HandleFunc("POST /api/forums/messages/{id}/signalement", s.gererSignalementMessage)
	mux.HandleFunc("PUT /api/forums/messages/{id}/statut", s.gererStatutMessage)
	mux.HandleFunc("PUT /api/forums/sujets/{id}/statut", s.gererStatutSujet)
	mux.HandleFunc("PUT /api/forums/sujets/{id}/epingle", s.gererEpingleSujet)
	mux.HandleFunc("GET /api/moderation/signalements", s.gererListeSignalements)
	mux.HandleFunc("PUT /api/moderation/signalements/{id}", s.gererDecisionSignalement)
	mux.HandleFunc("GET /api/moderation/sujets", s.gererListeSujetsModeration)

	// Gestion des utilisateurs (administration)
	mux.HandleFunc("GET /api/utilisateurs", s.gererListeUtilisateurs)
	mux.HandleFunc("POST /api/utilisateurs", s.gererCreationUtilisateur)
	mux.HandleFunc("GET /api/utilisateurs/{id}", s.gererDetailUtilisateur)
	mux.HandleFunc("PUT /api/utilisateurs/{id}", s.gererModificationUtilisateur)
	mux.HandleFunc("DELETE /api/utilisateurs/{id}", s.gererSuppressionUtilisateur)
	mux.HandleFunc("PUT /api/utilisateurs/{id}/statut", s.gererChangementStatutUtilisateur)
	mux.HandleFunc("PUT /api/utilisateurs/{id}/responsable", s.gererChangementResponsable)
	mux.HandleFunc("PUT /api/utilisateurs/{id}/mot-de-passe", s.gererReinitialisationMotDePasse)

	// Offres : prestations, événements et ateliers
	mux.HandleFunc("GET /api/prestations", s.gererListePrestations)
	mux.HandleFunc("POST /api/prestations", s.gererCreationPrestation)
	mux.HandleFunc("PUT /api/prestations/{id}", s.gererModificationPrestation)
	mux.HandleFunc("DELETE /api/prestations/{id}", s.gererSuppressionPrestation)
	mux.HandleFunc("GET /api/prestations/{id}/pdf", s.gererPDFPrestation)

	mux.HandleFunc("GET /api/evenements", s.gererListeEvenements)
	mux.HandleFunc("GET /api/evenements/{id}", s.gererDetailEvenement)
	mux.HandleFunc("POST /api/evenements", s.gererCreationEvenement)
	mux.HandleFunc("PUT /api/evenements/{id}", s.gererModificationEvenement)
	mux.HandleFunc("DELETE /api/evenements/{id}", s.gererSuppressionEvenement)
	mux.HandleFunc("POST /api/evenements/{id}/valider", s.gererValidationEvenement)

	mux.HandleFunc("GET /api/ateliers", s.gererListeAteliers)
	mux.HandleFunc("GET /api/ateliers/{id}", s.gererDetailAtelier)
	mux.HandleFunc("POST /api/ateliers", s.gererCreationAtelier)
	mux.HandleFunc("PUT /api/ateliers/{id}", s.gererModificationAtelier)
	mux.HandleFunc("DELETE /api/ateliers/{id}", s.gererSuppressionAtelier)
	mux.HandleFunc("POST /api/ateliers/{id}/valider", s.gererValidationAtelier)

	// Validation des offres et plannings des salariés
	mux.HandleFunc("GET /api/admin/validations", s.gererListeValidations)
	mux.HandleFunc("PUT /api/validations/{type}/{id}", s.gererDecisionOffre)

	mux.HandleFunc("GET /api/salaries/planning", s.gererPlanningSalarie)
	mux.HandleFunc("GET /api/admin/plannings", s.gererPlanningsAdmin)
	mux.HandleFunc("GET /api/salaries/conseils", s.gererMesConseils)

	// Pilotage : tableau de bord, finances, reporting et prédictions
	mux.HandleFunc("GET /api/admin/tableau-de-bord", s.gererTableauDeBordAdmin)
	mux.HandleFunc("GET /api/admin/finances/resume", s.gererResumeFinances)
	mux.HandleFunc("GET /api/admin/finances/paiements", s.gererListePaiements)
	mux.HandleFunc("GET /api/admin/finances/parametres", s.gererParametresFinances)
	mux.HandleFunc("PUT /api/admin/finances/parametres", s.gererModificationParametresFinances)
	mux.HandleFunc("GET /api/admin/finances/abonnements", s.gererListeAbonnementsAdmin)
	mux.HandleFunc("GET /api/admin/finances/campagnes", s.gererListeCampagnesAdmin)
	mux.HandleFunc("GET /api/admin/finances/charges", s.gererListeCharges)
	mux.HandleFunc("POST /api/admin/finances/charges", s.gererCreationCharge)
	mux.HandleFunc("DELETE /api/admin/finances/charges/{id}", s.gererSuppressionCharge)

	mux.HandleFunc("GET /api/admin/reporting/acteurs", s.gererReportingActeurs)
	mux.HandleFunc("GET /api/admin/reporting/prestations", s.gererReportingPrestations)
	mux.HandleFunc("GET /api/admin/predictions", s.gererListePredictions)
	mux.HandleFunc("GET /api/admin/predictions/{id}", s.gererPredictionActeur)

	// Documents PDF
	mux.HandleFunc("POST /api/documents/offres/{type}/{id}", s.gererCreationFicheOffrePDF)
	mux.HandleFunc("POST /api/inscriptions/{id}/attestation", s.gererCreationAttestationPDF)
	mux.HandleFunc("POST /api/admin/documents", s.gererCreationDocumentAdministratif)
	mux.HandleFunc("GET /api/admin/documents", s.gererListeDocumentsAdmin)
	mux.HandleFunc("POST /api/admin/documents/rattrapage", s.gererRattrapageDocuments)
	mux.HandleFunc("GET /api/admin/codes", s.gererListeCodesDepot)

	mux.HandleFunc("GET /api/moi/documents", s.gererMesDocuments)
	mux.HandleFunc("GET /api/documents/{id}/pdf", s.gererTelechargementDocument)

	// Formations
	mux.HandleFunc("GET /api/formations", s.gererListeFormations)
	mux.HandleFunc("GET /api/formations/{id}", s.gererDetailFormation)
	mux.HandleFunc("POST /api/formations", s.gererCreationFormation)
	mux.HandleFunc("PUT /api/formations/{id}", s.gererModificationFormation)
	mux.HandleFunc("DELETE /api/formations/{id}", s.gererSuppressionFormation)
	mux.HandleFunc("POST /api/formations/{id}/valider", s.gererValidationFormation)

	// Notifications
	mux.HandleFunc("POST /api/notifications", s.gererEnvoiNotification)
	mux.HandleFunc("GET /api/admin/notifications", s.gererHistoriqueNotifications)
	mux.HandleFunc("POST /api/admin/notifications", s.gererEnvoiNotificationAdmin)
	mux.HandleFunc("GET /api/admin/notifications/destinataires", s.gererApercuDestinataires)

	return mux
}
