import os
import sys

os.environ.setdefault("OTEL_SERVICE_NAME", "volunteer-service")

import uuid
import time
import logging
import boto3
from boto3.dynamodb.conditions import Attr, Key
from botocore.exceptions import ClientError
from flask import Flask, request, jsonify
from dotenv import load_dotenv

import observability as telemetry

telemetry.configure_logging()
log = logging.getLogger(__name__)

load_dotenv()

app = Flask(__name__)
telemetry.init_tracing(app)
telemetry.register_metrics(app)

AWS_REGION = os.getenv("AWS_REGION", "us-east-1")
DYNAMODB_TABLE = os.getenv("AWS_DYNAMODB_TABLE")

if not DYNAMODB_TABLE:
    log.critical("Erro: AWS_DYNAMODB_TABLE não definida.")
    sys.exit(1)

try:
    dynamodb = boto3.resource(
        "dynamodb",
        region_name=AWS_REGION,
        endpoint_url=os.getenv("AWS_ENDPOINT_URL") or None,
    )
    table = dynamodb.Table(DYNAMODB_TABLE)
    log.info(f"Conectado à tabela DynamoDB: {DYNAMODB_TABLE}")
except Exception as e:
    log.critical(f"Falha ao conectar no DynamoDB: {e}")
    sys.exit(1)

@app.route('/health')
def health():
    return jsonify({"status": "ok", "service": "volunteer-service"})

@app.route('/ready')
def ready():
    try:
        dynamodb.meta.client.describe_table(TableName=DYNAMODB_TABLE)
        return jsonify({"status": "ready", "service": "volunteer-service"}), 200
    except Exception as e:
        log.error(f"Readiness falhou: {e}")
        return jsonify({"status": "unavailable", "service": "volunteer-service"}), 503

@app.route('/volunteers', methods=['POST'])
def register_volunteer():
    data = request.get_json()
    if not data or not all(k in data for k in ('name', 'email', 'ngo_id')):
        return jsonify({"error": "Campos obrigatórios ausentes"}), 400
    
    volunteer_id = str(uuid.uuid4())
    item = {
        'volunteer_id': volunteer_id,
        'name': data['name'],
        'email': data['email'],
        'ngo_id': int(data['ngo_id']),
        'registered_at': str(int(time.time()))
    }
    
    try:
        table.put_item(Item=item)
        return jsonify(item), 201
    except Exception as e:
        log.error(f"Erro ao salvar voluntário no DynamoDB: {e}")
        return jsonify({"error": "Erro interno ao processar dados"}), 500

@app.route('/volunteers/<int:ngo_id>', methods=['GET'])
def get_volunteers_by_ngo(ngo_id):
    try:
        try:
            # Consulta pelo GSI ngo_id-index (criado no Terraform/init local).
            response = table.query(
                IndexName='ngo_id-index',
                KeyConditionExpression=Key('ngo_id').eq(ngo_id)
            )
        except ClientError as exc:
            code = exc.response.get('Error', {}).get('Code')
            if code != 'ValidationException':
                raise
            # Compatibilidade com tabelas antigas sem o GSI.
            log.warning("GSI ngo_id-index indisponivel; usando Scan (fallback).")
            response = table.scan(
                FilterExpression=Attr('ngo_id').eq(ngo_id)
            )
        return jsonify(response.get('Items', [])), 200
    except Exception as e:
        log.error(f"Erro ao buscar dados no DynamoDB: {e}")
        return jsonify({"error": "Erro interno"}), 500

if __name__ == '__main__':
    port = int(os.getenv("PORT", 8083))
    app.run(host='0.0.0.0', port=port)