# SPEC.md — задание для реализации

> **Кому:** агенту на слабой модели (flash), который пишет код. Читай целиком, по порядку, прежде чем писать.
> **Статус:** M0 уже реализован как эталон в `internal/` и `cmd/`. Его не переписывай — дополняй. Сверяйся с ним как с образцом стиля и сигнатур.
> **Главный критерий:** минимальный расход токенов. Любое решение, экономящее токены, важнее «удобства» или «привычности».

## 0. Правила для агента

1. Каждый майлстоун (M1, M2, …) — **отдельный коммит** с сообщением вида `M1: tools`.
2. Ядро (`internal/core/...`) **не импортирует** `internal/tui` и ничего из UI. Ядро работает без терминала.
3. Промпты для модели — **на английском** (меньше токенов, надёжнее на слабых/локальных моделях). Комментарии в коде — краткие, на английском. README/SPEC — на русском.
4. Не добавляй в системный промпт ничего, что не обязательно для формата ответа. Если сомневаешься — не добавляй.
5. Ошибки: возвращать `error` вверх. В `main` — печать в stderr и `os.Exit(1)`. Не паниковать.
6. После каждого майлстоуна должны проходить: `go build ./... && go vet ./... && go test ./...`.

## 1. Конвенции

- Module path: `bomzh-kod`. Go ≥ 1.22.
- M0–M3: только стандартная библиотека. M2 добавляет `github.com/charmbracelet/bubbletea` и `github.com/charmbracelet/lipgloss` в go.mod.
- Структура: `cmd/` — точки входа; `internal/config`, `internal/logo` — вспомогательные; `internal/core/*` — ядро; `internal/tui/*` — TUI (M2).
- Идентификаторы и комментарии в коде — английские. Сообщения пользователю в TUI — русские.

## 2. Структура репозитория (целевая, после M2)

```
bomzh-kod/
  go.mod  SPEC.md  README.md  config.example.json
  cmd/bomzh/main.go           # entrypoint; в M2 запускает TUI
  internal/
    config/config.go          # готово (M0)
    logo/logo.go              # готово (M0)
    core/
      agent/agent.go          # готово (M0); M1 — рефакторинг + dispatch
      providers/              # готово (M0); M3 — tool-calling
        provider.go openai.go anthropic.go mock.go
      protocol/protocol.go    # готово (M0); M1 — +schema/+tool actions
      session/session.go      # готово (M0); M4 — дельта/компактизация
      tools/                  # M1
        tool.go registry.go fs.go shell.go
    tui/                      # M2
      tui.go
```

## 3. Протокол (авторитетная часть)

Модель отвечает **одним** компактным JSON-объектом за ход. Короткие ключи — осознанно: каждая буква экономит токены на дистанции.

```json
{"a":"run","x":{"c":"go test ./..."},"t":"прогоняю тесты"}
```

- `a` — action; `x` — аргументы (JSON-объект); `t` — краткий текст пользователю.

### 3.1 Actions

| `a` | `x` | смысл |
|-----|-----|-------|
| `say` | `{}` | ответ пользователю, ждать следующего ввода |
| `done` | `{}` | задача завершена |
| `run` | `{"c":"<команда>"}` | выполнить shell-команду (горячий путь) |
| `read` | `{"p":"<путь>"}` | прочитать файл (горячий путь) |
| `write` | `{"p":"<путь>","c":"<содержимое>"}` | записать файл (горячий путь) |
| `schema` | `{"n":"<имя>"}` | запросить схему инструмента |
| `tool` | `{"n":"<имя>","a":{...}}` | вызвать именованный инструмент |

`run`/`read`/`write` сделаны first-class, потому что покрывают 90% работы кодера и не требуют лишнего раунда на подгрузку схемы. Остальные инструменты (`fs.list`, `fs.edit`, `git.*`, …) вызываются через `schema` + `tool` — их схемы грузятся лениво, когда нужны.

### 3.2 Системный промпт

M0 использует константу `protocol.SystemPrompt`. В M1 замени её функцией-строителем:

```go
func SystemPrompt(toolNames []string) string {
	base := `You are a coding agent. Reply with exactly one JSON object per turn, no markdown.
Format: {"a":"<action>","x":{...},"t":"<short text>"}
Actions: say|done|run|read|write|schema|tool.
run: {"c":"cmd"} read: {"p":"path"} write: {"p":"path","c":"content"} schema: {"n":"name"} tool: {"n":"name","a":{...}}.`
	if len(toolNames) == 0 {
		return base
	}
	return base + "\nTools: " + strings.Join(toolNames, " ")
}
```

Всё остальное — НЕ в промпте. Схемы инструментов модель получает через `schema`.

### 3.3 Парсер

