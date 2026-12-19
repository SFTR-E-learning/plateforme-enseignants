#!/usr/bin/env bash
# Smoke test de bout en bout, niveau HTTP (curl), en francais.
# Prerequis: le serveur tourne (go run ./cmd/server) et python3 est disponible.
# Utilisation:  bash scripts/smoke.sh          (BASE=http://127.0.0.1:8080 par defaut)
# Chaque etape affiche [OK] ou [ECHEC]; le script sort avec le code 1 si une etape echoue.
set -u
BASE="${BASE:-http://127.0.0.1:8080}"
FAIL=0
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT

PW_MAITRE='Maitre2025!'
PW_PROF='Prof2025!'
PW_ADMIN='Admin2025!'

say()  { printf '\n== %s\n' "$1"; }
note() { printf '       %s\n' "$1"; }
step() {
  if [ "$2" = "$3" ]; then printf '[OK]    %s\n' "$1"
  else printf '[ECHEC] %s (attendu: %s, obtenu: %s)\n' "$1" "$2" "$3"; FAIL=1; fi
}
# j <fichier> <chemin> : lit une valeur JSON (d.items.0.price, d.token, len:d.items)
j() {
  python3 - "$1" "$2" <<'PY'
import json, sys
try:
    d = json.load(open(sys.argv[1]))
except Exception:
    print("")
    raise SystemExit
expr = sys.argv[2]
if expr.startswith("len:"):
    cur = d
    for p in expr[4:].split("."):
        if p:
            cur = cur[int(p)] if isinstance(cur, list) else cur.get(p, [])
    print(len(cur) if isinstance(cur, (list, dict)) else 0)
    raise SystemExit
cur = d
for p in expr.split("."):
    if p == "":
        continue
    if isinstance(cur, list):
        try:
            cur = cur[int(p)]
        except Exception:
            cur = ""
    elif isinstance(cur, dict):
        cur = cur.get(p, "")
    else:
        cur = ""
print(json.dumps(cur) if isinstance(cur, bool) else cur)
PY
}
code() { curl -s -o "$T/body.json" -w '%{http_code}' -X POST "$BASE$1" -H "Content-Type: application/json" -H "Authorization: Bearer ${2:-}" -d "${3:-{\}}"; }
codeget() { curl -s -o "$T/body.json" -w '%{http_code}' "$BASE$1" -H "Authorization: Bearer ${2:-}"; }
post() { code "$1" "$2" "$3" > /dev/null; cp "$T/body.json" "$T/post.json"; }
get()  { codeget "$1" "$2" > /dev/null; cp "$T/body.json" "$T/get.json"; }
login() { curl -s -X POST "$BASE/api/auth/login" -H 'Content-Type: application/json' -d "$1" -o "$T/login.json"; j "$T/login.json" token; }

say "Sante du service"
s=$(codeget /api/health "")
step "GET /api/health" "200" "$s"
note "mode de paiement: $(j "$T/body.json" mode_paiement)"

say "Inscription d'un compte teacher"
s=$(code /api/auth/signup "" '{"email":"smoke.prof@plateforme.dz","password":"Smoke2025!","name":"Prof Smoke","role":"teacher"}')
step "signup renvoie 201" "201" "$s"
TOK=$(j "$T/body.json" token)
step "signup renvoie un jeton" "yes" "$([ -n "$TOK" ] && echo yes || echo non)"
step "role enregistre cote serveur" "teacher" "$(j "$T/body.json" user.role)"
s=$(code /api/auth/signup "" '{"email":"smoke.admin@plateforme.dz","password":"Smoke2025!","name":"Admin Pirate","role":"admin"}')
step "role admin refuse a l'inscription" "400" "$s"

say "Connexion des comptes seed"
KTOK=$(login "{\"email\":\"karim.boumediene@lycee.dz\",\"password\":\"$PW_PROF\"}")
ATOK=$(login "{\"email\":\"amina.belkacem@plateforme.dz\",\"password\":\"$PW_MAITRE\"}")
DTOK=$(login "{\"email\":\"admin@plateforme.dz\",\"password\":\"$PW_ADMIN\"}")
step "login teacher" "yes" "$([ -n "$KTOK" ] && echo yes || echo non)"
step "login maitre" "yes" "$([ -n "$ATOK" ] && echo yes || echo non)"
step "login admin" "yes" "$([ -n "$DTOK" ] && echo yes || echo non)"
s=$(code /api/auth/login "" '{"email":"amina.belkacem@plateforme.dz","password":"MauvaisMotDePasse1"}')
step "mot de passe errone refuse" "401" "$s"

