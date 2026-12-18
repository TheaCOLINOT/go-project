# Comptes et utilisateurs

## Base existante

Sur une base créée avant cette version, appliquer une seule fois la migration
007 avant de démarrer l'API. Les commandes et comptes existants sont conservés.

```powershell
docker compose exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f /docker-entrypoint-initdb.d/007_user_soft_delete.sql'
```

Une base neuve reçoit automatiquement toutes les migrations. Le lancement de
l'API, de PostgreSQL et de Mailpit est décrit dans [Produits et panier](produits-panier.md).

## Interface client

```powershell
go run ./cmd/client
```

Sans `API_TOKEN`, l'accueil propose la connexion, l'inscription, la confirmation,
le renvoi du code, « Mot de passe oublié » et la réinitialisation avec un code.
Les flèches sélectionnent une action, Entrée valide, Échap revient et Ctrl+C quitte.
Les mots de passe sont masqués et doivent contenir entre 8 et 256 octets.

Parcours de vérification :

1. Choisir « Créer un compte », saisir une adresse et deux fois le mot de passe.
2. Ouvrir [Mailpit](http://127.0.0.1:8025), récupérer le code et confirmer le compte
   sur l'écran proposé. Un compte non confirmé ne peut pas se connecter.
3. Pour vérifier le renvoi, inscrire un autre compte, revenir avec Échap et
   choisir « Renvoyer le code de confirmation ». Utiliser le dernier code reçu.
4. Depuis l'accueil, choisir « Mot de passe oublié », saisir l'adresse, puis le
   code reçu et deux fois un nouveau mot de passe. Se connecter avec ce dernier.
5. Depuis le catalogue, `l` révoque la session et revient à l'accueil. Les données
   de l'ancien compte sont effacées avant la prochaine connexion.

Les codes expirent après 15 minutes. Un code utilisé ne peut pas être réutilisé.
Les formulaires réutilisent les routes d'authentification existantes ; les codes
restent envoyés par e-mail, sans être affichés dans le terminal.

## Administration

```powershell
go run ./cmd/admin
```

Se connecter avec un compte administrateur, puis appuyer sur `u` dans le catalogue.
La liste affiche l'adresse, le rôle et la confirmation de chaque compte. Sélectionner
un utilisateur pour consulter ses identifiants et choisir une action.

- « Créer un utilisateur » demande l'adresse, un mot de passe initial, le rôle
  et l'état de confirmation. Un compte créé non confirmé peut ensuite demander
  un code depuis l'accueil client ou être confirmé manuellement.
- « Modifier » change l'adresse, le rôle et la confirmation.
- « Confirmer le compte » le confirme sans code.
- « Supprimer le compte » demande une confirmation, désactivée par défaut.
  Les identifiants de connexion sont anonymisés, les jetons et le panier supprimés.
  Les commandes, leurs lignes et leurs références à l'utilisateur sont conservées.

Une modification révoque les jetons de l'utilisateur concerné, y compris ses codes
en attente. Après modification de son propre compte, l'administrateur doit se
reconnecter. Il ne peut pas supprimer son propre compte ni retirer ses propres droits
ou sa confirmation. Le dernier administrateur confirmé est protégé.

Pour vérifier l'ensemble, créer un client, consulter sa fiche, modifier son adresse,
le confirmer, puis le supprimer après lui avoir fait passer une commande. Vérifier
que le compte disparaît de la liste et que la commande reste consultable depuis
l'administration des commandes (`o`).

## Routes administrateur

Toutes ces routes exigent un jeton Bearer administrateur. Les réponses utilisateur
n'incluent ni mot de passe ni hachage.

| Méthode | Route | Corps / résultat |
| --- | --- | --- |
| GET | `/api/admin/users?role=customer` | Liste ; filtre `role` facultatif |
| GET | `/api/admin/users/{id}` | Fiche utilisateur |
| POST | `/api/admin/users` | `email`, `password`, `role` (défaut `customer`), `is_confirmed` (défaut `false`) ; réponse 201 |
| PATCH | `/api/admin/users/{id}` | Au moins un champ : `email`, `role`, `is_confirmed` |
| POST | `/api/admin/users/{id}/confirm` | Aucun corps requis |
| DELETE | `/api/admin/users/{id}` | Suppression du compte ; réponse 204 |

`{id}` est l'UUID technique. Les erreurs renvoient 400 pour une saisie invalide,
401 sans session valide, 403 sans droits administrateur, 404 si le compte est absent
et 409 pour une adresse déjà utilisée ou un compte protégé.

## SSH

Après lancement de `go run ./cmd/ssh-client` et configuration de la clé d'hôte
comme décrit dans [Produits et panier](produits-panier.md#accès-client-par-ssh) :

```powershell
ssh -t -p 2222 boutique@localhost
```

Le nom réservé `boutique` ouvre uniquement l'accueil public, via l'authentification
SSH interactive sans mot de passe. Il ne crée aucune session API. L'inscription,
la confirmation et la récupération du mot de passe sont disponibles avant connexion.
La connexion dans l'interface crée ensuite une session API propre au terminal,
révoquée à sa fermeture. `l` permet de changer de compte.

La connexion SSH directe avec l'e-mail et le mot de passe d'un compte confirmé
reste disponible. Dans ce mode, changer de compte nécessite une nouvelle connexion SSH.
L'accès administrateur conserve sa clé autorisée et sa connexion API ; le menu `u`
offre les mêmes opérations qu'en local. Voir [Commandes et paiement](commandes.md#accès-ssh-client-et-administrateur).
Aucun de ces accès n'expose de shell système.

## Tests

```powershell
go test ./...
go build ./...
```

Les tests d'interface simulent les touches des parcours client et administrateur.
Les tests SSH vérifient les écrans publics, la récupération avant connexion,
la séparation des sessions et le redimensionnement. Les tests PostgreSQL exigent
`TEST_DATABASE_URL` et utilisent chacun un schéma temporaire ; voir la procédure
de base isolée dans [Produits et panier](produits-panier.md).