`protocol.Parser.Feed` в M0 уже корректно достаёт полные JSON-объекты из потока: устойчив к переносам, пробелам, markdown-огородам ```` ```json ````, фигурным скобкам внутри строк. **Не трогай его логику.** Пиши тесты, если меняешь.

## 4. Провайдеры

Интерфейс (готово в M0):

```go
type Provider interface {
	Complete(ctx context.Context, req Request) (<-chan Event, error)
	Name() string
}
```

`Event` — одно из: `Delta` (кусок текста), `Done` (конец), `Err` (ошибка). Канал всегда закрывается провайдером; агент обязан дочитывать канал до конца (не выходить раньше — иначе утечка горутины).

- `openai.go` — OpenAI-совместимый Chat Completions. Через `base_url` покрывает OpenRouter, Groq, DeepSeek, Together, Ollama, vLLM, LM Studio, llama.cpp server.
- `anthropic.go` — Messages API (заголовки `x-api-key`, `anthropic-version: 2023-06-01`).
- `mock.go` — офлайн-эхо для тестов.

Как добавить новый провайдер: реализовать интерфейс в новом файле `internal/core/providers/<name>.go`, добавить константу и ветку в `internal/config` и в `cmd/bomzh/main.go::providerFor`.

## 5. M1 — инструменты (задание)

### 5.1 Цель
Модель видит только список имён инструментов (одна строка в промпте). Схему получает через `schema` по запросу. Вызов — через `tool` (или first-class `run/read/write`).

### 5.2 Файлы и типы

`internal/core/tools/tool.go`:

```go
package tools

// Tool is one executable tool. Name is dotted ("fs.read") — the dots form
// the tree ("fs.*", "git.*", "shell.*").
type Tool interface {
	Name() string                      // dotted name
	Schema() string                    // compact JSON schema, one line
	Execute(args map[string]string) (string, error)
}
```

Формат схемы — компактный, один JSON-объект в одну строку (без переносов — так меньше токенов и легче парсить слабой модели):

```json
{"name":"fs.read","desc":"read file text","params":{"p":"file path"}}
```

`internal/core/tools/registry.go`:

```go
package tools

type Registry struct {
	m     map[string]Tool
	order []string
}

