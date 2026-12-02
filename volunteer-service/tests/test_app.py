"""Testes unitarios das rotas do volunteer-service (sem AWS real)."""

from unittest.mock import patch

from botocore.exceptions import ClientError

VOLUNTEER_PAYLOAD = {
    "name": "Maria Silva",
    "email": "maria@example.org",
    "ngo_id": 10,
}


def test_health_returns_service_status(client):
    response = client.get("/health")

    assert response.status_code == 200
    assert response.get_json() == {"status": "ok", "service": "volunteer-service"}


def test_register_volunteer_rejects_missing_fields(client):
    response = client.post("/volunteers", json={"name": "Sem email"})

    assert response.status_code == 400
    assert response.get_json()["error"] == "Campos obrigatórios ausentes"


def test_register_volunteer_persists_and_returns_201(client, table):
    response = client.post("/volunteers", json=VOLUNTEER_PAYLOAD)

    assert response.status_code == 201
    body = response.get_json()
    assert body["name"] == VOLUNTEER_PAYLOAD["name"]
    assert body["ngo_id"] == VOLUNTEER_PAYLOAD["ngo_id"]
    assert body["volunteer_id"]

    item = table.put_item.call_args.kwargs["Item"]
    assert item["volunteer_id"] == body["volunteer_id"]
    assert item["ngo_id"] == VOLUNTEER_PAYLOAD["ngo_id"]


def test_register_volunteer_returns_500_on_dynamodb_error(client, table):
    table.put_item.side_effect = RuntimeError("throttling")

    response = client.post("/volunteers", json=VOLUNTEER_PAYLOAD)

    assert response.status_code == 500
    assert response.get_json()["error"] == "Erro interno ao processar dados"


def test_list_volunteers_by_ngo_returns_items(client, table):
    table.query.return_value = {"Items": [{"volunteer_id": "abc", "ngo_id": 10}]}

    response = client.get("/volunteers/10")

    assert response.status_code == 200
    assert response.get_json() == [{"volunteer_id": "abc", "ngo_id": 10}]
    assert table.query.call_args.kwargs["IndexName"] == "ngo_id-index"


def test_list_volunteers_falls_back_to_scan_without_gsi(client, table):
    table.query.side_effect = ClientError(
        {"Error": {"Code": "ValidationException", "Message": "index not found"}},
        "Query",
    )
    table.scan.return_value = {"Items": [{"volunteer_id": "abc", "ngo_id": 10}]}

    response = client.get("/volunteers/10")

    assert response.status_code == 200
    table.scan.assert_called_once()


def test_list_volunteers_returns_500_on_dynamodb_error(client, table):
    table.query.side_effect = RuntimeError("tabela indisponivel")

    response = client.get("/volunteers/10")

    assert response.status_code == 500
    assert response.get_json()["error"] == "Erro interno"


def test_metrics_endpoint_exposes_prometheus_metrics(client):
    response = client.get("/metrics")

    assert response.status_code == 200
    assert b"solidarytech_http_requests_total" in response.data
    assert b"volunteer-service" in response.data


def test_ready_returns_200_when_dynamodb_responds(client):
    response = client.get("/ready")

    assert response.status_code == 200
    assert response.get_json() == {"status": "ready", "service": "volunteer-service"}


def test_ready_returns_503_when_dynamodb_fails(client, app_module):
    with patch.object(
        app_module.dynamodb.meta.client,
        "describe_table",
        side_effect=RuntimeError("dynamodb indisponivel"),
    ):
        response = client.get("/ready")

    assert response.status_code == 503
    assert response.get_json()["status"] == "unavailable"
