# бомж-код

Клиент для написания кода с помощью LLM. Главная цель — минимальный расход токенов: крошечный системный промпт, инструменты деревом с ленивой подгрузкой схем, компактный JSON-ответ модели.

Стек: Go, ядро отделено от UI (TUI сейчас, GUI позже через Wails).

Статус: M1–M4 (инструменты, TUI, локальные модели и native tool-calling, экономия токенов). GUI — позже, по `SPEC.md`.

## Сборка

    go mod tidy
    go build ./cmd/bomzh
    ./bomzh -config config.example.json

`config.example.json` использует `provider: mock` и работает офлайн (эхо). Для реальной модели укажи `provider: openai` или `anthropic`, `model`, `base_url` и `api_key` (или задай `BOMZH_API_KEY` в окружении). В терминале запускается TUI, при перенаправлении вывода — построчный режим.

Для моделей с нативным tool-calling поставь `"native_tools": true`; слабым и локальным моделям оставь компактный JSON-протокол (по умолчанию).

## Локальные модели

Ollama, llama.cpp server, LM Studio и vLLM работают через `provider: openai`; `api_key` оставь пустым:

- Ollama — `"base_url": "http://localhost:11434/v1"`
- llama.cpp server — `"base_url": "http://localhost:8080/v1"`
- LM Studio — `"base_url": "http://localhost:1234/v1"`
- vLLM — `"base_url": "http://localhost:8000/v1"`
