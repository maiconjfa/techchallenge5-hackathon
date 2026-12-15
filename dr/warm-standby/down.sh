#!/usr/bin/env bash
# Destroi o ambiente espelho (Warm Standby). Usar depois da apresentacao.
#
# Uso:  dr/warm-standby/down.sh
#
# Remove so o stack terraform/dr-standby. O primario nao e tocado.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PRIMARY="$ROOT/terraform"
STANDBY="$ROOT/terraform/dr-standby"

# O destroy precisa das mesmas variaveis obrigatorias do apply.
ARNS="$(terraform -chdir="$PRIMARY" output -json rds_instance_arns)"

terraform -chdir="$STANDBY" init -input=false
terraform -chdir="$STANDBY" destroy -input=false -auto-approve \
  -var "primary_db_arns=$ARNS"
