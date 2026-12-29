# SaleHelp architecture

SaleHelp watches Wildberries shops for their sellers. A Go backend copies shop data from the Wildberries API into
PostgreSQL, compares snapshots, and sends alerts and digests to Telegram. It can also write replies to customer
reviews with OpenAI. Sellers use it through a Telegram bot and a web app.

![SaleHelp system architecture](architecture.svg)

The backend source is in [AntonRussinov/SaleHelp](https://github.com/AntonRussinov/SaleHelp).

## Components

| Component | What it does |
|-----------|--------------|
| Web app | Shops, products, alerts, AI settings, notification settings and account pages. Lives in its own repository and uses only the REST API. |
| HTTP API | Echo server. Serves `/api/v1`, checks JWTs, applies CORS and rate limits, and receives Telegram webhook updates. |
| Cron scheduler | Starts shop sync, daily statistics, digests, ABC analysis, AI replies, subscription reminders and the monthly AI quota reset. |
| Delivery worker | Checks the alert delivery queue every 5 seconds and sends the messages. |
| Services | Business rules. They depend on interfaces, so storage and external APIs can be replaced in tests. |
| Wildberries client | Calls the content, marketplace, prices, statistics and feedback APIs. Each shop token has its own rate limit per API category. |
| PostgreSQL | The only data store. It also holds the delivery queue and the shop sync leases. |

All backend parts run in one process. With several instances on one database, a regular shop sync runs on one instance
at a time and each queued alert is claimed by one worker. Digests, daily statistics and AI jobs have no such lock yet.

## Flow 1: from a shop change to a Telegram message

```mermaid
sequenceDiagram
    autonumber
    participant Cron as Cron scheduler
    participant Sync as Marketplace sync
    participant WB as Wildberries API
    participant DB as PostgreSQL
    participant Alerts as Alert engine
    participant Worker as Delivery worker
    participant TG as Telegram

    Cron->>DB: Take a lease on the shop, check its subscription
    Cron->>Sync: Sync the shop
    Sync->>WB: New orders, reviews, questions
    opt About once an hour
        Sync->>WB: Warehouses, product cards, prices, stock
    end
    Sync->>DB: Save rows and new snapshots
    Cron->>Alerts: Check the shop
    Alerts->>DB: Compare the latest snapshots with the alert rules
    Alerts->>DB: Queue triggered alerts, skip duplicates
    Alerts->>TG: New orders, reviews and questions
    loop Every 5 seconds
        Worker->>DB: Claim unsent alerts
        Worker->>TG: One digest per shop and chat
        Worker->>DB: Mark as sent or failed
    end
```

- **Lease.** The lease expires on its own, so a crashed instance does not block a shop.
- **Partial failures.** If one Wildberries endpoint fails, the other steps still finish and alerts use the data that was saved.
- **Duplicates.** A unique key on alert, product, snapshot and size stops the same event from being queued twice.

## Flow 2: sign-in and linking Telegram

```mermaid
sequenceDiagram
    autonumber
    actor Seller
    participant Web as Web app
    participant API as HTTP API
    participant Google
    participant Bot as Telegram bot

    Seller->>Web: Sign in with Google
    Web->>Google: Request an ID token
    Google-->>Web: ID token
    Web->>API: POST /auth/google
    API->>API: Validate the token, find or create the user
    API-->>Web: JWT, valid for 24 hours
    Web->>API: POST /auth/link-telegram with the JWT
    API-->>Web: One-time code and bot link, valid for 10 minutes
    Seller->>Bot: Open the bot link
    Bot->>API: Webhook update with the code
    API->>API: Link the chat, merge shops into one account
```

Email and password sign-in returns the same JWT. Linking can also start in the bot: it gives the seller a code, and
the web app sends that code to `POST /auth/confirm-telegram-link`.

## Flow 3: AI replies to reviews

```mermaid
flowchart LR
    R[New review] --> Q{Enabled and<br/>quota left?}
    Q -- no --> S[Skip and log]
    Q -- yes --> P[Build prompt from<br/>brand, tone and rules]
    P --> M[Pick a model<br/>by star rating]
    M --> O[OpenAI]
    O --> D[(Saved reply)]
    D --> J[Send job]
    J --> W[Wildberries]
    J -. rate limited: retry next run .-> D
```

Generating and sending are separate jobs. If Wildberries is unavailable or the rate limit is used up, the saved reply
waits for the next run and is not generated again.

## Deployment

The backend runs on Google Cloud.

```mermaid
flowchart TB
    Web[Web app] -- HTTPS --> Run
    TGIn[Telegram webhook] -- HTTPS --> Run
    Dev[Developer] -- gcloud deploy --> Run
    subgraph GCP[Google Cloud]
        Run["Cloud Run: Go container<br/>1 to 3 instances"]
        Run -- SQL --> SQL[("Cloud SQL<br/>PostgreSQL")]
        Run -- secrets as env variables --> SM[Secret Manager]
    end
    Run -- HTTPS --> Ext["Wildberries, Telegram,<br/>OpenAI, Google Identity"]
```

| Part | Setup |
|------|-------|
| Compute | Cloud Run runs the image built from the [Dockerfile](https://github.com/AntonRussinov/SaleHelp/blob/main/Dockerfile). |
| Scaling | From 1 to 3 instances. |
| Database | Cloud SQL for PostgreSQL. |
| Secrets | Kept in Secret Manager and passed to the app as environment variables, which override the config file. |
| Release | Deployed by hand with `gcloud`. GitHub Actions runs lint, build and tests, but does not deploy. |

**Why one instance is always on.** Cron jobs and the delivery worker run inside the same process as the API. At least one
instance with CPU always allocated keeps them working when there is no HTTP traffic.

**Limits when scaled out.** Digests and AI jobs have no shared lock, so they can run on more than one instance.
Wildberries rate limits are counted in memory by each instance. Shared locks or a separate worker service would fix both.

## API notes for the web app

| Topic | Details |
|-------|---------|
| Base path | `/api/v1` |
| Specification | [swagger.yaml](https://github.com/AntonRussinov/SaleHelp/blob/main/docs/swagger.yaml) (Swagger 2.0). Swagger UI is at `/swagger/index.html` unless the environment is `production`. |
| Authentication | `Authorization: Bearer <JWT>`. The token lasts 24 hours and there is no refresh token, so a `401` means signing in again. |
| Local mode | With `service.environment: local` the backend skips the JWT check on user routes and acts as a fixed test user. |
| CORS | The web app origin must be listed in `service.allowedorigins`. Local mode also accepts `localhost` on any port. |
| Rate limits | 20 requests per second per IP, and 5 per second on the sign-in and registration routes. |
| Errors | Most errors have `code`, `message`, `details`, `timestamp` and `validationErrors`. Some handlers, including sign-in, return `{"error": "..."}`, so handle both. |

| Area | Endpoints |
|------|-----------|
| Sign-in | `POST /auth/google`, `/auth/register`, `/auth/login`, `/auth/logout`, `GET /me` |
| Telegram | `POST /auth/link-telegram`, `/auth/confirm-telegram-link` |
| Shops | `GET`, `POST /shops`, `PATCH /shop/{id}`, `POST /shop/{id}/sync` |
| Products | `GET /shops/{shopId}/products` |
| Alerts | `GET`, `POST /shops/{shopId}/alerts`, `GET`, `PUT`, `DELETE /shops/{shopId}/alerts/{alertId}` |
| AI settings | `GET`, `PUT /shops/{shopId}/ai-settings`, plus `/rules` and `/templates/{category}` |
| Notifications | `GET`, `PUT /shops/{shopId}/notification-settings` |
| Account | `GET /account/status`, `DELETE /account`, `GET /shop/{id}/subscription/status` |
