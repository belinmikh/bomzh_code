# бомж-код

Клиент для написания кода с помощью LLM. Главная цель — минимальный расход токенов: крошечный системный промпт, инструменты деревом с ленивой подгрузкой схем, компактный JSON-ответ модели. Проект рассчитан в том числе на маленькие локальные модели и обычные домашние машины.

Стек: Go, ядро отделено от UI (TUI сейчас, GUI позже через Wails). Версия 0.6.0.

## Сборка и запуск

Нужен Go ≥ 1.22 ([скачать](https://go.dev/dl/)).

    go mod tidy
    go build ./cmd/bomzh
    ./bomzh          # Windows: .\bomzh.exe

Без `-config` читается `./config.json` (если его нет — значения по умолчанию, mock). `config.example.json` — шаблон: при запуске с ним настройки сохраняются в `config.json`, и при следующем запуске он имеет приоритет. В терминале запускается TUI; при перенаправлении вывода — построчный режим.

### Кросс-компиляция

Go собирает бинарники под другую ОС одной командой (из Linux/macOS):

    GOOS=linux   GOARCH=amd64 go build -trimpath -o bin/bomzh-linux-amd64   ./cmd/bomzh
    GOOS=darwin  GOARCH=arm64 go build -trimpath -o bin/bomzh-darwin-arm64  ./cmd/bomzh
    GOOS=windows GOARCH=amd64 go build -trimpath -o bin/bomzh-windows-amd64.exe ./cmd/bomzh

PowerShell:

    $env:GOOS="linux"; $env:GOARCH="amd64"; go build -o bin/bomzh-linux-amd64 ./cmd/bomzh

Готовые скрипты собирают все платформы сразу в `bin/`:

- `build-all.bat` — Windows;
- `sh build-all.sh` — Linux/macOS.

Бинарники в репозитории не хранятся (`bin/` в `.gitignore`). Готовые сборки под Linux, macOS и Windows делает CI: при пуше тега `v*` GitHub Actions собирает пять артефактов (linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64) и прикладывает их к релизу.

## Настройки в TUI

Экран настроек открывается по `Ctrl+O` (или `F2`, `/config`, `/settings`): provider (`openai` / `anthropic` / `mock`), `base_url`, `api_key`, `model`, `max_tokens`, `temperature`, `native_tools`. Стрелки, колесо мыши или клик — выбор, Enter — изменить (для provider — переключить, для native_tools — вкл/выкл), Esc — применить и вернуться. Если терминал перехватывает `F2`, пользуйтесь `Ctrl+O`. Применение пересоздаёт подключение: текущий чат сохраняется, начинается новый.

Чат прокручивается стрелками (при пустой строке ввода), `PgUp`/`PgDn`, Home/End и колесом мыши; команды и их вывод остаются в истории. В поле ввода мигает курсор.

Опасные действия (`run`, `write`, `edit`) подтверждаются выбором «Да/Нет»: стрелки `←/→` или `Tab`, `Enter`, клик мышью; быстрые ответы `y`/`n` работают в любой раскладке (физические клавиши Y и N). `Esc` отменяет действие, не закрывая приложение.

Команды в строке ввода:

    /help
    /config, /settings
    /resume, /sessions — сохранённые чаты
    /provider <openai|anthropic|mock>
    /model <имя>
    /url <base_url>
    /key <api_key>
    /set max_tokens <n> | /set temperature <x> | /set native_tools on|off | /set system <текст>
    /new — новый чат (текущий сохраняется)
    /save
    /quit

## Чаты

Каждый чат автоматически сохраняется в каталог `sessions/` рядом с конфигом после каждого ответа модели. `/resume` (или `/sessions`) открывает список: стрелки/мышь — выбор, `Enter` — открыть, `Delete` или `d` (дважды) — удалить, `Esc` — назад. `/new` начинает новый чат, не удаляя старый. Список чатов можно чистить вручную — это обычные JSON-файлы.

## Файлы и пути

Инструменты понимают `~` как домашний каталог и разрешают относительные пути от текущей папки. `write` и `edit` возвращают абсолютный путь — так видно, куда именно записался файл (частый источник путаницы: `Downloads/hello.py` — это папка `Downloads` внутри проекта, а не системная «Загрузки»).

Настройки пишутся в `config.json`, ключ — в `secrets.json` (права 0600); `config.json` секретов не содержит. Оба файла в `.gitignore`. Ключ также можно задать через `BOMZH_API_KEY`, модель — через `BOMZH_MODEL` (окружение имеет приоритет).

## Подключение к API

Общая схема: `provider` выбирает протокол — `openai` (Chat Completions) или `anthropic` (Messages API), `base_url` — адрес сервера, `model` — имя модели, `api_key` — ключ. Практически все облачные и локальные серверы говорят либо OpenAI-совместимым, либо Anthropic-протоколом, поэтому отдельных интеграций немного.

### Облачные сервисы

- **OpenAI** — `provider: openai`, `base_url` пустой (по умолчанию `https://api.openai.com/v1`), `model: gpt-4o-mini` и другие из каталога.
- **OpenRouter** — `base_url: https://openrouter.ai/api/v1`, модели вида `vendor/model`; один ключ на десятки моделей.
- **Groq** — `base_url: https://api.groq.com/openai/v1`, быстрый инференс открытых моделей.
- **DeepSeek** — `base_url: https://api.deepseek.com/v1`, модели `deepseek-chat` / `deepseek-reasoner`.
- **Together** — `base_url: https://api.together.xyz/v1`.
- **Mistral** — `base_url: https://api.mistral.ai/v1`.
- **Anthropic** — `provider: anthropic`, `base_url` пустой; ключ из консоли Anthropic.

Сильным моделям с нативным tool-calling включай `native_tools: true`. Моделям без него (или с нестабильным tool-calling) оставляй компактный JSON-протокол — он же по умолчанию.

### Локальные серверы

Все они подключаются через `provider: openai`, `api_key` пустой.

- **Ollama** — поставь с [ollama.com](https://ollama.com), затем `ollama pull qwen2.5-coder:7b`. Адрес `http://localhost:11434/v1`, `model: qwen2.5-coder:7b`. Полезно: `OLLAMA_KEEP_ALIVE=30m` (не выгружать модель между запросами) и `num_ctx` 8192–16384 в параметрах Modelfile.
- **llama.cpp server** — `llama-server -m model-Q4_K_M.gguf -c 16384 --port 8080`, адрес `http://localhost:8080/v1`.
- **LM Studio** — включи локальный сервер (Developer → Start Server), адрес `http://localhost:1234/v1`.
- **vLLM** — `vllm serve <model> --port 8000`, адрес `http://localhost:8000/v1`; нужен GPU.

## Советы по работе с маленькими моделями

«Бомж-код» и сделан ради этого: минимум промпта, короткий JSON, ленивые схемы инструментов и компактизация истории оставляют модели максимум контекста под задачу.

- Бери instruct/chat-модели, а не base, и квант Q4_K_M/Q5_K_M. Ориентир по памяти: 3B ≈ 2–3 ГБ, 7B ≈ 5–6 ГБ; на CPU работает, но медленно.
- Запускай по одной задаче за раз: «добавь функцию X в файл Y, критерий — `go test ./...`». Большие задачи разбивай сам.
- Не проси планов и рассуждений — проси действие. Формат ответа и так задан протоколом.
- Оставляй `native_tools` выключенным: JSON-протокол (`run`/`read`/`write`) короче и стабильнее для слабых моделей.
- Держи `max_tokens` 512–2048 и `temperature` 0–0.2. Длинные ответы слабая модель чаще портит.
- Давай модели возможность проверять себя: пусть выполняет `go build` / `go test` и читает вывод. Это дешевле, чем объяснять ошибку словами.
- Большие файлы читаются с обрезкой на 8 КБ. Если файл больше — проси `fs.list` и читай по частям.
- Начинай новую задачу с `/new`: так история не тащит мусор, а компактизация не тратит лишний вызов.
- Если модель зациклилась или игнорирует формат — уменьши задачу, снизь temperature, начни новую сессию. Ограничитель шагов и `error: too many steps` сработают сами.
- Деструктивные действия (`run`, `write`, `edit`) TUI спрашивает подтверждением — не отключай его на чужих проектах.
- Для Ollama увеличь контекст (`num_ctx`): по умолчанию он мал, и история обрезается незаметно.
