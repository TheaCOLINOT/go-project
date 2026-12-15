# go-project

Squelette d'une application e-commerce en Go, organisé selon les couches
domain, application, infrastructure et delivery. Les fichiers de structure
ne contiennent pas encore la logique métier.

Les conventions de code et d'architecture sont décrites dans
[CONVENTIONS.md](CONVENTIONS.md).

## Base de données

La base PostgreSQL et son schéma sont initialisés avec Docker Compose. Copiez
`.env.example` vers `.env`, puis démarrez le service :

```sh
docker compose up -d db
```

Les scripts `migrations/001` à `migrations/005` sont exécutés dans l'ordre
lors de la première création du volume `postgres_data`. Si vous modifiez les
migrations après cette initialisation, elles ne sont pas rejouées
automatiquement : utilisez un outil de migration ou une base/volume neuf.
Les identifiants de développement sont configurables dans `.env`.

Les codes de confirmation sont envoyés par SMTP. Configurez au minimum
`SMTP_HOST`, `SMTP_PORT` et `SMTP_FROM` dans `.env`; `SMTP_USERNAME` et
`SMTP_PASSWORD` sont optionnels. Sans serveur SMTP local, utilisez un serveur
de développement compatible (par exemple Mailpit ou MailHog) sur le port 1025.

Le serveur lit également les variables `POSTGRES_HOST`, `POSTGRES_PORT`,
`POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` et `POSTGRES_SSLMODE`.
Il démarre le serveur HTTP sur `HTTP_ADDR` (par défaut `:8080`) et expose
`GET /health` ainsi que les routes d'authentification ci-dessous. Après avoir
démarré la base, lancez `go run ./cmd/server` puis ouvrez
`http://localhost:8080/health`. Les valeurs par défaut de PostgreSQL
correspondent à la configuration locale Docker Compose ; remplacez le mot de
passe de développement hors environnement local.

### Authentification et utilisateurs

- `POST /api/auth/register` — crée un compte client (`email`, `password`).
- `POST /api/auth/login` — vérifie les identifiants et la confirmation du
  compte, puis renvoie un jeton Bearer valable 24 heures. Un compte non
  confirmé reçoit une réponse `403` (`account is not confirmed`) et aucun
  jeton ; confirmez-le avec `/api/auth/confirm` avant de vous connecter.
- `POST /api/auth/confirm` — confirme un compte avec son adresse e-mail et le
  code à 6 chiffres envoyé lors de l'inscription.
- Les codes de confirmation et de réinitialisation expirent au bout de
  15 minutes. Un code utilisé ou expiré ne peut plus être accepté.
- `POST /api/auth/resend-confirmation` — génère un nouveau code de confirmation
  pour un compte non confirmé.
- `POST /api/auth/forgot-password` — demande un code à 6 chiffres valable
  15 minutes pour réinitialiser le mot de passe. Renvoie toujours `204 No
  Content` pour une adresse valide, qu'un compte existe ou non.
- `POST /api/auth/reset-password` — remplace le mot de passe avec l'e-mail, le
  code de réinitialisation et le nouveau mot de passe.
- `GET /api/users/me` — renvoie le profil authentifié.
- `POST /api/auth/logout` — révoque le jeton Bearer utilisé.

Exemple :

```sh
curl -X POST http://localhost:8080/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"correct-horse-battery"}'
```

La connexion s'effectue avec les mêmes champs JSON :

```sh
curl -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"correct-horse-battery"}'
```

Le jeton `access_token` renvoyé par la connexion s'envoie dans l'en-tête
`Authorization: Bearer <jeton>` pour consulter le profil ou se déconnecter.
Une adresse e-mail valide et un mot de passe de 8 à 256 octets sont requis.
Les mots de passe sont stockés sous forme de hachages PBKDF2-SHA256 salés et
les jetons ne sont stockés qu'avec leur empreinte. Les réponses utilisateur
n'exposent jamais le hachage du mot de passe.

Arrêter le service sans supprimer les données :

```sh
docker compose down
```

## Prérequis

- Go 1.27 ou supérieur
- Docker Compose

## Lancer le point d'entrée historique

```sh
go run .
```

## Vérifier et compiler le projet

```sh
go test ./...
go build ./...
```

Le serveur s'exécute depuis `cmd/server` :

```sh
go run ./cmd/server
```

Les autres exécutables sont disponibles dans `cmd/client`, `cmd/admin`,
`cmd/ssh-client` et `cmd/ssh-admin`.
