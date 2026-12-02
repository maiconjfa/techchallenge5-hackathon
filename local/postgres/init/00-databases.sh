#!/usr/bin/env bash
# Cria os bancos do ngo-service e do donation-service e aplica os schemas.
set -euo pipefail

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<'SQL'
CREATE DATABASE ngo_db;
CREATE DATABASE donation_db;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname ngo_db \
  -f /seed/ngo.sql

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname donation_db \
  -f /seed/donation.sql
