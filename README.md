# Plateforme de fiches pedagogiques (MVP)

Marketplace algerienne de sequences d'anglais. Les maitres publient et vendent
leurs fiches, les professeurs les achetent puis les telechargent. Backend Go en
bibliotheque standard seule, frontend React avec Vite et TypeScript, interface
en francais, un seul serveur sur le port 8080 pour l'API et le SPA.

## Lancer le projet

Depuis la racine du projet, pour la demonstration locale:

    go build ./...
    SIMULATE_PAYMENTS=true SEED_DEMO=true go run ./cmd/server

Les deux drapeaux sont explicites et obligatoires pour la demo:

- `SIMULATE_PAYMENTS=true` active le paiement simule (aucune cle Chargily requise).
- `SEED_DEMO=true` insere les comptes et les fiches de demonstration au premier demarrage.

Sans cle `CHARGILY_SECRET_KEY` et sans `SIMULATE_PAYMENTS=true`, le serveur refuse
de demarrer avec un message clair. En production, definir `CHARGILY_SECRET_KEY`
et ne jamais definir `SIMULATE_PAYMENTS` ni `SEED_DEMO`.

Le serveur sert automatiquement le dossier web/dist. Pour reconstruire
l'interface apres une modification du frontend, lancer la commande de build du
dossier web, puis recharger la page. Si web/dist est absent, l'API repond 503
avec le message de construction au lieu d'une page blanche.

## Variables d'environnement

| Variable | Role |
| --- | --- |
| PORT | Port HTTP, 8080 par defaut |
| DATA_DIR | Dossier de la base JSON, des televersements et du secret JWT, ./data par defaut, cree en 0700 |
| JWT_SECRET | Signature des jetons. Genere et stocke dans DATA_DIR si absent, obligatoire en production |
| ADMIN_EMAILS | Adresses reservees a l'administration: toute inscription avec ces adresses est refusee. Ne donne aucun droit: le role admin est stocke dans le compte |
| SIMULATE_PAYMENTS | `true` active le paiement simule. Sans cle Chargily ni ce drapeau, le demarrage est refuse |
| SEED_DEMO | `true` insere le jeu de demonstration (comptes connus, mot de passe fixe). Ne jamais activer en production |
| CHARGILY_SECRET_KEY | Cle Chargily. Renseignee: paiement reel et webhook verifie. Vide: seul le mode simulation explicite fonctionne |
| CHARGILY_BASE_URL | URL de base de l'API Chargily utilisee pour creer la session de paiement |
| PUBLIC_URL | URL publique de la plateforme, transmise a Chargily comme adresse du webhook |
| TRUSTED_PROXY_IP | Adresse du proxy de confiance. Seul ce pair peut fournir X-Forwarded-For (derniere entree) pour l'IP client; sinon l'IP vient de RemoteAddr |
| DIST_DIR | Dossier du SPA construit, web/dist par defaut |

Aucun secret n'est ecrit dans le code ni dans le depot.

## Comptes de demonstration

| Email | Mot de passe | Role |
| --- | --- | --- |
| amina.belkacem@plateforme.dz | Maitre2025! | maitre |
| sofiane.merabet@plateforme.dz | Maitre2025! | maitre |
| nadia.cherif@plateforme.dz | Maitre2025! | maitre |
| karim.boumediene@lycee.dz | Prof2025! | professeur |
| sara.hamidi@college.dz | Prof2025! | professeur |
| admin@plateforme.dz | Admin2025! | administration |

Le jeu de demonstration insere au premier demarrage contient 10 fiches publiees
entre 300 et 1500 DA sur les trois niveaux, 2 brouillons, 8 ventes payees avec
repartition 80 pour cent auteur et 20 pour cent plateforme, une commande en
attente de confirmation par virement (code 483920), un versement deja demande,
des avis et une note moyenne calculee cote serveur, et un quiz de 3 questions
sur la fiche de grammaire a 800 DA.

Un volume de production ne doit jamais etre ensemence: sans `SEED_DEMO=true`,
`Seed()` ne fait rien. Le compte administrateur est un compte avec le role
stocke `admin`; `ADMIN_EMAILS` ne sert qu'a reserver des adresses contre
l'inscription.

## Tests

    go test ./... -count=1

