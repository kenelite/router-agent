# router-agent (Home AI Q&A Center)

A lightweight **Home AI Q&A center** running on routers (OpenWrt/x86) that:
- Remembers each family member's **preferences** (diet, health, sleep, allergies) and **routines**
- Tracks **household inventory** and **events** with automated alerts
- Answers natural-language questions by mixing **local memory** + **LLM** (cloud or NAS)
- Integrates with **Home Assistant**, **Telegram**, **voice I/O**, and **nutrition APIs**
- Provides REST APIs + web UI + YAML imports/exports

> **Architecture**: Router handles state storage, light NLU, context assembly; Heavy LLM inference delegated to NAS/PC (Ollama) or cloud (OpenAI). All family data persists locally in BoltDB.

## Features

### Core Features (Implemented)
1. **Family Memory Profiles** — member preferences, allergies, dislikes, diet types, health notes, sleep schedules, custom tags
2. **Inventory Management** — track items with quantity, unit, location, tags; automated low-stock alerts
3. **Event Calendar** — household events with participants, notes, tags
4. **Q&A Endpoint** — context-aware responses using local memory + LLM
5. **YAML Import/Export** — batch manage family data via text files (see `data/examples/home.yaml`)
6. **Token Authentication** — Bearer token security, local-only binding by default

### Advanced Features (Planned/In Development)
7. **RAG Knowledge Base** — upload household manuals, FAQs, rules; semantic search with vector embeddings (NAS-based)
8. **Home Assistant Integration** — bidirectional control via MQTT + REST API (presence detection, device control, notifications)
9. **Telegram Bot** — chat interface, inventory alerts, calendar reminders
10. **Voice Input/Output** — wake word detection, STT (Whisper), TTS (OpenAI/Piper), audio I/O for x86 routers
11. **Nutrition Engine** — meal suggestions with macro tracking, allergy filtering, weekly meal planning, recipe database (USDA FoodData, OpenFoodFacts APIs)
12. **Multi-Calendar Sync** — per-member iCal/ICS URL subscriptions (Google Calendar, iCloud, etc.)
13. **Automated Inventory Alerts** — daily threshold checks, shopping list generation via Telegram/Home Assistant

## Build (cross-compile)
Big-endian MIPS (SFT1200):
```
CGO_ENABLED=0 GOOS=linux GOARCH=mips GOMIPS=softfloat   go build -trimpath -ldflags="-s -w" -o router-agent ./cmd/agent
```
Little-endian MIPS:
```
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat   go build -trimpath -ldflags="-s -w" -o router-agent ./cmd/agent
```

## Deploy
```
scp router-agent root@<router>:/usr/sbin/
scp openwrt/files/router-agent.init root@<router>:/etc/init.d/router-agent
scp openwrt/files/router-agent.uci  root@<router>:/etc/config/router-agent

ssh root@<router> '
  chmod +x /usr/sbin/router-agent /etc/init.d/router-agent &&
  /etc/init.d/router-agent enable &&
  /etc/init.d/router-agent start &&
  logread -f
'
```

## HTTP API (default :9101)
- `POST /api/v1/chat` — Q&A with memory context. JSON: `{"user":"ken","q":"今晚吃什么"}`
- `GET  /api/v1/members` / `POST /api/v1/members` — list / create or update member
- `GET  /api/v1/inventory` / `POST /api/v1/inventory` — list / upsert item
- `GET  /api/v1/events` / `POST /api/v1/events` — list / upsert household events
- `POST /api/v1/import/yaml` — upload YAML bundle for members/inventory/events
- `GET  /api/v1/export/yaml` — dump all memory as YAML (for backup/edit)

> Token header: `Authorization: Bearer <token>` (set in UCI).

## Data model (stored in BoltDB)
- bucket `members/<member>`: {name, allergies, dislikes, diet, health_notes, sleep:{bed, wake}, tags[]}
- bucket `inventory/<item>`: {name, qty, unit, location, tags[], updated_at}
- bucket `events/<id>`: {title, when, who[], notes, tags[]}
- bucket `kb/faq/<slug>`: free-form snippets for household rules / manuals

## YAML example
See `/data/examples/home.yaml`

## NLU intents (rule-based MVP)
- diet_suggestion: "给(谁)做/吃/晚餐/早餐/午餐"
- inventory_check: "还有没有/剩下/库存 + (物品)"
- schedule_check: "今天/明天 (谁) 有什么安排/事件"
Falls back to generic LLM chat with retrieved context.

## LLM
- `internal/llm/provider.go` is a stub. Implement your cloud/LAN LLM call and return text.
- If LLM disabled, agent crafts a templated answer using local memory.

## Security
- Token auth (Bearer)
- Local-only by default (`listen: 127.0.0.1:9101`); reverse-proxy if needed
- Optional per-endpoint allowlist

