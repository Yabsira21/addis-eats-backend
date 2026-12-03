# Addis Eats API

REST API backend for **Addis Eats**

## Endpoints

| `GET` | `/health` | Service liveness check | `200 OK` |
| `GET` | `/menu` | List all dishes (prices in integer santim) | `200 OK` |
| `GET` | `/menu/{id}` | Get a single dish by ID | `200 OK` (`404` if not found) |
| `POST` | `/orders` | Place an order and compute total in santim | `201 Created` (`Location: /orders/{id}`) |

## HOW TO RUN

go run ./cmd/api