Couvre le hachage PBKDF2 (vecteur RFC 7914), les sel uniques, la signature et
l'expiration JWT, le rejet d'une signature falsifiee, TOTP, la recherche et les
filtres du marche, l'achat avec livraison, le ledger 80 pour cent, les seuils de
versement, la confirmation de virement par l'admin, le cloisonnement des roles
et le service du SPA, plus les tests de regression de securite: second auteur
refuse sur le rattachement et le telechargement, verrouillage par compte apres
cinq echecs, refus de demarrage sans mode de paiement, seed ignore sans
SEED_DEMO, snapshot en 0600, corps de televersement surdimensionne refuse avant
parsing, en-tetes CSP sur le SPA, commentaires de brouillon en 404 pour les
autres, URL protocol-relative et rel d'auteur retires par le sanitisateur.

    go run ./cmd/smoke

Parcours metier complet en HTTP reel contre un serveur lance avec
`SIMULATE_PAYMENTS=true SEED_DEMO=true`: inscription, refus du role admin a
l'inscription, connexion, filtres et tri, contenu cache pour un visiteur, achat
simule, garde-fous (double achat, propre fiche, fiche inconnue), paiement,
bibliotheque, deblocage, ledger, seuil de versement, avis reserves aux acheteurs,
quiz note 3 sur 3, cloisonnement des roles, virement puis confirmation admin. Le
script `scripts/smoke.sh` fait la meme chose en curl pour une machine qui dispose
de curl.

## Architecture

`internal/store/store.go` definit l'interface `Repository` et son implementation
sur fichier JSON avec verrou flock. Passer a Postgres consiste a ecrire un second
implementeur de cette interface et a le passer a `NewApp` dans
`cmd/server/main.go` : aucun handler n'est a retoucher.

Les paiements convergent vers un seul point de decision dans
`internal/server/orders.go`. Une commande nait en `pending_payment` (carte) ou en
`pending_transfer` (virement), et la livraison passe toujours par `deliverOrder`,
declenchee par le webhook Chargily ou par la confirmation admin du virement. La
transition payee est une transaction du store (`UpdateOrder`): verification du
statut, passage a `paid`, incrementation du compteur de ventes et ecriture au
ledger se font sous le meme verrou, donc un webhook duplique ou un double clic
ne credite jamais deux fois. Les demandes de versement passent par
`AddPayoutAtomic`, qui calcule le solde disponible et ajoute la demande sous le
meme verrou. Le webhook verifie la signature HMAC. Brancher un autre
fournisseur revient a ajouter une creation de session et son webhook.

## Securite