func New() *Registry                     // возвращает пустой реестр
func (r *Registry) Register(t Tool)      // паникует при дубликате имени
func (r *Registry) Get(name string) (Tool, bool)
func (r *Registry) Names() []string      // в порядке регистрации
```

`internal/core/tools/fs.go` — инструменты:

- `fs.read` — `Execute({"p": path})`: прочитать файл, вернуть текст, **обрезанный до 8192 байт** (с пометкой `... truncated`), чтобы не жечь токены на больших файлах.
- `fs.write` — `{"p": path, "c": content}`: записать файл (создать каталоги при необходимости), вернуть `ok` или ошибку.
- `fs.list` — `{"p": dir}`: список имён в каталоге, по одному на строку.
- `fs.edit` — `{"p": path, "o": old, "n": new}`: заменить **первое** вхождение `o` на `n`, вернуть `ok`/ошибку. Без diff-алгоритмов — просто `strings.Replace` с n=1.

`internal/core/tools/shell.go`:

- `shell.run` — `{"c": cmd}`: `exec.CommandContext(ctx, "sh", "-c", cmd)` (на Windows — `cmd /C`), вернуть объединённый stdout+stderr, **обрезанный до 8192 байт**. Возвращать `(output, err)` — невыполнение команды это не фатал агента.

### 5.3 Изменения в `protocol.go`

Добавить:

```go
const (
	ActSchema Action = "schema"
	ActTool   Action = "tool"
)
```

И заменить `SystemPrompt` на `SystemPrompt(toolNames []string)` из §3.2 (понадобится `strings`).

### 5.4 Изменения в `agent.go`

Рефакторинг на два метода:

```go
type Agent struct {
	Provider    providers.Provider
	Session     *session.Session
	Tools       *tools.Registry
	MaxTokens   int
	Temperature float64
}
```

- `ask(ctx, out)` — **один** раунд: собрать `Request` из `Session`, вызвать `Complete`, дочитать канал, распарсить первый полный JSON, записать сырой JSON в `Session.AddAssistant`, вернуть `Response`. Тело — это текущий `Run` из M0, но **без** `AddUser`.
- `Run(ctx, userText, out)` — цикл:

```go
func (a *Agent) Run(ctx context.Context, userText string, out io.Writer) (protocol.Response, error) {
	if userText != "" {
		a.Session.AddUser(userText)
	}
	for {
		resp, err := a.ask(ctx, out)
		if err != nil {
			return resp, err
		}
		switch resp.A {
		case protocol.ActSay, protocol.ActDone:
			return resp, nil
		case protocol.ActSchema:
			name := arg(resp.X, "n")
			t, ok := a.Tools.Get(name)
			if !ok {
				a.Session.AddUser("error: unknown tool " + name)
				continue
			}
			a.Session.AddUser("schema: " + t.Schema())
		case protocol.ActRun:
			out2, _ := a.Tools.Get("shell.run")
			res, err := out2.Execute(map[string]string{"c": arg(resp.X, "c")})
			a.addToolResult("shell.run", res, err)
		case protocol.ActRead:
			res, err := a.runTool("fs.read", map[string]string{"p": arg(resp.X, "p")})
			a.addToolResult("fs.read", res, err)
		case protocol.ActWrite:
			res, err := a.runTool("fs.write", map[string]string{"p": arg(resp.X, "p"), "c": arg(resp.X, "c")})
			a.addToolResult("fs.write", res, err)
		case protocol.ActTool:
			name := arg(resp.X, "n")
			args := argsMap(resp.X) // весь объект из "a"
			res, err := a.runTool(name, args)
			a.addToolResult(name, res, err)
		}
	}
}
```

Вспомогательные: `arg(x, key)` читает строковое поле из `json.RawMessage`; `argsMap(x)` читает `x["a"]` как `map[string]string`; `addToolResult(name, res, err)` дописывает в `Session` user-сообщение `result: <res>` или `error: <err>`. После каждой инъекции цикл продолжается (снова `ask`), пока модель не вернёт `say`/`done`.

Защита от зацикливания: если `len(a.Session.Messages) > 64` — вернуть ошибку `agent: too many steps`.

### 5.5 `cmd/bomzh/main.go`

Зарегистрировать инструменты и передать в агента:

```go
reg := tools.New()
reg.Register(&tools.FSRead{})   // или именованные конструкторы
reg.Register(&tools.FSWrite{})
reg.Register(&tools.FSList{})
reg.Register(&tools.FSEdit{})
reg.Register(&tools.ShellRun{})
ag.Tools = reg
ag.Session.System = protocol.SystemPrompt(reg.Names())
```

### 5.6 Критерий готовности M1
- `go build ./... && go vet ./... && go test ./...` зелёные.
- Тест: `fs.read`, `fs.write`, `fs.edit`, `shell.run` на временном каталоге в `t.TempDir()`.
- Тест протокола: `{"a":"tool","x":{"n":"fs.read","a":{"p":"x"}}}` парсится, `arg` и `argsMap` работают.
- Mock-провайдер можно заскриптовать на последовательность `tool → read → say`, чтобы проверить весь цикл без сети.

## 6. M2 — TUI (задание)

### 6.1 Цель
Терминальный интерфейс поверх ядра. Ядро НЕ меняется под TUI — TUI использует только публичные методы `Agent` и `providers.Event`.

### 6.2 Файл `internal/tui/tui.go`

bubbletea-модель:

```go
type Model struct {
	agent  *agent.Agent
	width  int
	input  string      // текущая строка ввода
	chat   []string    // история сообщений (роль + текст)
	stream strings.Builder // сырой поток текущего ответа
}
```

Ключевые требования:
- Ввод: текстовое поле внизу, `Enter` — отправить, `Esc`/`Ctrl+C` — выйти.
- Агент вызывается **не блокируя** UI: обернуть `ag.Run` в `tea.Cmd` через goroutine; стриминг передавать в модель через `tea.Msg` (свой тип `streamMsg string`), используя `io.Writer`, который шлёт эти сообщения.
- Отображать пользователю `resp.T`, а не сырой JSON (JSON — внутренняя деталь протокола).
- **Подтверждение опасных действий:** перед выполнением `run` и `write` показать команду/путь и ждать `y/n`. Для этого в `Agent` добавить перехватчик `Confirm func(action, summary string) bool` — если `Confirm != nil`, агент вызывает его и при `false` вставляет в сессию `error: rejected`. (В M1 без TUI `Confirm == nil` — выполняется сразу.)
- Логотип: печатать `logo.Render()` на старте.

### 6.3 `cmd/bomzh/main.go`
Если терминал TTY — запускать `tea.NewProgram(tui.New(ag)).Run()`. Иначе оставить текущий построчный цикл (для пайпов/скриптов).

### 6.4 Критерий готовности M2
- Запуск без `-config` работает на mock.
- `run`/`write` спрашивают подтверждение; `n` отменяет.
- Выход по `Esc`/`Ctrl+C` без паники.

## 7. M3 — локальные модели и native tool-calling (задание)

### 7.1 Локальные
Ollama / llama.cpp server / vLLM / LM Studio уже работают через `provider: openai` с нужным `base_url` и пустым `api_key`. Задача M3 — только **документировать** типовые `base_url` в README (Ollama `http://localhost:11434/v1`, llama.cpp `http://localhost:8080/v1`, LM Studio `http://localhost:1234/v1`) и убедиться, что `stream: true` работает с ними (некоторые отдают `data:` без пробела после `data:` — добавить толерантность: принимать и `data:`, и `data:`).

