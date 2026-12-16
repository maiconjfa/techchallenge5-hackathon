"""Valida localmente os monitores do Datadog (sem chamar a API).

Uso: python3 observability/datadog/monitors/validate.py
"""
import glob
import json
import os
import sys

REQUIRED = {"name", "type", "query", "message", "tags", "options"}
TYPES = {"query alert", "metric alert", "event-v2 alert"}
ERRORS = []

here = os.path.dirname(os.path.abspath(__file__))
files = sorted(glob.glob(os.path.join(here, "*.json")))
if not files:
    ERRORS.append("nenhum monitor encontrado")

for path in files:
    name = os.path.basename(path)
    try:
        with open(path, encoding="utf-8") as fh:
            data = json.load(fh)
    except json.JSONDecodeError as exc:
        ERRORS.append(f"{name}: JSON invalido ({exc})")
        continue
    missing = REQUIRED - data.keys()
    if missing:
        ERRORS.append(f"{name}: campos ausentes {sorted(missing)}")
    if data.get("type") not in TYPES:
        ERRORS.append(f"{name}: tipo '{data.get('type')}' nao suportado")
    if "[SolidaryTech]" not in data.get("name", ""):
        ERRORS.append(f"{name}: nome sem prefixo [SolidaryTech]")
    if "project:solidarytech" not in data.get("tags", []):
        ERRORS.append(f"{name}: falta tag project:solidarytech")
    if "env:production" not in data.get("query", ""):
        ERRORS.append(f"{name}: query sem filtro env:production")
    if "@" in data.get("message", "") and "@slack-" not in data["message"]:
        ERRORS.append(f"{name}: mencao de destinatario fora do padrao @slack-")
    print(f"ok  {name}" if not any(e.startswith(name) for e in ERRORS) else f"ERR {name}")

if ERRORS:
    print("\n".join(ERRORS))
    sys.exit(1)
print(f"{len(files)} monitores validados localmente. Nada aplicado no Datadog.")