Mesures en place: PBKDF2-HMAC-SHA256 avec 210000 iterations et un sel par
utilisateur, comparaison en temps constant, jetons JWT HS256 avec expiration,
limitation de trafic en memoire dont la table est bornee (4096 cles, purge des
entrees expirees), IP client derivee de RemoteAddr et X-Forwarded-For accepte
uniquement depuis le proxy de confiance declare par `TRUSTED_PROXY_IP`,
verrouillage par compte apres cinq echecs de connexion et limitation par compte
de la verification TOTP (compteur du dernier code accepte pour empecher le
rejeu, code courant exige pour desactiver la 2FA), validation de chaque entree,
nettoyage du HTML riche (balises et attributs dangereux retires, URL
protocol-relative refusees, `rel` d'auteur ignore), CSP `default-src 'self'` et
HSTS sur TLS, controle du type et de la taille des fichiers (corps plafonne par
`MaxBytesReader` avant le parsing multipart, nom de telechargement assaini),
telechargement d'un support limite a son auteur, a l'administration et aux
acheteurs d'une fiche payee dont l'auteur possede le fichier, controle du role
cote serveur sur chaque route, snapshot JSON en 0600 dans un dossier en 0700,
paiement simule uniquement sur drapeau explicite, aucun secret dans le depot.

## Avant une mise en production publique

- Terminer TLS par un reverse proxy, definir `TRUSTED_PROXY_IP` avec son adresse,
  et verifier que HSTS est emis (`Strict-Transport-Security`).
- Definir une vraie cle `CHARGILY_SECRET_KEY` et `PUBLIC_URL`; ne definir ni
  `SIMULATE_PAYMENTS` ni `SEED_DEMO`; partir d'un `DATA_DIR` neuf.
- Promouvoir le premier administrateur en role stocke `admin` (le jeu de demo ne
  tourne pas en production), et reserver ses adresses dans `ADMIN_EMAILS`.
- Tourner `JWT_SECRET` et le conserver dans un gestionnaire de secrets.
- Servir le SPA construit depuis le meme serveur; ne jamais exposer le serveur
  de developpement Vite.
- Migrer vers Postgres avec sauvegardes testees, journalisation structuree et
  supervision, verification des adresses email, moderation des fiches et avis,
  limites de trafic persistantes partagees entre instances, tests de charge,
  et revue de securite complete par un auditeur exterieur.

## Deploiement (Docker et hebergement)

Le depot ne contient pas `web/dist` (ignore par git): le `Dockerfile` construit
le SPA avec Node dans une premiere etape, compile le binaire Go statique dans
une seconde, puis copie les deux dans une image Alpine legere qui expose le
port 8080 et sert l'interface depuis le meme serveur que l'API. Pour un
lancement avec `go run` sans Node, construire d'abord l'interface:

    cd web && npm ci && npm run build
    cd .. && SIMULATE_PAYMENTS=true SEED_DEMO=true go run ./cmd/server

Construire et lancer le conteneur:

    docker build -t plateforme-enseignants .
    docker run -p 8080:8080 -v plateforme-data:/data -e CHARGILY_SECRET_KEY=... plateforme-enseignants

Commande de demarrage exacte: l'entrypoint de l'image est `/app/plateforme`,
avec `PORT=8080` et `DATA_DIR=/data` par defaut. Le volume `/data` est le seul
etat a persister: il contient `db.json`, les televersements et le secret JWT
si `JWT_SECRET` n'est pas fourni. Monter un volume persistant sur `/data`,
sinon la base et les fichiers sont perdus a chaque redeploiement.

Une instance de production tourne avec `SIMULATE_PAYMENTS` non defini et
`SEED_DEMO` non defini: sans cle `CHARGILY_SECRET_KEY` reelle, le serveur
refuse de demarrer, et le volume n'est jamais ensemence.

| Variable | Role sur l'hote |
| --- | --- |
| PORT | Port d'ecoute HTTP, 8080 par defaut |
| DATA_DIR | Dossier persistant (base JSON, televersements, secret JWT), /data dans l'image |
| CHARGILY_SECRET_KEY | Cle Chargily reelle, obligatoire en production |
| PUBLIC_URL | URL publique transmise a Chargily pour le webhook |
| CHARGILY_BASE_URL | URL de base de l'API Chargily |
| JWT_SECRET | Signature des jetons; genere dans DATA_DIR si absent |
| TRUSTED_PROXY_IP | Adresse du reverse proxy TLS de confiance |
| ADMIN_EMAILS | Adresses reservees: inscription refusee, aucun droit admin |
| SIMULATE_PAYMENTS | Ne pas definir en production |
| SEED_DEMO | Ne pas definir en production |

## Dependances frontend

`npm audit` dans web/ signale l'avis esbuild/vite GHSA-67mh-4wv8-2f99 (modere,
serveur de developpement): corrige en passant Vite au palier majeur 8 indique
par l'audit. Vite et le plugin React restent des dependances de developpement;
le serveur de developpement ne doit pas etre expose.

Avis react-router (haut, GHSA-wrjc-x8rr-h8h6, ainsi que GHSA-337j-9hxr-rhxg,
GHSA-7m2v-44vx-v55w et GHSA-x8j4-g9rr-8j87): la correction impose le passage de
react-router-dom 6 a 7, une migration majeure planifiee et non faite dans cette
passe. L'application n'utilise que des routes locales sans redirection depuis
une URL fournie par l'utilisateur ni rendu serveur, ce qui limite l'exposition,
mais la mise a niveau doit etre planifiee avant exposition publique durable.

## Hors perimetre assume

Ici les cles Chargily reelles ne sont pas installees: le paiement simule ne
s'active que sur `SIMULATE_PAYMENTS=true` et il est annonce dans les reponses.
Sans cle ni drapeau, le serveur refuse de demarrer. Pas de Stripe: Stripe
n'autorise pas l'onboarding d'un commercant algerien. Pas de Baridimob: l'offre
ne publie pas d'API marchande exploitable. Pas d'envoi d'emails, pas de depot
cloud, pas de Postgres, pas de moderation, pas de recus PDF.