### 7.2 Native tool-calling
Для моделей, у которых есть нативный tool-calling (OpenAI `tools`, Anthropic `tools`), добавить **параллельную ветку**: вместо JSON-протокола передавать нативные tool-схемы и обрабатывать `tool_calls` в потоке.

- В `providers.Request` добавить `Tools []ToolSpec` (пусто = JSON-протокол).
- `ToolSpec{Name, Schema string}` — нативная схема (не компактная, а обычная JSON Schema для API).
- `openai.go`: при `len(req.Tools) > 0` слать `tools` и `tool_choice:"auto"`; в стриме разбирать `delta.tool_calls` (накапливать по индексу), эмитить `Event{ToolCall: ...}`.
- Агент: при получении tool_calls — выполнить и вернуть результат в формате нативного API (роль `tool`), продолжить.

Это отдельная ветка; JSON-протокол остаётся основным для слабых моделей. Не ломай его.

### 7.3 Критерий готовности M3
- Толерантность к `data:`/`data: ` проверена тестом.
- `go test ./...` зелёные.
- (Опционально) ручная проверка с реальным Ollama.

## 8. M4 — экономия токенов (задание)

### 8.1 Prompt caching (Anthropic)
В `anthropic.go` добавить `cache_control: {"type":"ephemeral"}` на системный блок и на неизменный префикс (системный промпт + список инструментов). Поля, которые не меняются между ходами, помечать кэшируемыми. Схемы, полученные через `schema`, тоже кэшируются, если провайдер это поддерживает.

### 8.2 Дельта-контекст
В `session.Session` добавить `Summary string` и метод `Compact(keepLast int)`: когда сообщений больше порога (напр. 40), попросить модель (отдельным дешёвым вызовом) написать сжатую сводку всего, что было до последних `keepLast` сообщений, сохранить в `Summary`, а старые сообщения удалить. Сводка вставляется в `Request` как системная строка `Context so far: <Summary>`.

### 8.3 Прочее
- Не слать пустые `t` и лишние поля.
- `max_tokens` брать из конфига, разумный дефолт 4096.

### 8.4 Критерий готовности M4
- `Compact` покрыт тестом: после компактизации `len(Messages) <= keepLast`, `Summary` непустой.
- Промпт при пустом `Summary` не содержит лишней строки.

## 9. M5 — GUI (отложено)

Десктопный слой на Wails поверх ядра. Ядро уже отделено — задача сведётся к вызову тех же методов `Agent` из frontend. Не начинать до стабилизации M2–M4.

## 10. Тесты

Обязательные тестовые пакеты:
- `protocol` — парсер (готово) + новые actions.
- `tools` — каждый инструмент на `t.TempDir()`.
- `providers` — mock (готово), плюс SSE-парсеры openai/anthropic на фиктивных `httptest.Server`.
- `agent` — цикл на mock со скриптом.

## 11. Pitfalls (типовые ошибки, которых избегать)

1. **Утечка горутины:** агент обязан дочитывать канал событий до `Done`/закрытия. Нельзя `return` из цикла после первого распарсенного объекта — см. `agent.Run` в M0 (уже исправлено, это образец).
2. **Стриминговый JSON:** не пытаться `json.Unmarshal` весь буфер на каждом чанке. Использовать `protocol.Parser`.
3. **`data:` vs `data:` в SSE:** не предполагать ровно один формат.
4. **Обрезка вывода инструментов:** без лимита (8KB) большой файл/вывод сожрёт весь контекст. Всегда резать.
5. **Системный промпт:** не «улучшать» его абзацами. Минимальность — это фича, а не недоработка.
6. **Ядро не знает про UI:** никаких `tui`-импортов в `core`, никаких `fmt.Println` в ядре кроме `io.Writer`, переданного извне.
7. **Windows:** `shell.run` должен работать на Windows (`cmd /C`) и на Linux (`sh -c`); пути — `filepath`, не хардкод `/`.
8. **Конфиг:** секреты (`api_key`) не коммитить; только `config.example.json`.

## 12. Definition of Done (проект)

- M0–M4 реализованы, `go build/vet/test` зелёные.
- Работает с: mock (офлайн), OpenAI-совместимым endpoint (облако и локальные), Anthropic.
- Системный промпт укладывается в ~6 строк; схемы инструментов в промпт не попадают, пока не запрошены.
- TUI: ввод, стриминг, подтверждение run/write, логотип.
- Память сессии компактизируется при росте истории.