say "Recherche filtree: niveau secondaire, prix max 900 DA, tri prix croissant"
s=$(codeget "/api/plans?level=secondaire&max_price=900&sort=price_asc" "")
step "recherche publique sans jeton" "200" "$s"
note "resultats: $(j "$T/body.json" len:items)"
python3 - "$T/body.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
bad=[p['id'] for p in d['items'] if p['level']!='secondaire' or p['price']>900]
prices=[p['price'] for p in d['items']]
ok = not bad and prices==sorted(prices)
print(('[OK]    ' if ok else '[ECHEC] ')+'filtres et tri respectes (hors filtre: %s)'%(bad or 'aucun'))
sys.exit(0 if ok else 1)
PY
[ $? -ne 0 ] && FAIL=1
s=$(codeget "/api/plans?level=secondaire&max_price=1" "")
step "borne haute respectee" "0" "$(j "$T/body.json" len:items)"

say "Achat simule de la fiche p8 (800 DA)"
s=$(code /api/orders "$TOK" '{"plan_id":"p8","method":"chargily"}')
step "commande creee (201)" "201" "$s"
OID=$(j "$T/body.json" order.id)
step "statut initial de la commande" "pending_payment" "$(j "$T/body.json" order.status)"
step "mode simulation signale au client" "true" "$(j "$T/body.json" simulated)"
note "commande $OID"
s=$(code "/api/orders/simulate-pay/$OID" "$TOK")
step "paiement simule accepte" "200" "$s"
step "commande livree" "paid" "$(j "$T/body.json" order.status)"
step "indicateur delivered" "true" "$(j "$T/body.json" delivered)"

say "Bibliotheque et deverrouillage du contenu"
get /api/orders/library "$TOK"
step "p8 dans la bibliotheque de l'acheteur" "yes" "$(python3 - "$T/get.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
print("yes" if any(x["plan"]["id"]=="p8" for x in d) else "non")
PY
)"
get /api/plans/p8 "$TOK"
step "contenu complet visible par l'acheteur" "true" "$(j "$T/get.json" plan.unlocked)"
step "supports telechargeables listes" "yes" "$([ "$(j "$T/get.json" len:plan.materials)" -gt 0 ] && echo yes || echo non)"

say "Registre du maitre: 20 pour cent de commission, 80 pour cent pour l'auteur"
get /api/master/ledger "$ATOK"
python3 - "$T/get.json" "$OID" <<'PY'
import json,sys
rows=json.load(open(sys.argv[1])); oid=sys.argv[2]
r=[x for x in rows if x["order_id"]==oid]
if not r:
    print("[ECHEC] aucune ecriture au registre pour cette commande"); sys.exit(1)
x=r[0]
net_ok = abs(x["net_da"]*100 - x["gross_da"]*80) <= 60
sum_ok = x["gross_da"] - x["commission_da"] == x["net_da"]
print(("[OK]    " if (net_ok and sum_ok) else "[ECHEC] ")+
      "brut %s DA, commission %s DA, auteur %s DA"%(x["gross_da"],x["commission_da"],x["net_da"]))
sys.exit(0 if (net_ok and sum_ok) else 1)
PY
[ $? -ne 0 ] && FAIL=1

say "Versement: seuil minimal 1 500 DA"
s=$(code /api/master/payouts "$ATOK" '{"amount":500}')
step "demande sous le seuil refusee (400)" "400" "$s"
s=$(code /api/master/payouts "$ATOK" '{"amount":99999999}')
step "demande au dessus du solde refusee (400)" "400" "$s"
get /api/master/stats "$ATOK"
note "solde disponible: $(j "$T/get.json" available_da) DA"
note "commission affichee: $(j "$T/get.json" commission_pct) pour cent"

