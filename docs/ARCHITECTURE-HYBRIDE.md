# Architecture hybride: Vercel pour le front, Go pour le metier

Document etabli apres lecture du code du depot. Les faits cites sont verifiables dans les fichiers nommes.

## 1. Etat des lieux verifie

- `web/` est une SPA Vite, React 18, `react-router-dom` 6, TypeScript. Le build produit un `dist/` statique: un `index.html`, un bundle JS, un CSS. Aucun rendu serveur, aucun Next.js.
- Le code source tient en trois modules et quatre pages: `main.tsx`, `App.tsx` (routes), `auth.tsx` (contexte), `api.ts` (client HTTP), puis `pages/Public.tsx`, `pages/Studio.tsx`, `pages/Account.tsx`, `pages/Admin.tsx`, plus `styles.css`.
- `api.ts` appelle des chemins relatifs (`fetch("/api/...")`) et suppose donc la meme origine que l'API. Le jeton est un Bearer stocke dans `localStorage` (`plateforme_token`).
- Cote Go, un seul multiplexeur: `"/api/"` et `"/"` qui sert la SPA depuis `web/dist`. Aucun en-tete CORS n'est emis (zero occurrence de `Access-Control` dans le code).
- Televersements: multipart, plafond de 15 Mo par fichier (`MaxUploadSize`), stockes dans `DATA_DIR`.
- Persistance: un fichier JSON unique et un dossier de televersements, derriere l'interface `Repository`.

## 2. Compatibilite Vercel, composant par composant

| Element | Role | Hebergeable sur Vercel | Remarque |
| --- | --- | --- | --- |
| `main.tsx`, `App.tsx` | montage et routage cote client | Oui, statique | rien a changer |
| `pages/Public.tsx` | catalogue, filtres, fiche, commande | Oui | appels API a router vers le backend |
| `pages/Studio.tsx` | tableau de bord maitre, editeur, televersement | Oui | les fichiers ne doivent pas traverser Vercel |
| `pages/Account.tsx` | profil, double authentification, gains | Oui | rien a changer |
| `pages/Admin.tsx` | confirmation de virement, moderation | Oui | rien a changer |
| `auth.tsx` | contexte de session, jeton `localStorage` | Oui | voir securite, section 5 |
| `api.ts` | client HTTP | Oui, une seule modification | base d'API configurable |
| `styles.css` | styles | Oui | rien a changer |

Conclusion: **la totalite des composants React est compatible Vercel sans reecriture**. Deux points de friction seulement: la resolution de l'adresse de l'API, concentree dans `api.ts`, et le transport des fichiers.

## 3. Architecture proposee

```
Navigateur
   |
   |  https://app.exemple.dz         (statique, CDN)
   v
Vercel: SPA React + vercel.json (rewrites /api/*, en-tetes de securite)
   |
   |  reecriture transparente, donc meme origine pour le navigateur
   v
Go API sur DigitalOcean App Platform (Dockerfile deja dans le depot)
   |                         |
   |                         | webhook Chargily appele directement, jamais via Vercel
   v                         v
PostgreSQL manage      Spaces (S3): fichiers et PDF, via URL presignees
```

Trois regles de circulation font tenir l'ensemble:

1. Le navigateur n'appelle qu'une origine, `app.exemple.dz`. Vercel reecrit `/api/*` vers le backend. Aucun CORS a ajouter, et un cookie `httpOnly` devient possible plus tard sans changer de domaine.
2. Chargily notifie directement `api.exemple.dz/api/webhooks/chargily`. La signature HMAC porte sur le corps brut: la faire passer par un proxy ajoute un risque inutile.
3. Les fichiers vont du navigateur vers Spaces avec une URL presignee obtenue aupres du Go. Le serveur valide ensuite la metadonnee et enregistre la reference, il ne transporte plus 15 Mo.

## 4. Ce qu'il faut changer, et combien de temps

| Chantier | Fichiers | Effort |
| --- | --- | --- |
| Base d'API configurable | `web/src/api.ts` (une constante lue depuis `VITE_API_BASE`, vide par defaut) | 0,5 jour |
| Reecritures et en-tetes | `vercel.json` a la racine: `rewrites` `/api/(.*)` vers le backend, `X-Content-Type-Options`, `Referrer-Policy` | 0,5 jour |
| PostgreSQL | nouvelle implementation de `Repository` dans `internal/store`, migrations, tests | 2 a 3 jours |
| Spaces et presignature | endpoint de presignature, route de telechargement, nettoyage des orphelins | 1 a 2 jours |
| Domaine et TLS | enregistrements DNS, certificats, `PUBLIC_URL` cote Go | 0,5 jour |

Total: **5 a 7 jours-homme**, sans reecrire une ligne de React. Le point de couture pour PostgreSQL existe deja: `NewApp` recoit un `Repository`, aucun gestionnaire HTTP ne change.

## 5. Ce que je ne recommande pas

- **Porter le backend Go en fonctions serverless Vercel.** Il faudrait reecrire le store, les televersements, le verrou fichier, les webhooks et le calcul des gains. Comptez 3 a 4 semaines pour un resultat plus fragile, sans gain visible pour l'utilisateur.
- **Faire transiter les televersements par Vercel.** Les fonctions ont une limite de corps de l'ordre de quelques Mo, et un televersement de 15 Mo est exactement le trafic a ne pas faire passer par un proxy.
- **Appeler directement `api.exemple.dz` depuis le navigateur sans middleware CORS.** Le code n'emet aucun en-tete CORS aujourd'hui: l'appel echouerait. Si vous preferez cette topologie a la reecriture, il faut un middleware avec liste d'origines autorisees, en-tetes acceptes et gestion du `preflight`.

## 6. Securite, ce que l'hybride change

- **Jeton en `localStorage` et domaine Vercel:** une faille XSS dans la SPA donne une journee d'acces complet, puisque le jeton est lisible par le script. La reecriture d'origine unique permet de passer a un cookie `httpOnly`, `Secure`, `SameSite=Lax`, ce qui supprime cette classe de risque. A planifier avec le raccourcissement de la duree de vie du jeton.
- **CSP:** la SPA statique doit servir sa propre politique cote Vercel, en plus de celle de l'API. Garder `default-src 'self'` et n'autoriser que l'origine de l'API en `connect-src`.
- **Webhook:** signature verifiee sur le corps brut, cote Go uniquement.

## 7. Recommandation

Vercel pour la SPA, Go sur App Platform avec le Dockerfile deja present, PostgreSQL manage, Spaces pour les fichiers. Effort de 5 a 7 jours, aucun composant React reecrit, et la possibilite de garder l'application entiere sur App Platform si vous voulez eviter une deuxieme plateforme: dans ce cas, seul `DATA_DIR` change, et le front est servi par le meme binaire qu'aujourd'hui.
