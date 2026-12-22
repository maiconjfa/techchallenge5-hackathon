#!/usr/bin/env bash
# Sobe o ambiente espelho (Warm Standby) em us-west-2 com um comando.
#
# Uso:  dr/warm-standby/up.sh [numero_de_nos]    (padrao: 0)
#
# Pre-requisito: o terraform/ primario ja foi aplicado nesta maquina
# (o script le os ARNs dos RDS com `terraform output`). Nada e gravado no repo.
# Os ARNs vao so para a linha de comando do terraform, nao para arquivos.
set -euo pipefail

NODES="${1:-0}"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PRIMARY="$ROOT/terraform"
STANDBY="$ROOT/terraform/dr-standby"

if ! [[ "$NODES" =~ ^[0-9]+$ ]]; then
  echo "Numero de nos invalido: $NODES" >&2
  exit 1
fi

ARNS="$(terraform -chdir="$PRIMARY" output -json rds_instance_arns)"
if [ -z "$ARNS" ] || [ "$ARNS" = "null" ]; then
  echo "Output rds_instance_arns vazio. Aplique o primario antes." >&2
  exit 1
fi

terraform -chdir="$STANDBY" init -input=false
terraform -chdir="$STANDBY" apply -input=false -auto-approve \
  -var "primary_db_arns=$ARNS" \
  -var "node_desired_size=$NODES" \
  -var "node_min_size=0" \
  -var "node_max_size=$(( NODES > 2 ? NODES : 2 ))"

echo
echo "Espelho no ar. Kubeconfig:"
terraform -chdir="$STANDBY" output -raw kubeconfig_command
echo