say "Notation et discussion reservees aux acheteurs"
s=$(code /api/ratings/p8 "$TOK" '{"rating":5,"comment":"Quiz tres utile pour la revision."}')
step "notation par un acheteur acceptee (200)" "200" "$s"
s=$(code /api/ratings/p8 "$ATOK" '{"rating":1,"comment":"Je ne suis pas acheteur."}')
step "notation par l'auteur non acheteur refusee (403)" "403" "$s"
s=$(code /api/comments/p8 "$TOK" '{"body":"Une question sur la troisieme question du quiz?"}')
step "message poste par un acheteur (200)" "200" "$s"
s=$(codeget /api/comments/p8 "")
step "messages publics" "200" "$s"
note "messages dans la discussion: $(j "$T/body.json" len:.)"

say "Quiz interactif"
get /api/quiz/p8 "$TOK"
step "questions accessibles a l'acheteur" "3" "$(j "$T/get.json" len:questions)"
s=$(code /api/quiz/p8/attempt "$TOK" '{"answers":[1,2,1]}')
step "score calcule cote serveur (3 bonnes reponses)" "3" "$(j "$T/body.json" score)"
step "total de questions" "3" "$(j "$T/body.json" total)"
s=$(codeget /api/quiz/p8 "$KTOK")
step "quiz refuse a un non acheteur (403)" "403" "$s"

say "Virement bancaire avec code de confirmation"
s=$(code /api/orders "$TOK" '{"plan_id":"p2","method":"virement"}')
step "commande virement creee (201)" "201" "$s"
VID=$(j "$T/body.json" order.id)
VCODE=$(j "$T/body.json" order.confirm_code)
step "statut en attente de virement" "pending_transfer" "$(j "$T/body.json" order.status)"
note "commande $VID, code de confirmation transmis a l'administration"
get /api/admin/pending "$DTOK"
step "virement visible cote administration" "yes" "$(python3 - "$T/get.json" "$VID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
print("yes" if any(x["id"]==sys.argv[2] for x in d["transfers"]) else "non")
PY
)"
s=$(code "/api/admin/transfers/$VID/confirm" "$DTOK" '{"code":"000000"}')
step "code errone refuse (400)" "400" "$s"
s=$(code "/api/admin/transfers/$VID/confirm" "$DTOK" "{\"code\":\"$VCODE\"}")
step "bon code declenche la livraison" "paid" "$(j "$T/body.json" order.status)"
s=$(code "/api/admin/transfers/$VID/confirm" "$DTOK" "{\"code\":\"$VCODE\"}")
step "confirmation rejouee: commande deja livree (404)" "404" "$s"

say "Versement de bout en bout"
s=$(code /api/master/payouts "$ATOK" '{"amount":1500}')
step "demande au dessus du seuil acceptee (201)" "201" "$s"
PID=$(j "$T/body.json" id)
step "statut de la demande" "requested" "$(j "$T/body.json" status)"
s=$(code "/api/admin/payouts/$PID/paid" "$DTOK")
step "administration marque le versement paye" "200" "$s"
s=$(code "/api/admin/payouts/$PID/paid" "$DTOK")
step "versement deja paye (404)" "404" "$s"

say "Cloisonnement des roles et des jetons"
step "teacher refuse sur /api/master/stats (403)" "403" "$(codeget /api/master/stats "$KTOK")"
step "teacher refuse sur /api/admin/pending (403)" "403" "$(codeget /api/admin/pending "$KTOK")"
step "jeton invalide refuse (401)" "401" "$(codeget /api/orders/my "jeton.falsifie.ici")"
step "acces anonyme refuse sur la bibliotheque (401)" "401" "$(codeget /api/orders/library "")"
step "fiche non publiee invisible pour un anonyme (404)" "404" "$(codeget /api/plans/d1 "")"

say "Application servie par le binaire Go"
step "GET / renvoie le SPA" "200" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/")"
step "route SPA profonde renvoie le SPA" "200" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/mes-achats")"

printf '\n== RESULTAT: %s\n' "$([ $FAIL -eq 0 ] && echo 'toutes les etapes passent' || echo 'au moins une etape echoue')"
exit $FAIL
